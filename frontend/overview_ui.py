"""Presentation data for the two overview pages."""

from datetime import datetime, timedelta
from urllib.parse import urlencode

from django.utils.dateparse import parse_datetime
from django.urls import reverse
from django.utils.formats import date_format
from django.utils.translation import override

from django.utils.timezone import get_current_timezone
import backend_client as backend
from statistics_ui import history_rows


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
        start = parse_datetime(lesson["start_at"]).astimezone(get_current_timezone())
        end = parse_datetime(lesson["end_at"]).astimezone(get_current_timezone())
        today_count += int(start.date() == now.date())
        if end <= now:
            continue
        day = start.date()
        has_room = role == "student" or bool(lesson.get("individual") or lesson.get("group_id"))
        prefix = "Сегодня" if day == now.date() else day.strftime("%d.%m")
        upcoming.append({
            **lesson,
            "day": prefix,
            "time": start.strftime("%H:%M"),
            "minutes": (end - start) // timedelta(minutes=1),
            "starts_at": start, "in_progress": start <= now, "has_room": has_room,
            "url": reverse(f"{role}-lesson-room", args=[lesson["id"]]) if has_room
            else f"/{role}/calendar/?view=month&day={day.isoformat()}",
        })
    upcoming.sort(key=lambda lesson: lesson["starts_at"])
    return upcoming, today_count


def overview_context(role, token):
    now = datetime.now(get_current_timezone())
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
    current = []
    for work in assignments:
        if work["status"] != "active" or work.get("attempt_status") not in (None, "", "draft"):
            continue
        deadline = parse_datetime(work["due_at"]).astimezone(get_current_timezone()) if work.get("due_at") else None
        current.append({**work, "deadline": deadline, "deadline_passed": bool(deadline and deadline < now),
                        "due_label": deadline.strftime("%d.%m, %H:%M") if deadline else "Без срока",
                        "open_url": f"/student/assignments/?assignment={work['id']}"})
    current.sort(key=lambda work: (work["deadline"] is None, work["deadline"] or now, -work["id"]))
    data = available("/api/v1/results/summary", token, {})
    latest = sorted(history_rows(data.get("recent", []), "student"),
                    key=lambda row: (row["submitted"], row["id"]), reverse=True)
    return {**context, "priority_work": current[0] if current else None, "current_work": current[1:4],
            "pending_work": [work for work in assignments if work.get("attempt_status") == "submitted"],
            "latest_results": latest[:3]}
