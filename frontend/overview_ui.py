"""Presentation data for the two overview pages."""

from datetime import datetime, timedelta
from urllib.parse import urlencode

from django.utils.dateparse import parse_datetime
from django.urls import reverse
from django.utils.formats import date_format
from django.utils.translation import override

import backend_client as backend
from learning_ui import MOSCOW


WEEKDAY = ("Пн", "Вт", "Ср", "Чт", "Пт", "Сб", "Вс")


def available(path, token, fallback):
    try:
        return backend.get_json(path, token)
    except backend.BackendError:
        return fallback


def schedule(role, token, now):
    query = urlencode({"from": now.date().isoformat(), "to": (now.date() + timedelta(days=14)).isoformat()})
    lessons = available(f"/api/v1/{role}/lessons?" + query, token, [])
    upcoming = []
    today_count = 0
    for lesson in lessons:
        start = parse_datetime(lesson["start_at"]).astimezone(MOSCOW)
        end = parse_datetime(lesson["end_at"]).astimezone(MOSCOW)
        today_count += int(start.date() == now.date())
        if end <= now:
            continue
        day = start.date()
        prefix = "Сегодня" if day == now.date() else day.strftime("%d.%m")
        upcoming.append({
            **lesson,
            "day": prefix,
            "time": start.strftime("%H:%M"),
            "minutes": (end - start) // timedelta(minutes=1),
            "url": reverse(f"{role}-lesson-room", args=[lesson["id"]]) if lesson.get("individual")
            else f"/{role}/calendar/?view=month&day={day.isoformat()}",
        })
    return upcoming, today_count


def overview_context(role, token):
    now = datetime.now(MOSCOW)
    upcoming, today_count = schedule(role, token, now)
    with override("ru"):
        today_label = date_format(now, "l, j E").capitalize()
    context = {"today_label": today_label, "upcoming": upcoming[:3],
               "today_count": today_count, "next_lesson": upcoming[0] if upcoming else None}
    if role == "teacher":
        dashboard = available("/api/v1/teacher/overview", token, {"pending": None, "activity": []})
        activity = dashboard["activity"]
        maximum = max((row["count"] for row in activity), default=0)
        for row in activity:
            day = datetime.fromisoformat(row["day"])
            row["label"] = WEEKDAY[day.weekday()]
            row["height"] = round(row["count"] / maximum * 100) if maximum else 0
        context.update(dashboard)
        return context

    assignments = available("/api/v1/student/assignments", token, [])
    active = sorted((work for work in assignments if work["status"] == "active"),
                    key=lambda work: (work.get("due_at") is None, parse_datetime(work["due_at"]) if work.get("due_at") else now, -work["id"]))
    current = []
    for work in active:
        attempts = available(f"/api/v1/assignments/{work['id']}/attempts", token, [])
        draft = next((attempt for attempt in attempts if attempt["status"] == "draft"), None)
        if draft is None and len(attempts) >= work.get("max_attempts", 1):
            continue
        progress = 0
        if draft:
            answers = available(f"/api/v1/attempts/{draft['id']}/answers", token, [])
            if answers:
                saved = sum(bool(answer.get("answer_text") or answer.get("answer_data")) for answer in answers)
                progress = round(100 * saved / len(answers))
        due = parse_datetime(work["due_at"]).astimezone(MOSCOW).strftime("%d.%m, %H:%M") if work.get("due_at") else "Без срока"
        current.append({**work, "due_label": due, "progress": progress, "draft_id": draft["id"] if draft else None})
        if len(current) == 4:
            break
    results = available("/api/v1/results/summary", token, {"summary": {}})["summary"]
    return {**context, "current_work": current, "assignment_count": len(active), "results": results}
