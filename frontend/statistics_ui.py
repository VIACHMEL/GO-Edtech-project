"""Published attempt history and presentation of the scores returned by Go."""

from datetime import date
from decimal import Decimal
from urllib.parse import urlencode

from django.urls import reverse
from django.utils.dateparse import parse_datetime
from django.views.decorators.http import require_GET

import backend_client as backend
from learning_ui import MOSCOW, homework_navigation, request_error
from reviews_ui import render_private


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


def summarize_results(rows):
    score = sum((row["score"] for row in rows), Decimal(0))
    maximum = sum((row["maximum"] for row in rows), Decimal(0))
    return {"count": len(rows), "score": score, "maximum": maximum,
            "percent": round(score * 100 / maximum) if maximum else None}


def read_result_history(assignments, start, end, students, token, role, *, comments_only=False):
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
    rows, worksheet_items = [], {}
    for submitted, attempt_id, assignment, number in candidates[:ATTEMPTS_PER_PAGE]:
        answers = backend.get_json(f"/api/v1/attempts/{attempt_id}/answers", token)
        row = {
            "title": assignment["worksheet_title"], "student_id": assignment["student_id"],
            "student": students.get(assignment["student_id"]), "number": number, "submitted": submitted,
            "url": reverse("teacher-review" if role == "teacher" else "student-result", args=[attempt_id]),
        }
        if comments_only:
            comments = [
                {"item_id": answer["worksheet_item_id"], "position": answer["position"], "text": result["comment"]}
                for answer in answers
                if (result := answer.get("result")) and result.get("comment", "").strip()
            ]
            if comments:
                rows.append({**row, "comments": comments})
            continue
        if role == "teacher":
            worksheet_id = assignment["worksheet_id"]
            if worksheet_id not in worksheet_items:
                worksheet = backend.get_json(f"/api/v1/teacher/worksheets/{worksheet_id}", token)
                worksheet_items[worksheet_id] = {item["id"]: item for item in worksheet["items"]}
            items = worksheet_items[worksheet_id]
            pairs = [(answer["score"], items[answer["worksheet_item_id"]]["max_score"])
                     for answer in answers if answer["score"] is not None]
        else:
            pairs = [(answer["result"]["score"], answer["max_score"]) for answer in answers if answer.get("result")]
        score = sum((Decimal(earned) for earned, _ in pairs), Decimal(0))
        maximum = sum((Decimal(available) for _, available in pairs), Decimal(0))
        rows.append({**row, "score": score, "maximum": maximum,
                     "percent": round(score * 100 / maximum) if maximum else None})
    return rows, len(candidates) > ATTEMPTS_PER_PAGE


@require_GET
def result_history(request, role, comments_only=False):
    token = request.COOKIES.get("go_session", "")
    teacher = role == "teacher"
    try:
        start, end = result_period(request.GET)
        params = {"before_id": request.GET.get("before_id", "")}
        if teacher:
            params["student"] = request.GET.get("student", "")
        navigation = homework_navigation(params)
        profile = backend.get_json("/api/v1/me", token)
        if profile["role"] != role:
            raise backend.BackendError(403, "Этот раздел недоступен для вашей роли.")
        students = {student["id"]: student["name"] for student in
                    backend.get_teacher_students(token=token)["students"]} if teacher else {}
        selected = int(navigation["student"]) if "student" in navigation else None
        if selected and selected not in students:
            raise backend.BackendError(404, "Ученик не найден.")
        query = {"limit": ASSIGNMENTS_PER_PAGE + 1}
        before = navigation.pop("before_id", None)
        if before:
            query["before_id"] = before
        assignments = backend.get_json(f"/api/v1/{role}/assignments?" + urlencode(query), token)
        has_more = len(assignments) > ASSIGNMENTS_PER_PAGE
        page = assignments[:ASSIGNMENTS_PER_PAGE]
        displayed = [assignment for assignment in page if not selected or assignment["student_id"] == selected]
        rows, truncated = read_result_history(displayed, start, end, students, token, role, comments_only=comments_only)
    except backend.BackendError as error:
        return request_error(error)
    for key, value in (("from", start), ("to", end)):
        if value:
            navigation[key] = value.isoformat()
    page_name = "student-comments" if comments_only else "teacher-statistics" if teacher else "student-statistics"
    page_url = reverse(page_name)
    context = {
        "profile": profile, "base_template": f"{role}_base.html", "teacher": teacher,
        "page_title": "Комментарии" if comments_only else "Статистика и история",
        "active_page": "comments" if comments_only else "statistics",
        "workspace_home": f"/{role}/", "workspace_role": "Преподаватель" if teacher else "Ученик",
        "workspace_label": "Кабинет преподавателя" if teacher else "Кабинет ученика",
        "students": students, "selected": selected, "start": start, "end": end, "rows": rows,
        "truncated": truncated, "attempt_limit": ATTEMPTS_PER_PAGE, "limited": bool(before or has_more or truncated),
        "first_query": page_url + ("?" + urlencode(navigation) if navigation else "") if before else "",
        "next_query": "?" + urlencode({**navigation, "before_id": page[-1]["id"]}) if has_more else "",
    }
    if comments_only:
        return render_private(request, "student_comments.html", context)
    by_student = {}
    if teacher and not selected:
        for row in rows:
            by_student.setdefault(row["student_id"], []).append(row)
    student_results = [{"name": students.get(student_id, "Ученик"), **summarize_results(results)}
                       for student_id, results in by_student.items()]
    context.update({
        "summary": summarize_results(rows), "student_results": student_results,
        "trend": list(reversed([row for row in rows if row["percent"] is not None][:10])),
    })
    return render_private(request, "result_history.html", context)
