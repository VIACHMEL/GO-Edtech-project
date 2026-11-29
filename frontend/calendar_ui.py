"""Calendar views backed by the Go assignment API."""

from datetime import date, datetime, timedelta
from urllib.parse import urlencode

from django.utils.dateparse import parse_datetime
from django.views.decorators.http import require_GET

import backend_client as backend
from learning_ui import MOSCOW, request_error
from reviews_ui import render_private


WEEKDAYS = ("Понедельник", "Вторник", "Среда", "Четверг", "Пятница", "Суббота", "Воскресенье")
ASSIGNMENT_LIMIT = 100


def calendar_week(value, today):
    selected = date.fromisoformat(value) if value else today
    monday = selected - timedelta(days=selected.weekday())
    return (
        monday - timedelta(days=7),
        [monday + timedelta(days=index) for index in range(7)],
        monday + timedelta(days=7),
    )


@require_GET
def calendar_page(request, role):
    today = datetime.now(MOSCOW).date()
    try:
        previous, dates, following = calendar_week(request.GET.get("week", ""), today)
    except (ValueError, OverflowError):
        return request_error(backend.BackendError(400, "Укажите корректную дату недели."))
    token = request.COOKIES.get("go_session", "")
    teacher = role == "teacher"
    api = f"/api/v1/{role}/assignments"
    try:
        profile = backend.get_json("/api/v1/me", token)
        if profile["role"] != role:
            raise backend.BackendError(403, "Этот раздел недоступен для вашей роли.")
        assignments = backend.get_json(f"{api}?limit={ASSIGNMENT_LIMIT}", token)
        limited = len(assignments) == ASSIGNMENT_LIMIT and bool(
            backend.get_json(f"{api}?limit=1&before_id={assignments[-1]['id']}", token)
        )
        by_date = {day: [] for day in dates}
        for work in assignments:
            if not work.get("due_at") or work["status"] != "active":
                continue
            deadline = parse_datetime(work["due_at"]).astimezone(MOSCOW)
            if deadline.date() in by_date:
                by_date[deadline.date()].append((deadline, work))
        students = {student["id"]: student["name"] for student in
                    backend.get_teacher_students(token=token)["students"]} if teacher and any(by_date.values()) else {}
    except backend.BackendError as error:
        return request_error(error)

    days = []
    for name, day in zip(WEEKDAYS, dates):
        events = [{
            "time": deadline.strftime("%H:%M"),
            "title": work["worksheet_title"],
            "student": students.get(work["student_id"], "Ученик") if teacher else "",
            "url": f"/{role}/assignments/?" + urlencode({"assignment": work["id"]}),
        } for deadline, work in sorted(by_date[day], key=lambda event: event[0])]
        days.append({"name": name, "day": day, "today": day == today, "events": events})

    return render_private(request, "calendar.html", {
        "profile": profile, "base_template": f"{role}_base.html", "page_title": "Календарь",
        "active_page": "calendar", "workspace_home": f"/{role}/",
        "workspace_role": "Преподаватель" if teacher else "Ученик",
        "workspace_label": "Кабинет преподавателя" if teacher else "Кабинет ученика",
        "days": days, "start": dates[0], "end": dates[-1], "previous": previous, "following": following,
        "limited": limited, "assignment_limit": ASSIGNMENT_LIMIT,
    })
