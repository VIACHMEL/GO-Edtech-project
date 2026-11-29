"""HTTP calls from Django forms to the existing Go learning API."""

import json
from uuid import UUID, uuid4

from django.http import HttpResponse, JsonResponse
from django.shortcuts import redirect, render
from django.views.decorators.http import require_GET, require_POST

import backend_client as backend


@require_POST
def save_worksheet(request):
    try:
        payload = json.loads(request.body)
        worksheet_id = payload.pop("worksheet_id", 0)
        if type(worksheet_id) is not int or not 0 <= worksheet_id < 2**63:
            raise ValueError
    except (ValueError, TypeError, AttributeError):
        return JsonResponse({"error": "Некорректный черновик."}, status=400)
    path = "/api/v1/teacher/worksheets"
    path += f"/{worksheet_id}/draft" if worksheet_id else "/draft"
    return go_json_response(lambda: backend.get_json(
        path, request.COOKIES.get("go_session", ""),
        "PUT" if worksheet_id else "POST", payload,
    ))


def builder_assignment_context(request, token):
    worksheet_id = request.GET.get("worksheet", "")
    if not worksheet_id.isascii() or not worksheet_id.isdecimal() or len(worksheet_id) > 19:
        return {}
    worksheet = backend.get_json(f"/api/v1/teacher/worksheets/{worksheet_id}", token)
    students = backend.get_teacher_students(token=token)["students"]
    groups = backend.get_teacher_groups(status="active", token=token)["groups"]
    return {"worksheet": worksheet, "students": students, "groups": groups, "distribution": str(uuid4())}


def request_error(error):
    if error.status == 401:
        return redirect("/login/")
    return HttpResponse(error.message, status=error.status, content_type="text/plain; charset=utf-8")


@require_POST
def assign_worksheet(request):
    token = request.COOKIES.get("go_session", "")
    recipient = request.POST.get("recipient", "")
    kind, _, target = recipient.partition(":")
    if not recipient:
        kind, target = "student", request.POST.get("student_id", "")
    mode = request.POST.get("feedback_mode", "teacher_review")
    try:
        worksheet_id = int(request.POST.get("worksheet_id", ""))
        target_id = int(target)
        distribution = str(UUID(request.POST.get("distribution", "")))
        if kind not in ("student", "group") or not 0 < target_id < 2**63 or not 0 < worksheet_id < 2**63:
            raise ValueError
    except ValueError:
        return request_error(backend.BackendError(400, "Выберите вариант и получателя."))
    if mode not in ("teacher_review", "immediate"):
        return request_error(backend.BackendError(400, "Выберите режим проверки."))
    path = "/api/v1/teacher/assignments"
    if kind == "group":
        path += "/group"
    try:
        assignment = backend.get_json(path, token, "POST", {
            "worksheet_id": worksheet_id, f"{kind}_id": target_id,
            "distribution": distribution, "feedback_mode": mode,
        })
    except backend.BackendError as error:
        return request_error(error)
    if kind == "group":
        return redirect("/teacher/assignments/")
    return redirect(f"/teacher/assignments/?assignment={assignment['id']}")


def assignment_list(request, role, review_mode=False):
    token = request.COOKIES.get("go_session", "")
    try:
        profile = backend.get_json("/api/v1/me", token)
        assignments = backend.get_json(f"/api/v1/{role}/assignments", token)
        students = {}
        if role == "teacher":
            students = {s["id"]: s["name"] for s in backend.get_teacher_students(token=token)["students"]}
        selected = next((a for a in assignments if str(a["id"]) == request.GET.get("assignment")), None)
        attempts = backend.get_json(f"/api/v1/assignments/{selected['id']}/attempts", token) if selected else []
    except backend.BackendError as error:
        return request_error(error)
    for assignment in assignments:
        assignment["student_name"] = students.get(assignment["student_id"], "")
    base = "/teacher/reviews/" if review_mode else f"/{role}/assignments/"
    title = "Проверка работ" if review_mode else "Домашние работы" if role == "teacher" else "Мои задания"
    if review_mode:
        attempts = [attempt for attempt in attempts if attempt["status"] != "draft"]
    response = render(request, "live_assignments.html", {
        "profile": profile, "live": True, "base_template": f"{role}_base.html",
        "workspace_home": f"/{role}/", "workspace_role": "Преподаватель" if role == "teacher" else "Ученик",
        "page_title": title, "active_page": "reviews" if review_mode else "assignments", "base_url": base,
        "assignments": assignments, "selected": selected, "attempts": attempts,
        "is_teacher": role == "teacher", "review_mode": review_mode,
        "can_start": selected and selected["status"] == "active" and role == "student"
        and (any(a["status"] == "draft" for a in attempts) or len(attempts) < selected["max_attempts"]),
    })
    response["Cache-Control"] = "no-store"
    return response


@require_GET
def teacher_assignments(request):
    return assignment_list(request, "teacher")


@require_GET
def student_assignments(request):
    return assignment_list(request, "student")


@require_POST
def start_attempt(request, assignment):
    try:
        result = backend.get_json(
            f"/api/v1/assignments/{assignment}/start", request.COOKIES.get("go_session", ""), "POST",
        )
    except backend.BackendError as error:
        return request_error(error)
    return redirect(f"/solve/?attempt={result['id']}")


def go_json_response(call):
    try:
        return JsonResponse(call())
    except backend.BackendError as error:
        return JsonResponse({"error": error.message}, status=error.status)


@require_POST
def save_answer(request, attempt, item):
    try:
        payload = json.loads(request.body)
        text, revision = payload["text"], payload["expected_revision"]
        if not isinstance(text, str) or type(revision) is not int or revision < 0:
            raise ValueError
    except (KeyError, TypeError, ValueError):
        return JsonResponse({"error": "Некорректный ответ."}, status=400)
    token = request.COOKIES.get("go_session", "")
    path = f"/api/v1/attempts/{attempt}/answers"

    def save():
        answers = backend.get_json(path, token)
        saved_answer = next((a for a in answers if a["worksheet_item_id"] == item), None)
        if saved_answer is None:
            raise backend.BackendError(404, "Ответ не найден.")
        return backend.get_json(f"{path}/{item}", token, "PUT", {
            "text": text, "data": saved_answer.get("answer_data"), "expected_revision": revision,
        })

    return go_json_response(save)


@require_POST
def submit_attempt(request, attempt):
    return go_json_response(lambda: backend.get_json(
        f"/api/v1/attempts/{attempt}/submit", request.COOKIES.get("go_session", ""), "POST",
    ))
