"""Presentation and forms for the Go lesson journal."""

import re
from decimal import Decimal, ROUND_HALF_UP
from urllib.parse import quote, urlencode

from django.shortcuts import redirect
from django.urls import reverse
from django.utils.dateparse import parse_datetime
from django.views.decorators.http import require_http_methods

import backend_client as backend
from learning_ui import request_error
from reviews_ui import render_private


LESSON_STATUSES = {
    "planned": "По расписанию", "trial": "Пробный урок",
    "completed": "Проведено", "cancelled": "Отменено",
}
PAYMENT_STATUSES = {"unmarked": "Без отметки", "paid": "Оплачено", "unpaid": "Не оплачено"}
HOMEWORK_STATUSES = {
    "unassigned": "Не задано", "not_started": "Не начато", "in_progress": "В работе",
    "submitted": "Сдано", "on_time": "Сдано вовремя", "reviewed": "Проверено", "late": "Сдано с опозданием",
    "overdue": "Просрочено", "closed": "Закрыто",
}
MATERIAL_LIMIT = 10 * 1024 * 1024


def form_number(raw, *, minimum=1):
    if not re.fullmatch(r"[0-9]{1,19}", raw) or not minimum <= int(raw) < 2**63:
        raise backend.BackendError(400, "Некорректный номер записи или ревизия.")
    return int(raw)


def rate_kopecks(raw):
    raw = raw.strip().replace(",", ".")
    if not raw:
        return None
    if not re.fullmatch(r"[0-9]{1,9}(?:\.[0-9]{1,2})?", raw):
        raise backend.BackendError(400, "Укажите ставку в рублях с точностью до копеек.")
    rubles, _, kopecks = raw.partition(".")
    return int(rubles) * 100 + int(kopecks.ljust(2, "0"))


def rate_rubles(kopecks):
    if kopecks is None:
        return ""
    whole, fraction = divmod(kopecks, 100)
    return f"{whole}.{fraction:02d}" if fraction else str(whole)


def study_minutes(raw):
    raw = raw.strip().replace(",", ".")
    if not raw:
        return None
    if not re.fullmatch(r"[0-9]{1,3}(?:\.[0-9]{1,2})?", raw) or Decimal(raw) > 168:
        raise backend.BackendError(400, "Укажите от 0 до 168 часов в неделю.")
    return int((Decimal(raw) * 60).quantize(Decimal(1), rounding=ROUND_HALF_UP))


def study_hours(minutes):
    if minutes is None:
        return ""
    return f"{Decimal(minutes) / 60:.2f}".rstrip("0").rstrip(".")


def save_journal(request, token, path):
    form = request.POST
    action = form.get("action")
    if action == "student":
        backend.get_json(path, token, "PUT", {
            "expected_revision": form_number(form.get("revision", ""), minimum=0),
            "weekly_plan": form.get("weekly_plan", ""),
            "weekly_minutes": study_minutes(form.get("weekly_hours", "")),
            "rate_kopecks": rate_kopecks(form.get("rate", "")),
        })
        return ""

    lesson = form_number(form.get("lesson", ""))
    url = f"{path}/lessons/{lesson}"
    if action == "lesson":
        homework = form.get("homework")
        backend.get_json(url, token, "PUT", {
            "expected_revision": form_number(form.get("revision", ""), minimum=0),
            "status": form.get("status", ""), "payment": form.get("payment", ""),
            "homework_id": form_number(homework) if homework else None,
        })
    elif action == "upload":
        file = request.FILES.get("file")
        if not file:
            raise backend.BackendError(400, "Выберите файл.")
        if file.size > MATERIAL_LIMIT:
            raise backend.BackendError(413, "Файл должен быть не больше 10 МиБ.")
        query = "?shared=1" if form.get("shared") == "on" else ""
        backend.request_json(url + "/materials" + query, token, "POST", file.read(), "application/octet-stream",
                             extra_headers={"X-Journal-Filename": quote(file.name, safe="")})
    elif action == "share":
        material = form_number(form.get("material", ""))
        backend.get_json(f"{url}/materials/{material}", token, "PUT", {"shared": form.get("shared") == "yes"})
    else:
        raise backend.BackendError(400, "Неизвестное действие.")
    return f"#lesson-{lesson}"


@require_http_methods(["GET", "POST"])
def journal(request, role, student=None, embedded=False):
    token = request.COOKIES.get("go_session", "")
    teacher = role == "teacher"
    path = f"/api/v1/{role}/journal"
    if student is not None:
        path += f"/{student}"
    embedded_url = reverse("teacher-student-detail", args=[student]) + "?tab=journal" if student is not None else ""
    page_url = embedded_url if embedded else reverse("teacher-journal-student", args=[student]) if student is not None else reverse(f"{role}-journal")
    cursor = request.GET.get("cursor", "")
    query = "?" + urlencode({"cursor": cursor}) if cursor else ""
    error, status = "", 200
    try:
        profile = backend.get_json("/api/v1/me", token)
        if profile["role"] != role:
            raise backend.BackendError(403, "Этот журнал недоступен для вашей роли.")
        if not embedded and teacher and request.method == "GET":
            return redirect(embedded_url + query.replace("?", "&", 1)) if student is not None else redirect("teacher-students")
        if request.method == "POST":
            if not teacher or student is None:
                raise backend.BackendError(405, "В этом разделе изменения недоступны.")
            try:
                fragment = save_journal(request, token, path)
                return redirect(page_url + (query.replace("?", "&", 1) if embedded else query) + fragment)
            except backend.BackendError as failure:
                if failure.status not in (400, 409, 413, 415):
                    raise
                error, status = failure.message, failure.status
        data = backend.get_json(path + query, token)
    except backend.BackendError as failure:
        return request_error(failure)

    people = data.get("students", [])
    for person in people:
        person["rate"] = rate_rubles(person.get("rate_kopecks"))
    selected = data.get("student")
    if selected:
        selected["rate"] = rate_rubles(selected.get("rate_kopecks"))
        selected["weekly_hours"] = study_hours(selected.get("weekly_minutes"))
    options = data.get("homework_options", [])
    offered = {item["id"] for item in options}
    lessons = data.get("lessons") or []
    for row in lessons:
        row["start"] = parse_datetime(row["start_at"])
        row["end"] = parse_datetime(row["end_at"])
        row["status_label"] = {**LESSON_STATUSES, "in_progress": "Идёт урок"}.get(row["status"], "Запланировано")
        row["homework_label"] = HOMEWORK_STATUSES.get(row.get("homework_status"), "Не задано")
        row["payment_label"] = PAYMENT_STATUSES.get(row.get("payment"), "Без отметки")
        row["keep_homework"] = row.get("homework_id") and row["homework_id"] not in offered
    next_cursor = data.get("next_cursor")
    catalog = [row for row in lessons if row["status"] in {"completed", "trial"}]
    metrics = [
        ("Проведено", len(catalog), "done"),
        ("Часов проведено", study_hours(sum(int((row["end"] - row["start"]).total_seconds() // 60) for row in catalog)), "time"),
        ("По расписанию", sum(row["status"] == "planned" for row in lessons), "scheduled"),
    ]
    if teacher:
        metrics.append(("Оплачено", sum(row.get("payment") == "paid" for row in lessons), "paid"))
    tabs = []
    if embedded:
        from people_ui import STUDENT_TABS, tabs_for
        tabs = tabs_for(STUDENT_TABS, "journal")
    return render_private(request, "journal.html", {
        **data, "teacher": teacher, "embedded": embedded, "tabs": tabs, "metrics": metrics,
        "profile": profile, "base_template": f"{role}_base.html", "page_title": "Журнал занятий",
        "active_page": "students" if embedded else "journal", "lesson_statuses": LESSON_STATUSES, "payment_statuses": PAYMENT_STATUSES,
        "terms_open": request.GET.get("terms") == "1" or bool(error and request.POST.get("action") == "student"),
        "error": error, "page_url": page_url, "first_url": page_url if cursor else "",
        "next_url": "?" + urlencode({**({"tab": "journal"} if embedded else {}), "cursor": next_cursor}) if next_cursor else "",
    }, status=status)
