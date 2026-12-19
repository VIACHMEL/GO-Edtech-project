"""Teacher roster, student card and invitation forms."""

from datetime import datetime, timedelta, timezone
from urllib.parse import urlencode

from django.http import Http404
from django.shortcuts import redirect
from django.urls import reverse
from django.utils.dateparse import parse_datetime
from django.views.decorators.http import require_GET, require_http_methods

from django.utils.timezone import get_current_timezone
import backend_client as backend
from learning_ui import delivery_summary, request_error, teacher_homework_page
from journal_ui import journal, rate_rubles, study_hours
from report_download import report_csv
from reviews_ui import render_private
from statistics_ui import card_statistics
from task_bank import EXAMS, SUBJECTS

STUDENTS_API = "/api/v1/teacher/students"
GROUPS_API = "/api/v1/teacher/groups"
COLORS = ("sand", "sage", "lilac", "blue", "rose")
COLOR_NAMES = ("Песочный", "Зелёный", "Сиреневый", "Голубой", "Розовый")
STUDENT_TABS = {"journal": "Журнал занятий", "overview": "Профиль", "homework": "Работы", "boards": "Материалы и доски", "statistics": "Статистика", "notes": "Заметки"}
GROUP_TABS = {"members": "Участники", "assignments": "Задания", "schedule": "Расписание", "boards": "Доски"}
INSPECTOR_TABS = {"overview": "Кратко", "homework": "Работы", "boards": "Доски"}
ROSTER_PAGE_SIZES = (10, 25, 50)
WORK_PAGE_SIZE = 10


def private(response):
    response["Cache-Control"] = "no-store"
    return response


def teacher_profile(token):
    profile = backend.get_json("/api/v1/me", token)
    if profile["role"] != "teacher":
        raise backend.BackendError(403, "Этот раздел доступен преподавателям.")
    return profile


def query_url(path="", **params):
    query = urlencode({key: value for key, value in params.items() if value})
    return f"{path}?{query}" if query else path or "?"


def entity_id(value):
    if len(value) <= 19 and value.isascii() and value.isdecimal() and 0 < int(value) < 2**63:
        return int(value)
    raise backend.BackendError(400, "Некорректный идентификатор.")


def tabs_for(items, selected, path="", **params):
    return [{"label": label, "active": key == selected, "url": query_url(path, **params, tab=key)}
            for key, label in items.items()]


def present_student(item):
    groups = item.get("groups") or []
    grade = item.get("grade")
    email = item.get("email") or ""
    color = item.get("avatar_color")
    return {**item, "groups": groups,
            "initials": "".join(word[0].upper() for word in item["name"].split()[:2]),
            "avatar_color": color if color in COLORS else COLORS[(item["id"] - 1) % len(COLORS)],
            "email": "" if email.endswith(("@local.test", "@deleted.invalid")) else email,
            "grade_label": f"{grade} класс" if grade else "",
            "status_label": "Активен" if item.get("state") == "active" else "Доступ ограничен",
            "group_label": ", ".join(group["name"] for group in groups),
            "full_url": reverse("teacher-student-detail", args=[item["id"]])}


def present_group(item):
    subject = item.get("subject") or ""
    exam = item.get("exam") or ""
    if not exam:
        prefix = item["name"].split("·", 1)[0].strip().upper()
        exam = {"ОГЭ": "oge", "ЕГЭ": "ege"}.get(prefix, "")
    grades = {member.get("grade") for member in item.get("members", [])}
    grade = next(iter(grades)) if len(grades) == 1 else None
    return {**item, "subject_label": SUBJECTS.get(subject, subject), "exam": exam,
            "grade_label": f"{grade} класс" if grade else "",
            "exam_label": EXAMS.get(exam, ""), "url": reverse("teacher-group-detail", args=[item["id"]])}


def student_work(token, student_id, before="", work_status="active", *, preview=False):
    params = {"tab": work_status, "student_id": student_id, "limit": 3 if preview else WORK_PAGE_SIZE}
    if preview:
        params["sort"] = "deadline"
    if before:
        params["before_id"] = before
    result = teacher_homework_page(token, params)
    now = datetime.now(get_current_timezone())
    works = []
    for work in result["rows"]:
        deadline = parse_datetime(work["due_at"]) if work.get("due_at") else None
        works.append({**work, "submitted_date": parse_datetime(work["submitted_at"]) if work.get("submitted_at") else None, "local_deadline": deadline, "deadline_passed": bool(deadline and deadline < now),
                      "url": query_url("/teacher/assignments/", tab=work_status, student=student_id, assignment=work["id"])})
    from work_lists import profile_agenda_groups
    return {"works": works, "work_agenda_groups": profile_agenda_groups(works) if work_status == "active" else [],
            "work_count": result["total"], "next_before": result.get("next_before_id"),
            "homework_url": query_url("/teacher/assignments/", tab=work_status, student=student_id)}


def student_boards(token, student_id):
    return [{**board, "url": query_url("/solve/", attempt=board["attempt_id"], board=board["id"]),
             "updated": parse_datetime(board["updated_at"])}
            for board in backend.get_json(f"{STUDENTS_API}/{student_id}/boards", token)]


@require_GET
def teacher_students(request):
    token = request.COOKIES.get("go_session", "")
    query = request.GET.get("q", "").strip()
    status = request.GET.get("status") if request.GET.get("status") == "active" else ""
    selected_id = request.GET.get("student", "")
    tab = request.GET.get("tab", "overview")
    if tab not in INSPECTOR_TABS:
        tab = "overview"
    try:
        profile = teacher_profile(token)
        data = backend.get_teacher_students(query, status or "all", token)
        groups = [present_group(item) for item in backend.get_teacher_groups(status="active", token=token)["groups"]]
        group_id = entity_id(request.GET["group"]) if request.GET.get("group") else None
        page = entity_id(request.GET["page"]) if request.GET.get("page") else 1
        if group_id is not None and not any(item["id"] == group_id for item in groups):
            raise Http404("Группа не найдена")
        subjects = sorted({item["subject_label"] for item in groups if item["subject_label"]})
        subject = request.GET.get("subject", "")
        matched_group_ids = {item["id"] for item in groups if item["subject_label"] == subject}
        students = [present_student(item) for item in data["students"]]
        students = [item for item in students if (group_id is None or any(group["id"] == group_id for group in item["groups"]))
                    and (not subject or any(group["id"] in matched_group_ids for group in item["groups"]))]
        size = next((size for size in ROSTER_PAGE_SIZES if str(size) == request.GET.get("size")), ROSTER_PAGE_SIZES[0])
        page = min(page, max(1, (len(students) + size - 1) // size))
        pagination = {"size": size if size != ROSTER_PAGE_SIZES[0] else None, "q": query, "status": status, "group": group_id, "subject": subject}
        group_filters = {"size": pagination["size"], "q": query, "status": status, "subject": subject}
        for item in groups:
            item["filter_url"] = query_url(**group_filters, group=item["id"])
        filters = {**pagination, "page": page if page > 1 else None}
        selected = next((item for item in students if str(item["id"]) == selected_id), None)
        if selected_id and selected is None:
            raise Http404("Ученик не найден в текущем списке")
        extra = {}
        if selected and tab == "overview":
            now = datetime.now(get_current_timezone())
            horizon = query_url("/api/v1/teacher/lessons", **{"from": now.date(), "to": now.date() + timedelta(days=30)})
            upcoming = [{**lesson, "start": parse_datetime(lesson["start_at"])} for lesson in backend.get_json(horizon, token)
                        if (lesson.get("student_id") == selected["id"] or any(
                            person["id"] == selected["id"] for person in lesson.get("participants") or []))]
            extra.update(student_work(token, selected["id"], preview=True))
            extra["next_lesson"] = min((lesson for lesson in upcoming if lesson["start"] >= now),
                                       key=lambda lesson: lesson["start"], default=None)
        elif selected and tab == "homework":
            extra = student_work(token, selected["id"], preview=True)
        elif selected and tab == "boards":
            extra = {"boards": student_boards(token, selected["id"])}
    except backend.BackendError as error:
        return private(request_error(error))
    start = (page - 1) * size
    visible = students[start:start + size]
    for item in visible:
        item["url"] = query_url(**filters, student=item["id"])
    return render_private(request, "teacher_students.html", {
        "profile": profile, "page_title": "Ученики", "active_page": "students",
        "unlinked": request.GET.get("unlinked") == "1",
        "students": visible, "total": data["total"], "matched": len(students), "first": start + 1, "last": start + len(visible), "size": size, "sizes": ROSTER_PAGE_SIZES,
        "show_contacts": not selected and any(row.get("username") or row.get("telegram") for row in visible),
        "query": query, "status": status, "group_id": group_id, "subject": subject, "subjects": subjects,
        "groups": groups, "all_groups_url": query_url(**group_filters),
        "prev_url": query_url(**pagination, page=page - 1) if page > 1 else "",
        "next_url": query_url(**pagination, page=page + 1) if start + size < len(students) else "",
        "selected_student": selected, "close_url": query_url(**filters), "tab": tab,
        "inspector_tabs": tabs_for(INSPECTOR_TABS, tab, **filters, student=selected_id), **extra,
    })


@require_http_methods(["GET", "POST"])
def teacher_student_detail(request, student_id):
    token = request.COOKIES.get("go_session", "")
    tab = request.GET.get("tab", "overview")
    if tab == "progress" and request.method == "GET":
        return private(redirect(query_url(reverse("teacher-student-detail", args=[student_id]), tab="statistics")))
    if tab not in STUDENT_TABS:
        raise Http404("Раздел карточки не найден")
    if tab == "journal":
        return journal(request, "teacher", student_id, embedded=True, student_tabs=tabs_for(STUDENT_TABS, tab))
    detail_path = f"{STUDENTS_API}/{student_id}"
    url = reverse("teacher-student-detail", args=[student_id])
    form_error, error_status = "", 200
    try:
        profile = teacher_profile(token)
        students = backend.get_teacher_students(token=token)["students"]
        model = next((item for item in students if item["id"] == student_id), None)
        if model is None:
            raise Http404("Ученик не найден")
        student = present_student(model)
        extra = {}
        if request.method == "POST":
            if request.POST.get("action") == "unlink":
                if request.POST.get("confirm") != str(student_id):
                    raise backend.BackendError(400, "Подтвердите открепление ученика.")
                backend.get_json(detail_path, token, "DELETE")
                return private(redirect(query_url(reverse("teacher-students"), unlinked=1)))
            actions = {"note": ("note",), "contacts": ("phone", "telegram", "program", "avatar_color")}
            fields = actions.get(request.POST.get("action"))
            if not fields:
                raise backend.BackendError(400, "Действие не найдено.")
            values = {field: request.POST.get(field, "") for field in fields}
            try:
                backend.get_json(detail_path + "/settings", token, "PUT", values)
                return private(redirect(query_url(url, tab=tab, saved=1)))
            except backend.BackendError as error:
                if error.status not in (400, 409):
                    raise
                form_error, error_status = error.message, error.status
        if tab in ("overview", "notes"):
            extra["settings"] = backend.get_json(detail_path + "/settings", token)
            extra["updated_note"] = parse_datetime(extra["settings"]["note_updated_at"]) if extra["settings"].get("note_updated_at") else None
            extra["editing_contacts"] = request.GET.get("edit") == "1" or request.POST.get("action") == "contacts"
            extra["weekly_hours"] = study_hours(extra["settings"].get("weekly_minutes"))
            extra["hourly_rate"] = rate_rubles(extra["settings"].get("rate_kopecks"))
            if request.method == "POST":
                extra["settings"].update(values)
        elif tab == "homework":
            before = request.GET.get("before_id", "")
            work_status = "completed" if request.GET.get("work_status") == "completed" else "active"
            if before:
                entity_id(before)
            extra = student_work(token, student_id, before, work_status)
            extra.update(work_status=work_status,
                         next_url=query_url(tab=tab, work_status=work_status, before_id=extra["next_before"]) if extra["next_before"] else "",
                         first_url=query_url(tab=tab, work_status=work_status) if before else "")
        elif tab == "boards":
            extra["boards"] = student_boards(token, student_id)
            cursor = request.GET.get("cursor", "")
            library = backend.get_json(query_url(f"/api/v1/teacher/journal/{student_id}", materials=1, cursor=cursor), token)
            extra["file_lessons"] = [{**row, "start": parse_datetime(row["start_at"])} for row in library.get("lessons", []) if row.get("materials")]
            extra["older_files_url"] = query_url(tab=tab, cursor=library["next_cursor"]) if library.get("next_cursor") else ""
            extra["files_paged"] = bool(cursor)
        elif tab == "statistics":
            extra = {**card_statistics(request.GET, token, student_id), "embedded_statistics": True}
            programs = {(row["exam_label"], row["subject_label"]) for row in extra["topics"] if row["exam_type"]}
            program = " · ".join(next(iter(programs))) if len(programs) == 1 else ""
            extra["statistics_subtitle"] = " · ".join(filter(None, (program, student["grade_label"])))
            metric = extra["summary"]
            if request.GET.get("export") == "csv":
                return report_csv(f"student-{student_id}-statistics.csv", [
                    ("Ученик", "Начало периода", "Конец периода", "Проверено работ", "Баллы", "Максимум", "Доля, %"),
                    (student["name"], extra["start"], extra["end"], metric["count"], metric["score"], metric["maximum"], metric["percent"]),
                    (),
                    ("Предмет", "Экзамен", "Номер", "Проверено заданий", "Баллы", "Максимум", "Доля, %"),
                    *((row["subject_label"], row["exam_label"], row["task_number"], row["count"], row["score"],
                       row["maximum"], row["percent"]) for row in extra["task_number_results"]),
                ])
            extra["export_url"] = query_url(export="csv", **extra["card_navigation"])
    except backend.BackendError as error:
        return private(request_error(error))
    return render_private(request, "teacher_student_detail.html", {
        "profile": profile, "page_title": student["name"], "active_page": "students", "student": student,
        "tab": tab, "tabs": tabs_for(STUDENT_TABS, tab), "student_card": True, "saved": request.GET.get("saved") == "1",
        "colors": zip(COLORS, COLOR_NAMES), "error": form_error, **extra,
    }, status=error_status)


def group_lessons(token):
    now = datetime.now(get_current_timezone())
    today = now.date()
    path = query_url("/api/v1/teacher/lessons", **{"from": today, "to": today + timedelta(days=31)})
    result = {}
    for item in backend.get_json(path, token):
        start = parse_datetime(item["start_at"]).astimezone(get_current_timezone())
        if item.get("group_id") and start >= now:
            monday = start.date() - timedelta(days=start.weekday())
            result.setdefault(item["group_id"], []).append({**item, "start": start, "today": start.date() == today,
                "url": query_url("/teacher/calendar/", week=monday, edit=item["id"]) + "#lesson-form"})
    return result


def group_write(request, token, group_id=None):
    action = request.POST.get("action", "")
    group_id = group_id or (entity_id(request.POST["group_id"]) if request.POST.get("group_id") else None)
    if action == "create" and group_id is None:
        saved = backend.get_json(GROUPS_API, token, "POST", {
            "name": request.POST.get("name", ""), "subject": request.POST.get("subject", "") or None,
            "exam": request.POST.get("exam", ""),
            "member_ids": [entity_id(raw) for raw in request.POST.getlist("members")],
        })
        return redirect("teacher-group-detail", group_id=saved["id"])
    if group_id is None:
        raise backend.BackendError(400, "Выберите группу.")
    path = f"{GROUPS_API}/{group_id}"
    if action == "update":
        backend.get_json(path, token, "PUT", {"name": request.POST.get("name", ""),
                         "subject": request.POST.get("subject", "") or None, "exam": request.POST.get("exam", "")})
    elif action == "add":
        backend.get_json(path + "/members", token, "POST", {"student_id": entity_id(request.POST.get("student_id", ""))})
    elif action == "remove":
        backend.get_json(path + f"/members/{entity_id(request.POST.get('student_id', ''))}", token, "DELETE")
    elif action == "archive":
        backend.get_json(path + "/archive", token, "POST")
        return redirect(query_url(reverse("teacher-groups"), status="archived"))
    else:
        raise backend.BackendError(400, "Действие не найдено.")
    return redirect("teacher-group-detail", group_id=group_id)


@require_http_methods(["GET", "POST"])
def teacher_groups(request):
    token = request.COOKIES.get("go_session", "")
    query = request.GET.get("q", "").strip()
    status = request.GET.get("status", "all")
    if status not in ("all", "active", "archived"):
        status = "all"
    exam, subject = request.GET.get("exam", ""), request.GET.get("subject", "")
    error_message, error_status = "", 200
    show_form = request.GET.get("new") == "1" or request.method == "POST"
    try:
        profile = teacher_profile(token)
        if request.method == "POST":
            try:
                return private(group_write(request, token))
            except backend.BackendError as error:
                if error.status not in (400, 404, 409):
                    raise
                error_message, error_status = error.message, error.status
        if request.GET.get("group"):
            return redirect("teacher-group-detail", group_id=entity_id(request.GET["group"]))
        data = backend.get_teacher_groups(query, status, token)
        groups = [present_group(item) for item in data["groups"]]
        subjects = sorted({item["subject_label"] for item in groups if item["subject_label"]})
        groups = [item for item in groups if (not subject or item["subject_label"] == subject) and (not exam or item["exam"] == exam)]
        lessons = group_lessons(token) if groups else {}
        for item in groups:
            item["next_lesson"] = next(iter(lessons.get(item["id"], ())), None)
        students = backend.get_teacher_students(token=token)["students"] if show_form else []
    except backend.BackendError as error:
        return private(request_error(error))
    return render_private(request, "teacher_groups.html", {
        "profile": profile, "page_title": "Группы", "active_page": "groups", "groups": groups,
        "query": query, "status": status, "subject": subject, "subjects": subjects, "exam": exam, "exams": EXAMS,
        "show_form": show_form, "students": students, "values": request.POST,
        "selected_members": request.POST.getlist("members"), "error": error_message,
        "cancel_url": query_url(reverse("teacher-groups"), q=query, subject=subject, exam=exam, status=status),
        "new_url": query_url(reverse("teacher-groups"), q=query, subject=subject, exam=exam, status=status, new=1),
    }, status=error_status)


@require_http_methods(["GET", "POST"])
def teacher_group_detail(request, group_id):
    token = request.COOKIES.get("go_session", "")
    tab = request.GET.get("tab", "members")
    if tab not in GROUP_TABS:
        raise Http404("Раздел группы не найден")
    error_message, error_status = "", 200
    try:
        profile = teacher_profile(token)
        if request.method == "POST":
            try:
                return private(group_write(request, token, group_id))
            except backend.BackendError as error:
                if error.status not in (400, 404, 409):
                    raise
                error_message, error_status = error.message, error.status
        groups = backend.get_teacher_groups(token=token)["groups"]
        group = next((present_group(item) for item in groups if item["id"] == group_id), None)
        if group is None:
            raise Http404("Группа не найдена")
        extra = {}
        if tab == "members":
            students = [present_student(item) for item in backend.get_teacher_students(token=token)["students"]]
            member_ids = {member["id"] for member in group["members"]}
            extra["members"] = [item for item in students if item["id"] in member_ids]
            extra["available"] = [item for item in students if item["id"] not in member_ids]
        if tab in ("members", "schedule"):
            extra["lessons"] = group_lessons(token).get(group_id, [])
            extra["next_lesson"] = next(iter(extra["lessons"]), None)
        if tab in ("members", "assignments"):
            data = backend.get_json(f"{GROUPS_API}/{group_id}/work", token)
            extra["work_count"] = data["total"]
            extra["group_work"] = [{**work, **delivery_summary(work["recipients"]),
                                    "url": query_url("/teacher/assignments/", tab="deliveries", assignment=work["id"])}
                                   for work in data["rows"]]
        if tab == "boards":
            extra["boards"] = [{**board, "url": query_url("/solve/", attempt=board["attempt_id"], board=board["id"]),
                                "updated": parse_datetime(board["updated_at"])}
                               for board in backend.get_json(f"{GROUPS_API}/{group_id}/boards", token)]
    except backend.BackendError as error:
        return private(request_error(error))
    return render_private(request, "teacher_group_detail.html", {
        "profile": profile, "page_title": group["name"], "active_page": "groups", "group": group,
        "tab": tab, "tabs": tabs_for(GROUP_TABS, tab), "exams": EXAMS,
        "show_add": request.GET.get("add") == "1" or request.POST.get("action") == "add",
        "show_edit": request.GET.get("edit") == "1" or request.POST.get("action") == "update",
        "edit_members": request.GET.get("edit_members") == "1",
        "edit_values": request.POST if request.POST.get("action") == "update" else group,
        "error": error_message, **extra,
    }, status=error_status)


def invitation_groups(token, context):
    try:
        context["groups"] = backend.get_teacher_groups(status="active", token=token)["groups"]
    except backend.BackendError as error:
        if error.status < 500:
            raise
        # The optional selector must not block an individual invitation.
        context["groups_unavailable"] = True
        context["groups"] = []


@require_http_methods(["GET", "POST"])
def teacher_invite(request):
    token = request.COOKIES.get("go_session", "")
    action = (request.POST.get("action", "invite") if request.method == "POST"
              else "invite" if request.GET.get("mode") == "invite" else "credentials")
    context = {"page_title": "Пригласить ученика", "active_page": "students",
               "values": request.POST, "mode": action, "login_url": request.build_absolute_uri("/login/"),
               "program_options": [f"{subject} · {exam}" for subject in SUBJECTS.values() for exam in EXAMS.values()]}
    try:
        # Keep the older code-only POST contract (the Go endpoint enforces the role).
        if request.method == "GET" or "action" in request.POST:
            context["profile"] = teacher_profile(token)
            if action == "invite":
                invitation_groups(token, context)
        if request.method == "GET":
            return render_private(request, "teacher_invitation.html", context)
        if action == "invite":
            expires_at = datetime.now(timezone.utc) + timedelta(days=7)
            payload = {"expires_at": expires_at.isoformat()}
            email = request.POST.get("email", "").strip()
            if email:
                payload["email"] = email
            group_id = request.POST.get("group_id", "")
            if group_id:
                group = next((g for g in context.get("groups", []) if str(g["id"]) == group_id), None)
                if group is None:
                    raise backend.BackendError(400, "Группа недоступна. Выберите другую группу или создайте код без группы.")
                payload["group_id"] = group["id"]
                context["invite_group"] = group
            result = backend.get_json("/api/v1/teacher/invitations", token, "POST", payload)
            context.update(invitation_code=result["token"], invitation_email=email, expires_at=expires_at)
        elif action == "credentials":
            fields = ("name", "username", "phone", "telegram", "program", "note")
            payload = {key: request.POST.get(key, "") for key in fields}
            payload["grade"] = entity_id(request.POST["grade"]) if request.POST.get("grade") else None
            result = backend.get_json(STUDENTS_API + "/credentials", token, "POST", payload)
            context["credentials"] = result
        else:
            raise backend.BackendError(400, "Выберите способ доступа к кабинету.")
    except backend.BackendError as error:
        if error.status not in (400, 409):
            return private(request_error(error))
        context["error"] = error.message
        if action == "credentials" and error.status == 409 and request.POST.get("username", "").strip():
            context["error"] = "Этот логин уже занят. Выберите другой или оставьте поле пустым."
        return render_private(request, "teacher_invitation.html", context, status=error.status)
    return render_private(request, "teacher_invitation.html", context)
