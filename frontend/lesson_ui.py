"""Calendar lesson rooms backed by Go authorization and scheduling."""

import re
from urllib.parse import urlencode

from django.http import JsonResponse
from django.shortcuts import redirect, render
from django.urls import reverse
from django.utils.dateparse import parse_datetime
from django.views.decorators.http import require_GET, require_http_methods

import backend_client as backend
from learning_ui import answer_photo_urls, request_error
from task_bank import EXAMS, SUBJECTS


def activity_id(value):
    if not re.fullmatch(r"[1-9][0-9]{0,18}", value) or int(value) >= 2**63:
        raise backend.BackendError(400, "Выберите вариант или укажите ID задания.")
    return int(value)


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
        "active_page": "calendar", "room": room, "room_url": room_url, "teacher": teacher, "variants": variants,
        "tasks": tasks, "filters": filters, "subjects": SUBJECTS, "exams": EXAMS, "error_message": error_message,
    }, status=response_status)
    response["Cache-Control"] = "no-store"
    return response
