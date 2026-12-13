"""Calendar lesson rooms backed by Go authorization and scheduling."""

import re
from datetime import date, datetime, timedelta
from urllib.parse import urlencode

from django.http import JsonResponse
from django.shortcuts import redirect, render
from django.urls import reverse
from django.utils.dateparse import parse_datetime
from django.views.decorators.http import require_GET, require_http_methods

from django.utils.timezone import get_current_timezone
import backend_client as backend
from calendar_ui import lesson_events, month_url
from learning_ui import answer_photo_urls, request_error
from reviews_ui import render_private, score_text
from task_bank import EXAMS, SUBJECTS


def activity_id(value):
    if not re.fullmatch(r"[1-9][0-9]{0,18}", value) or int(value) >= 2**63:
        raise backend.BackendError(400, "Выберите вариант или укажите ID задания.")
    return int(value)


@require_GET
def lesson_list(request, role):
    now = datetime.now(get_current_timezone())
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
    recipient_names={}
    if role=="teacher":
        for event in lessons:
            recipient_names[event["recipient_key"]]=event.get("person") or "Без имени"
            for member in event.get("participants",[]):
                recipient_names["student:"+str(member["id"])]=member["name"]
    recipients=sorted(recipient_names.items(),key=lambda p:p[1].casefold())
    selected = request.GET.get("recipient", "") if role == "teacher" else ""
    if selected:
        lessons = [x for x in lessons if x["recipient_key"] == selected or
                   any("student:"+str(p["id"])==selected for p in x.get("participants",[]))]
    lessons = sorted((e for e in lessons if first <= e["start"].date() < following), key=lambda e: (e["start"], e["id"]))
    next_lesson = next((e for e in lessons if first <= today < following and e["end"] > now), None)
    upcoming, past, unstarted, current = {}, {}, {}, {}
    for event in lessons:
        day = event["start"].date()
        if role == "teacher":
            event["edit_url"] = month_url(role, day, edit=event["id"]) + "#lesson-form"
        event["in_progress_window"] = event["start"] <= now < event["end"]
        event["state_label"] = ("Начато преподавателем" if event.get("started_at") else
                                "Не было запущено" if event["end"] <= now else "Запланировано")
        if event is next_lesson:
            continue
        if day == today:
            event_groups = current
        elif event["end"] > now:
            event_groups = upcoming
        else:
            event_groups = past if event.get("started_at") else unstarted
        event_groups.setdefault(day, []).append(event)
    return render_private(request, "lesson_list.html", {
        "base_template": f"{role}_base.html", "profile": profile, "page_title": "Уроки",
        "active_page": "lessons", "active_page_url": f"{role}-lessons", "first": first, "today": today,
        "recipients":recipients,"selected_recipient":selected,"upcoming_days": upcoming.items(), "past_days": reversed(list(past.items())),
        "next_lesson": next_lesson, "today_days": current.items(), "unstarted_days":reversed(list(unstarted.items())) if unstarted else [],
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
            # These fields belong to the teacher projection only, never the shared solve payload.
            "expected": (answer.get("expected_answer") or "").strip(),
            "maximum": score_text(answer.get("max_score")),
            "score": score_text(answer.get("score")) if answer.get("score") is not None else None,
            # Go determines correctness from the frozen task and its grading mode.
            # A photo without a text answer has nothing to compare automatically.
            "verdict": {1: "correct", 0: "incorrect"}.get(answer.get("live_state"))
            if answer["text"].strip() else None,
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
                elif action == "remove_prepared":
                    backend.get_json(path + "/preparation", token, "POST", {"remove": activity_id(request.POST.get("remove", ""))})
                    if request.POST.get("student_id"):
                        room_url += "?" + urlencode({"student":activity_id(request.POST["student_id"])})
                elif action in {"worksheet_id", "task_id", "prepare_worksheet_id", "prepare_task_id"}:
                    staging = action.startswith("prepare_")
                    action = action.removeprefix("prepare_")
                    data = {action: activity_id(request.POST.get(action, ""))}
                    if request.POST.get("student_id"):
                        data["student_id"] = activity_id(request.POST["student_id"])
                        room_url += "?" + urlencode({"student":data["student_id"]})
                    backend.get_json(path + ("/preparation" if staging else "/activities"), token, "POST", data)
                else:
                    raise backend.BackendError(400, "Неизвестное действие.")
                return redirect(room_url)
            except backend.BackendError as error:
                if error.status not in (400, 404, 409) or not teacher:
                    raise
                error_message, response_status = error.message, error.status
                if action == "start" and error.status in (404,409):
                    error_message = "Не удалось начать занятие. Проверьте участников и материалы плана: недоступный вариант можно убрать и попробовать снова."
        room = backend.get_json(path, token)
        room["starts"] = parse_datetime(room["start_at"])
        room["ends"] = parse_datetime(room["end_at"])
        activities = room["activities"]
        prepared = room.get("prepared") or []
        room["past_window"] = room["ends"] <= datetime.now(get_current_timezone())
        roster = room.get("participants",[]) if teacher else []
        selected_student = None
        if roster:
            for person in roster:
                words=(person.get("name") or "Ученик").split()
                person["short_name"]=words[0]
                person["initials"]="".join(x[0].upper() for x in words[:2])
            selected_student = next((p for p in roster if str(p["id"])==str(request.GET.get("student") or request.POST.get("student_id"))),roster[0])
            activities=[a for a in activities if a["student_id"]==selected_student["id"]]
            prepared=[p for p in prepared if not p.get("student_id") or p["student_id"]==selected_student["id"]]
        elif teacher and room.get("individual") is False:
            grouped = {}
            for activity in activities:
                item = grouped.setdefault(activity["worksheet_id"], {**activity, "student_attempts": []})
                item["student_attempts"].append(activity)
            activities = grouped.values()
        variants, tasks = [], []
        filters = {name: request.GET.get(name, "") for name in ("subject", "exam_type", "task_number")}
        next_tasks_url = ""
        sheet_search = request.GET.get("find_variant", "").strip()[:100]
        if teacher:
            path = "/api/v1/teacher/worksheets?status=published&limit=100"
            variants = backend.get_json(path + ("&" + urlencode({"q":sheet_search}) if sheet_search else ""), token)["worksheets"]
            if filters["subject"] in SUBJECTS and filters["exam_type"] in EXAMS:
                query = {key: value for key, value in filters.items() if value}
                cursor = request.GET.get("before_id", "")
                if cursor.isascii() and cursor.isdecimal(): query["before_id"] = cursor
                results = backend.get_json("/api/v1/teacher/tasks?" + urlencode({"view": "catalog", "limit": 12, **query}), token)
                tasks = results["tasks"]
                if results.get("next_before_id"):
                    next_tasks_url = "?" + urlencode({**query, "before_id": results["next_before_id"],
                                                        **({"student":selected_student["id"]} if selected_student else {})}) + "#bank-picker"
    except backend.BackendError as error:
        return request_error(error)
    response = render(request, "lesson_room.html", {
        "base_template": f"{role}_base.html", "profile": profile, "page_title": room["title"],
        "active_page": "lessons", "room": room, "room_url": room_url, "teacher": teacher, "variants": variants,
        "activities": activities,"roster":roster,"selected_student":selected_student,
        "sheet_search":sheet_search, "prepared": prepared, "tasks": tasks, "next_tasks_url":next_tasks_url, "filters": filters, "subjects": SUBJECTS, "exams": EXAMS, "error_message": error_message,
    }, status=response_status)
    response["Cache-Control"] = "no-store"
    return response
