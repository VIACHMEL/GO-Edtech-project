"""Published attempt history and presentation of the scores returned by Go."""

from calendar import Calendar, monthrange
from datetime import date, datetime, timedelta
from urllib.parse import urlencode

from django.urls import reverse
from django.utils.dateparse import parse_datetime
from django.views.decorators.http import require_GET

from django.utils.timezone import get_current_timezone
import backend_client as backend
from learning_ui import homework_navigation, request_error
from reviews_ui import render_private, score_text
from task_bank import EXAMS, SUBJECTS, task_topic


ASSIGNMENTS_PER_PAGE = 10
ATTEMPTS_PER_PAGE = 30
MONTHS = ("Январь", "Февраль", "Март", "Апрель", "Май", "Июнь",
          "Июль", "Август", "Сентябрь", "Октябрь", "Ноябрь", "Декабрь")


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
            submitted = parse_datetime(attempt["submitted_at"] or attempt["result_published_at"]).astimezone(get_current_timezone())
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


def summary_context(params, role, token, navigation, *, student_id=None):
    teacher = role == "teacher"
    student_filter = homework_navigation({"student": params.get("student", "")}).get("student") if teacher and student_id is None else None
    selected = student_id if student_id is not None else int(student_filter) if student_filter else None
    query = dict(navigation)
    if selected is not None:
        query["student_id"] = selected
        if student_id is None:
            navigation["student"] = selected
    cursor = params.get("cursor")
    if cursor:
        query["cursor"] = cursor
    path = "/api/v1/results/summary"
    data = backend.get_json(path + ("?" + urlencode(query) if query else ""), token)
    students = {student["id"]: student["name"] for student in backend.get_teacher_students(token=token)["students"]} if teacher and student_id is None else {}
    page_url = reverse("teacher-student-detail", args=[student_id]) if student_id is not None else reverse("teacher-statistics" if teacher else "student-statistics")
    today = datetime.now(get_current_timezone()).date()
    period = {key: navigation[key] for key in ("from", "to") if key in navigation}
    quick = {"tab": "statistics"} if student_id is not None else {"student": selected} if selected is not None else {}
    if student_id is not None:
        navigation.update(quick)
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
            "total": row["on_time"] + row["late"],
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
        "activity_days": data.get("activity") or [],
        "task_count": data.get("solved", sum(row["count"] for row in topics)),
        "topics": topics,
        "timed": timed, "on_time": on_time, "late": timed - on_time, "timing_unknown": data.get("timing_unknown", 0),
        "on_time_rate": round(100 * on_time / timed) if timed else None,
        "late_rate": round(100 * (timed - on_time) / timed) if timed else None,
        "all_time_url": page_url + ("?" + urlencode(quick) if quick else ""),
        "period_links": period_links,
        "cursor": data["next_cursor"],
        "first_query": page_url + ("?" + urlencode(navigation) if navigation else "") if cursor else "",
        "next_query": "?" + urlencode({**navigation, "cursor": data["next_cursor"]}) if data["next_cursor"] else "",
    }


def chart_activity(params, token, student_id, navigation, content, today):
    month_value = params.get("month", "")
    try:
        month = date.fromisoformat(month_value + "-01") if month_value else None
        if month and not date(1900, 1, 1) <= month < date(9999, 12, 1):
            raise ValueError
    except ValueError as error:
        raise backend.BackendError(400, "Укажите корректный месяц.") from error
    last_result = max((row["display_day"] for row in content["series"]), default=today)
    month = month or last_result.replace(day=1)
    end = month.replace(day=monthrange(month.year, month.month)[1])
    activity = content["activity_days"]
    if month_value or (content["summary"]["count"] and
                       ((content["start"] and content["start"] > month) or (content["end"] and content["end"] < end))):
        query = statistics_range_query(student_id, month, end)
        activity = backend.get_json("/api/v1/results/summary?" + query, token).get("activity", [])
    counts = {date.fromisoformat(row["day"]).day: row["count"] for row in activity
              if month.isoformat()[:7] == row["day"][:7]}
    weekly = params.get("activity") == "week"
    latest = max(counts, default=min(today.day, end.day) if month.month == today.month and month.year == today.year else 1)
    max_week = (end.day - 1) // 7 + 1
    raw_week = params.get("week", "")
    week = int(raw_week) if raw_week in ("1", "2", "3", "4", "5") else (latest - 1) // 7 + 1
    week = min(max_week, week)
    ranges = [(day, min(day + 6, end.day)) for day in range(1, end.day + 1, 7)]
    if weekly:
        first, last = ranges[week - 1]
        ranges = [(day, day) for day in range(first, last + 1)]
    bars = [{"label": str(a) if a == b else f"{a}–{b}",
             "count": sum(counts.get(day, 0) for day in range(a, b + 1))} for a, b in ranges]
    largest = max((bar["count"] for bar in bars), default=0)
    power = 10 ** max(0, len(str(max(1, largest // 4))) - 1)
    step = next(power * value for value in (1, 2, 5, 10) if power * value * 4 >= largest)
    ceiling = step * 4
    for bar in bars:
        bar["height"] = round(bar["count"] * 100 / ceiling)
        bar["peak"] = bar["count"] == largest and largest > 0
    previous = (month - timedelta(days=1)).replace(day=1)
    next_month = (month + timedelta(days=32)).replace(day=1)
    common = {key: value for key, value in navigation.items() if key != "cursor"}
    month_key = lambda day: day.isoformat()[:7]
    month_nav = {
        "back": "?" + urlencode({**common, "month": month_key(previous), **({"activity": "week"} if weekly else {})}) + "#stats-activity",
        "next": "?" + urlencode({**common, "month": month_key(next_month), **({"activity": "week"} if weekly else {})}) + "#stats-activity",
    }
    week_nav = dict(month_nav)
    if weekly:
        week_nav = {
            "back": "?" + urlencode({**common, "month": month_key(previous), "activity": "week", "week": (monthrange(previous.year, previous.month)[1] - 1) // 7 + 1}) + "#stats-volume",
            "next": "?" + urlencode({**common, "month": month_key(next_month), "activity": "week", "week": 1}) + "#stats-volume",
        }
    if weekly and week > 1:
        week_nav["back"] = "?" + urlencode({**common, "month": month_key(month), "activity": "week", "week": week - 1}) + "#stats-volume"
    if weekly and week < max_week:
        week_nav["next"] = "?" + urlencode({**common, "month": month_key(month), "activity": "week", "week": week + 1}) + "#stats-volume"
    days = []
    for row in Calendar().monthdayscalendar(month.year, month.month):
        for day in row:
            count = counts.get(day, 0)
            level = int(count > 0) + int(count > 5) + int(count > 10) + int(count > 20)
            days.append({"date": month.replace(day=day) if day else None, "day": day, "count": count, "level": level})
    return {"days": days, "month": MONTHS[month.month - 1], "year": month.year,
            "key": month_key(month), "month_nav": month_nav, "week_nav": week_nav,
            "controls": common, "weekly": weekly,
            "volume_period": f"{month.replace(day=first):%d.%m}–{month.replace(day=last):%d.%m.%Y}" if weekly else f"{MONTHS[month.month-1]} {month.year}", "bars": bars, "axis": range(ceiling, -1, -step),
            "week_url": "?" + urlencode({**common, "month": month_key(month), "activity": "week"}) + "#stats-volume",
            "month_url": "?" + urlencode({**common, "month": month_key(month)}) + "#stats-volume"}


def statistics_range_query(student_id, start, end):
    query = {"student_id": student_id} if student_id is not None else {}
    return urlencode({**query, "from": start.isoformat(), "to": end.isoformat(), "limit": 1})


def card_statistics(params, token, student_id=None):
    today = datetime.now(get_current_timezone()).date()
    start, end = result_period(params)
    all_time = not start and not end and (params.get("period") == "all" or student_id is None)
    if not start and not end and not all_time:
        start, end = today - timedelta(days=29), today
    navigation = {key: value.isoformat() for key, value in (("from", start), ("to", end)) if value}
    content = summary_context(params, "teacher" if student_id is not None else "student", token, navigation, student_id=student_id)
    content.update(start=start, end=end)
    if all_time:
        navigation["period"] = "all"
    section = params.get("stat_view", "works" if params.get("cursor") else "summary")
    sections = {"summary": "Обзор", "works": "История сдач", "topics": "По номерам", "trend": "Динамика"}
    if section not in sections:
        section = "summary"
    if section != "summary":
        navigation["stat_view"] = section
    common = {key: value for key, value in navigation.items() if key not in {"stat_view", "number"}}
    chosen = {"from": navigation.get("from"), "to": navigation.get("to")}
    period_label = "За всё время" if all_time else "Выбранный период"
    date_links = []
    date_base = {key: value for key, value in navigation.items() if key not in {"period", "from", "to"}}
    for days in (7, 30, 90):
        bounds = {"from": (today - timedelta(days=days - 1)).isoformat(), "to": today.isoformat()}
        text = f"Последние {days} дней"
        if chosen == bounds:
            period_label = text
        date_links.append((text, "?" + urlencode({**date_base, **bounds})))
    date_links.append(("За всё время", "?" + urlencode({**date_base, "period": "all"})))
    previous = {}
    if section == "summary" and content["summary"]["count"] and start and end and start > date(1900, 1, 1):
        previous_end = start - timedelta(days=1)
        previous_start = start - timedelta(days=min((end - start).days + 1, (start - date.min).days))
        query = statistics_range_query(student_id, previous_start, previous_end)
        previous = backend.get_json("/api/v1/results/summary?" + query, token)
    old_timed = previous.get("timed", 0)
    old_late = round(100 * (old_timed - previous.get("on_time", 0)) / old_timed) if old_timed else None
    metrics = [
        ("Средний результат", content["summary"]["percent"], previous.get("summary", {}).get("percent"), "%", "target"),
        ("Проверено работ", content["summary"]["count"], previous.get("summary", {}).get("count"), "", "clipboard"),
        ("Выполнено заданий", content["task_count"], previous.get("solved"), "", "layers"),
        ("Просрочка", content["late_rate"], old_late, "%", "clock"),
    ]
    cards = []
    for label, value, prior, unit, icon in metrics:
        delta = value - prior if value is not None and prior is not None else None
        changed = {"target": ("Результат вырос", "Результат снизился"), "clock": ("Просрочка выросла", "Просрочка снизилась"),
                   "clipboard": ("Проверено больше работ", "Проверено меньше работ"), "layers": ("Выполнено больше заданий", "Выполнено меньше заданий")}
        cards.append({"label": label, "meaning": changed[icon][0 if delta and delta > 0 else 1],
                      "tone": "neutral" if icon in ("clipboard", "layers") else "good" if bool(delta and delta > 0) != (icon == "clock") else "poor", "value": f"{value}{unit}" if value is not None else "—", "icon": icon,
                      "delta": f"{delta:+d}" + (" п.п." if unit else "") if delta else "",
                      "direction": "up" if delta and delta > 0 else "down"})
    topics = []
    for item in content["topics"]:
        if item["task_number"] is None or not item["count"]:
            continue
        total = item["count"]
        counts = [item.get("correct", 0), item.get("partial", 0), item.get("incorrect", 0)]
        topics.append({**item, "segments": [{"status": state, "label": label, "count": count,
                                            "width": round(100 * count / total, 3)}
                                           for count, (state, label) in zip(counts, (("correct", "Верно"), ("partial", "Частично"), ("incorrect", "С ошибкой")))],
                       "correct_rate": round(100 * counts[0] / total) if sum(counts) == total else None})
    topics.sort(key=lambda item: (item["task_number"], item["subject_label"], item["exam_label"]))
    content.update({
        "card_navigation": navigation, "overview_topics": topics[:6], "cards": cards, "statistics_view": section,
        "latest_works": sorted(content["trend"], key=lambda row: (row["submitted"], row["id"]), reverse=True)[:3],
        "statistics_tabs": [{"label": label, "url": "?" + urlencode({**common, "stat_view": key}), "active": section == key}
                            for key, label in sections.items()],
        "period_title": period_label, "date_links": date_links, "date_fields": date_base,
        "activity": chart_activity(params, token, student_id, common, content, today)
        if section == "summary" and params.get("export") != "csv" else None,
        "next_query": "?" + urlencode({**navigation, "cursor": content["cursor"]}) if content["cursor"] else "",
        "first_query": "?" + urlencode(navigation) if params.get("cursor") else "",
    })
    return content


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
        elif not teacher:
            content = card_statistics(request.GET, token)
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
    template = "student_comments.html" if comments_only else "result_history.html" if teacher else "student_statistics.html"
    return render_private(request, template, context)
