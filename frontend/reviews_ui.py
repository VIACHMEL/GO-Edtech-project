"""Views for teacher grading and the student's published result."""

import re

from django.http import Http404, HttpResponse
from django.shortcuts import redirect, render
from django.urls import reverse
from django.views.decorators.http import require_GET, require_POST

import backend_client as backend
from learning_ui import assignment_list, request_error


PHOTO_NAME = re.compile(r"[a-f0-9]{64}\.(?:jpg|png)")


def attempt_context(request, attempt_id, role):
    token = request.COOKIES.get("go_session", "")
    profile = backend.get_json("/api/v1/me", token)
    if profile["role"] != role:
        raise backend.BackendError(403, "Этот раздел недоступен для вашей роли.")
    path = f"/api/v1/attempts/{attempt_id}"
    attempt = backend.get_json(path, token)
    if role == "student" and attempt["status"] == "draft":
        return {"attempt": attempt}
    assignment = backend.get_json(f"/api/v1/assignments/{attempt['assignment_id']}", token)
    answers = backend.get_json(path + "/answers", token)
    is_teacher = role == "teacher"
    for answer in answers:
        data = (answer.get("data" if is_teacher else "answer_data") or {})
        photos = data.get("photos")
        if isinstance(photos, list):
            answer["photo_urls"] = [
                reverse("attempt-photo", args=[attempt_id, answer["worksheet_item_id"], name])
                for name in photos if isinstance(name, str) and PHOTO_NAME.fullmatch(name)
            ]
    return {"profile": profile, "attempt": attempt, "assignment": assignment, "answers": answers}


def render_private(request, template, context, status=200):
    response = render(request, template, context, status=status)
    response["Cache-Control"] = "no-store"
    return response


@require_GET
def teacher_reviews(request):
    return assignment_list(request, "teacher", review_mode=True)


def render_teacher_review(request, attempt_id, error=None):
    try:
        context = attempt_context(request, attempt_id, "teacher")
    except backend.BackendError as failure:
        return request_error(failure)
    context.update({
        "page_title": "Проверка работы", "active_page": "reviews",
        "error_message": error.message if error else "",
    })
    return render_private(request, "teacher_review.html", context, status=error.status if error else 200)


@require_GET
def teacher_review(request, attempt):
    return render_teacher_review(request, attempt)


@require_POST
def review_answer(request, attempt, item):
    action = request.POST.get("action")
    if action not in {"auto-grade", "review"}:
        raise Http404("Действие не найдено.")
    rev = request.POST.get("revision", "")
    if not rev.isascii() or not rev.isdecimal() or len(rev) > 10 or int(rev) > 2147483647:
        return request_error(backend.BackendError(400, "Некорректная версия ответа. Обновите страницу."))
    payload = {"revision": int(rev)}
    if action == "review":
        payload.update(score=request.POST.get("score", "").strip().replace(",", "."), comment=request.POST.get("comment", ""))
    try:
        backend.get_json(f"/api/v1/attempts/{attempt}/answers/{item}/{action}",
                         request.COOKIES.get("go_session", ""), "POST", payload)
    except backend.BackendError as error:
        return render_teacher_review(request, attempt, error)
    return redirect(reverse("teacher-review", args=[attempt]) + f"#answer-{item}")


@require_POST
def publish_result(request, attempt):
    try:
        backend.get_json(f"/api/v1/attempts/{attempt}/publish", request.COOKIES.get("go_session", ""), "POST")
    except backend.BackendError as error:
        return render_teacher_review(request, attempt, error)
    return redirect("teacher-review", attempt=attempt)


@require_GET
def student_result(request, attempt):
    try:
        context = attempt_context(request, attempt, "student")
    except backend.BackendError as error:
        return request_error(error)
    if context["attempt"]["status"] == "draft":
        return redirect(f"/solve/?attempt={attempt}")
    context.update({
        "page_title": "Результат работы", "active_page": "assignments",
        "workspace_home": "/student/", "workspace_role": "Ученик", "workspace_label": "Кабинет ученика",
        "immediate_feedback": context["assignment"].get("feedback_mode") == "immediate"
        and context["attempt"]["status"] == "submitted",
    })
    return render_private(request, "student_result.html", context)


@require_GET
def attempt_photo(request, attempt, item, filename):
    if not PHOTO_NAME.fullmatch(filename):
        raise Http404("Фотография не найдена.")
    try:
        content, mime = backend.get_private_photo(
            f"/api/v1/attempts/{attempt}/answers/{item}/photos/{filename}", request.COOKIES.get("go_session", ""),
        )
    except backend.BackendError as error:
        return request_error(error)
    response = HttpResponse(content, content_type=mime)
    response["Cache-Control"] = "no-store"
    response["X-Content-Type-Options"] = "nosniff"
    return response
