"""Calendar lesson rooms backed by Go authorization and scheduling."""

import re
from datetime import date, datetime, timedelta
from urllib.parse import urlencode

from django.http import JsonResponse
from django.shortcuts import redirect, render
from django.urls import reverse
from django.utils.dateparse import parse_datetime
from django.views.decorators.http import require_GET, require_http_methods

import backend_client as backend
from calendar_ui import lesson_events, month_url
from learning_ui import MOSCOW, answer_photo_urls, request_error
from reviews_ui import render_private
from task_bank import EXAMS, SUBJECTS


def activity_id(value):
    if not re.fullmatch(r"[1-9][0-9]{0,18}", value) or int(value) >= 2**63:
        raise backend.BackendError(400, "Выберите вариант или укажите ID задания.")
    return int(value)


@require_GET
def lesson_list(request, role):
    now = datetime.now(MOSCOW)
    today = now.date()
    try:
        month = request.GET.get("month", "")
        first = date.fromisoformat(month + "-01") if month else today.replace(day=1)
        previous = (first - timedelta(days=1)).replace(day=1)
        following = (first + timedelta(days=32)).replace(day=1)
    except (ValueError, OverflowError):
        return request_error(backend.BackendError(400, "Укажите месяц в формате ГГГГ-ММ."))
    token = request.COOKIES.get("go_session", "")
    try:
        profile = backend.get_json("/api/v1/me", token)
        if profile["role"] != role:
            raise backend.BackendError(403, "Этот раздел недоступен для вашей роли.")
        lessons = lesson_events(role, token, first, following)
    except backend.BackendError as error:
        return request_error(error)
    upcoming = {}
    past = {}
    for event in lessons:
        day = event["start"].date()
        if role == "teacher":
            event["edit_url"] = month_url(role, day, edit=event["id"]) + "#lesson-form"
        event["in_progress_window"] = event["start"] <= now < event["end"]
        event_groups = upcoming if event["end"] > now else past
        event_groups.setdefault(day, []).append(event)
    return render_private(request, "lesson_list.html", {
        "base_template": f"{role}_base.html", "profile": profile, "page_title": "Уроки",
        "active_page": "lessons", "active_page_url": f"{role}-lessons", "first": first, "today": today,
        "upcoming_days": upcoming.items(), "past_days": reversed(list(past.items())),
        "next_lesson": next((event for event in lessons if event["end"] > now), None),
        "is_current_month": first <= today < following, "teacher": role == "teacher",
        "previous": previous.isoformat()[:7], "following": following.isoformat()[:7],
        "calendar_url": month_url(role, first),
        "create_url": month_url(role, today if first <= today < following else first, new=1)
        if role == "teacher" else "",
    })


@require_GET
def lesson_answers(request, lesson, attempt):
    token = request.COOKIES.get("go_session", "")
    try:
        room = backend.get_json(f"/api/v1/teacher/lessons/{lesson}/room", token)
        if not room["started_at"] or not any(item["attempt_id"] == attempt for item in room["activities"]):
            raise backend.BackendError(404, "Попытка не найдена на этом занятии.")
        saved = backend.get_json(f"/api/v1/attempts/{attempt}/answers", token)
        response = JsonResponse({"answers": [{
            "id": answer["worksheet_item_id"],
            "text": answer["text"],
            "photo_urls": answer_photo_urls(attempt, answer["worksheet_item_id"], answer.get("data")),
        } for answer in saved]})
    except backend.BackendError as error:
        response = JsonResponse({"error": error.message}, status=error.status)
    response["Cache-Control"] = "no-store"
    return response


@require_http_methods(["GET", "POST"])
def lesson_room(request, role, lesson):
    token = request.COOKIES.get("go_session", "")
    path = f"/api/v1/{role}/lessons/{lesson}/room"
    teacher = role == "teacher"
    room_url = reverse(f"{role}-lesson-room", args=[lesson])
    error_message = ""
    response_status = 200
    try:
        profile = backend.get_json("/api/v1/me", token)
        if profile["role"] != role:
            raise backend.BackendError(403, "Этот раздел недоступен для вашей роли.")
        if request.method == "POST":
            try:
                action = request.POST.get("action")
                if not teacher:
                    raise backend.BackendError(403, "Добавлять задания может преподаватель.")
                if action == "start":
                    backend.get_json(path + "/start", token, "POST", {})
                elif action in {"worksheet_id", "task_id"}:
                    backend.get_json(path + "/activities", token, "POST", {action: activity_id(request.POST.get(action, ""))})
                else:
                    raise backend.BackendError(400, "Неизвестное действие.")
                return redirect(room_url)
            except backend.BackendError as error:
                if error.status not in (400, 409) or not teacher:
                    raise
                error_message, response_status = error.message, error.status
        room = backend.get_json(path, token)
        room["starts"] = parse_datetime(room["start_at"])
        room["ends"] = parse_datetime(room["end_at"])
        activities = room["activities"]
        if teacher and room.get("individual") is False:
            grouped = {}
            for activity in activities:
                item = grouped.setdefault(activity["worksheet_id"], {**activity, "student_attempts": []})
                item["student_attempts"].append(activity)
            activities = grouped.values()
        variants, tasks = [], []
        filters = {name: request.GET.get(name, "") for name in ("subject", "exam_type", "task_number")}
        if teacher and room.get("started_at"):
            variants = backend.get_json("/api/v1/teacher/worksheets?status=published&limit=100", token)["worksheets"]
            if filters["subject"] in SUBJECTS and filters["exam_type"] in EXAMS:
                query = {key: value for key, value in filters.items() if value}
                tasks = backend.get_json("/api/v1/teacher/tasks?" + urlencode({"view": "catalog", "limit": 20, **query}), token)["tasks"]
    except backend.BackendError as error:
        return request_error(error)
    response = render(request, "lesson_room.html", {
        "base_template": f"{role}_base.html", "profile": profile, "page_title": room["title"],
        "active_page": "lessons", "room": room, "room_url": room_url, "teacher": teacher, "variants": variants,
        "activities": activities,
        "tasks": tasks, "filters": filters, "subjects": SUBJECTS, "exams": EXAMS, "error_message": error_message,
    }, status=response_status)
    response["Cache-Control"] = "no-store"
    return response
