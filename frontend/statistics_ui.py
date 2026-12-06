"""Published attempt history and presentation of the scores returned by Go."""

from datetime import date, datetime, timedelta
from urllib.parse import urlencode

from django.urls import reverse
from django.utils.dateparse import parse_datetime
from django.views.decorators.http import require_GET

import backend_client as backend
from learning_ui import MOSCOW, homework_navigation, request_error
from reviews_ui import render_private, score_text
from task_bank import EXAMS, SUBJECTS, task_topic


ASSIGNMENTS_PER_PAGE = 10
ATTEMPTS_PER_PAGE = 30


def result_period(params):
    try:
        start, end = (date.fromisoformat(params[key]) if params.get(key) else None for key in ("from", "to"))
    except ValueError as error:
        raise backend.BackendError(400, "Укажите корректные даты периода.") from error
    if start and end and end < start:
        raise backend.BackendError(400, "Конец периода должен быть не раньше начала.")
    return start, end


def read_published_comments(assignments, start, end, token):
    candidates = []
    for assignment in assignments:
        attempts = backend.get_json(f"/api/v1/assignments/{assignment['id']}/attempts", token)
        for attempt in attempts:
            if attempt["status"] != "reviewed" or not attempt.get("result_published_at"):
                continue
            submitted = parse_datetime(attempt["submitted_at"] or attempt["result_published_at"]).astimezone(MOSCOW)
            if (start and submitted.date() < start) or (end and submitted.date() > end):
                continue
            candidates.append((submitted, attempt["id"], assignment, attempt["attempt_no"]))
    candidates.sort(key=lambda candidate: candidate[:2], reverse=True)
    rows = []
    for submitted, attempt_id, assignment, number in candidates[:ATTEMPTS_PER_PAGE]:
        answers = backend.get_json(f"/api/v1/attempts/{attempt_id}/answers", token)
        comments = [
            {"item_id": answer["worksheet_item_id"], "position": answer["position"], "text": result["comment"]}
            for answer in answers
            if (result := answer.get("result")) and result.get("comment", "").strip()
        ]
        if comments:
            rows.append({
                "title": assignment["worksheet_title"], "number": number, "submitted": submitted,
                "url": reverse("student-result", args=[attempt_id]), "comments": comments,
            })
    return rows, len(candidates) > ATTEMPTS_PER_PAGE


def comments_context(params, period, token, navigation):
    before = homework_navigation({"before_id": params.get("before_id", "")}).get("before_id")
    query = {"limit": ASSIGNMENTS_PER_PAGE + 1}
    if before:
        query["before_id"] = before
    assignments = backend.get_json("/api/v1/student/assignments?" + urlencode(query), token)
    page = assignments[:ASSIGNMENTS_PER_PAGE]
    rows, truncated = read_published_comments(page, *period, token)
    first_query = reverse("student-comments") + ("?" + urlencode(navigation) if navigation else "")
    return {
        "rows": rows, "truncated": truncated, "attempt_limit": ATTEMPTS_PER_PAGE,
        "first_query": first_query if before else "",
        "next_query": "?" + urlencode({**navigation, "before_id": page[-1]["id"]})
        if len(assignments) > ASSIGNMENTS_PER_PAGE else "",
    }


def history_rows(entries, role):
    route = "teacher-review" if role == "teacher" else "student-result"
    return [
        {**display_scores(entry), "submitted": parse_datetime(entry["submitted_at"]), "url": reverse(route, args=[entry["id"]])}
        for entry in entries
    ]


def display_scores(row):
    return {**row, **{key: score_text(row[key]) for key in ("score", "maximum") if key in row}}


def summary_context(params, role, token, navigation):
    teacher = role == "teacher"
    student_filter = homework_navigation({"student": params.get("student", "")}).get("student") if teacher else None
    selected = int(student_filter) if student_filter else None
    query = dict(navigation)
    if selected is not None:
        query["student_id"] = selected
        navigation["student"] = selected
    cursor = params.get("cursor")
    if cursor:
        query["cursor"] = cursor
    path = "/api/v1/results/summary"
    data = backend.get_json(path + ("?" + urlencode(query) if query else ""), token)
    students = {student["id"]: student["name"] for student in backend.get_teacher_students(token=token)["students"]} if teacher else {}
    page_url = reverse("teacher-statistics" if teacher else "student-statistics")
    today = datetime.now(MOSCOW).date()
    period = {key: navigation[key] for key in ("from", "to") if key in navigation}
    quick = {"student": selected} if selected is not None else {}
    topics = [
        {**display_scores(row), "subject_label": SUBJECTS.get(row["subject"], row["subject"]),
         "exam_label": EXAMS.get(row["exam_type"], row["exam_type"] or "Экзамен не указан"),
         "topic": task_topic(row["subject"], row["exam_type"], row["task_number"]) if row["task_number"] is not None else ""}
        for row in data["by_task_number"]
    ]
    numbers = {row["task_number"] for row in topics if row["task_number"] is not None}
    number = params.get("number", "")
    selected_number = int(number) if number.isascii() and number.isdecimal() and len(number) <= 10 else None
    if not selected_number or selected_number > 2147483647:
        selected_number = None
    if selected_number is not None:
        numbers.add(selected_number)
        navigation["number"] = quick["number"] = selected_number
    weak_topics = sorted(
        (row for row in topics if row["task_number"] is not None and row["percent"] is not None),
        key=lambda row: (row["percent"], -row["count"], row["task_number"]),
    )[:4]
    timed, on_time = data.get("timed", 0), data.get("on_time", 0)
    series = [{**row, "label": SUBJECTS.get(row["subject"], row["subject"]),
               "display_day": date.fromisoformat(row["day"])} for row in data.get("daily", [])]
    weeks = data.get("weekly", [])
    peak = max((row["on_time"] + row["late"] for row in weeks), default=0) or 1
    weekly = []
    for row in weeks:
        week = date.fromisoformat(row["week"])
        weekly.append({
            **row, "start": week, "end": week + timedelta(days=6),
            "bar_timely": round(100 * row["on_time"] / peak),
            "bar_total": round(100 * (row["on_time"] + row["late"]) / peak),
        })
    student_results = [
        {**display_scores(row), "url": page_url + "?" + urlencode({**period, "student": row["student_id"], **quick})}
        for row in data["by_student"]
    ] if teacher and selected is None else []
    period_links = []
    for label, days in (("За 7 дней", 7), ("За 30 дней", 30), ("За 90 дней", 90)):
        bounds = {"from": (today - timedelta(days=days - 1)).isoformat(), "to": today.isoformat()}
        period_links.append({"label": label, "url": "?" + urlencode({**quick, **bounds}), "active": bounds == period})
    return {
        "students": students, "selected": selected, "summary": display_scores(data["summary"]),
        "rows": history_rows(data["history"], role),
        "trend": history_rows(data["recent"], role),
        "student_results": student_results,
        "task_number_results": [row for row in topics if selected_number is None or row["task_number"] == selected_number],
        "has_task_results": bool(topics), "task_numbers": sorted(numbers), "selected_number": selected_number,
        "weak_topics": weak_topics, "series": series, "weekly": weekly, "correct": data.get("correct"),
        "timed": timed, "on_time": on_time, "late": timed - on_time, "timing_unknown": data.get("timing_unknown", 0),
        "on_time_rate": round(100 * on_time / timed) if timed else None,
        "all_time_url": page_url + ("?" + urlencode(quick) if quick else ""),
        "period_links": period_links,
        "first_query": page_url + ("?" + urlencode(navigation) if navigation else "") if cursor else "",
        "next_query": "?" + urlencode({**navigation, "cursor": data["next_cursor"]}) if data["next_cursor"] else "",
    }


@require_GET
def result_history(request, role, comments_only=False):
    token = request.COOKIES.get("go_session", "")
    teacher = role == "teacher"
    try:
        start, end = result_period(request.GET)
        profile = backend.get_json("/api/v1/me", token)
        if profile["role"] != role:
            raise backend.BackendError(403, "Этот раздел недоступен для вашей роли.")
        navigation = {key: value.isoformat() for key, value in (("from", start), ("to", end)) if value}
        if comments_only:
            content = comments_context(request.GET, (start, end), token, navigation)
        else:
            content = summary_context(request.GET, role, token, navigation)
    except backend.BackendError as error:
        return request_error(error)
    context = {
        "profile": profile, "base_template": f"{role}_base.html", "teacher": teacher,
        "page_title": "Комментарии" if comments_only else "Статистика" if teacher else "Мои результаты",
        "active_page": "comments" if comments_only else "statistics",
        "workspace_home": f"/{role}/", "workspace_role": "Преподаватель" if teacher else "Ученик",
        "workspace_label": "Кабинет преподавателя" if teacher else "Кабинет ученика",
        "start": start, "end": end, **content,
    }
    template = "student_comments.html" if comments_only else "result_history.html"
    return render_private(request, template, context)
