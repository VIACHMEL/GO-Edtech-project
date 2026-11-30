"""Views for teacher grading and the student's published result."""

from decimal import Decimal

from django.http import Http404, HttpResponse
from django.shortcuts import redirect, render
from django.urls import reverse
from django.views.decorators.http import require_GET, require_POST

import backend_client as backend
from learning_ui import PHOTO_NAME, answer_photo_urls, assignment_list, request_error
from task_bank import WORKSHEET_TITLE_LIMIT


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
    answers = backend.get_json(path + "/answers?view=review", token)
    is_teacher = role == "teacher"
    for answer in answers:
        data = answer.get("data" if is_teacher else "answer_data")
        if data:
            answer["photo_urls"] = answer_photo_urls(attempt_id, answer["worksheet_item_id"], data)
        answer["content_text"] = answer.get("content", "")
    selected_item = request.GET.get("item", "")
    active = next((answer for answer in answers if str(answer.get("worksheet_item_id")) == selected_item), None)
    return {
        "profile": profile, "attempt": attempt, "assignment": assignment, "answers": answers,
        "active_answer": active or (answers[0] if answers else None),
    }


def score_summary(answers, *, teacher=False):
    scores = [answer.get("score") if teacher else (answer.get("result") or {}).get("score") for answer in answers]
    graded = [Decimal(score) for score in scores if score is not None]
    maximum = sum((Decimal(answer.get("max_score") or "0") for answer in answers), Decimal(0))
    earned = sum(graded, Decimal(0))
    return {
        "score": format(earned.normalize(), "f"), "max_score": format(maximum.normalize(), "f"),
        "percentage": round(100 * earned / maximum) if maximum else None,
        "graded": len(graded),
    }


def render_private(request, template, context, status=200):
    response = render(request, template, context, status=status)
    response["Cache-Control"] = "no-store"
    return response


@require_GET
def teacher_reviews(request):
    return assignment_list(request, "teacher", review_mode=True)


def render_teacher_review(request, attempt_id, error=None, *, context=None):
    if context is None:
        try:
            context = attempt_context(request, attempt_id, "teacher")
        except backend.BackendError as failure:
            return request_error(failure)
    context.update({
        "can_create_correction": context["attempt"]["status"] == "reviewed"
        and bool(context["attempt"].get("result_published_at"))
        and any(answer.get("is_correct") is False for answer in context["answers"]),
        "page_title": "Проверка работы", "active_page": "reviews",
        "error_message": error.message if error else "",
        "score_summary": score_summary(context["answers"], teacher=True),
    })
    return render_private(request, "teacher_review.html", context, status=error.status if error else 200)


@require_GET
def teacher_review(request, attempt):
    return render_teacher_review(request, attempt)


@require_POST
def create_correction(request, attempt):
    try:
        context = attempt_context(request, attempt, "teacher")
    except backend.BackendError as error:
        return request_error(error)
    selected = set(request.POST.getlist("item"))
    incorrect = {str(answer["worksheet_item_id"]) for answer in context["answers"] if answer.get("is_correct") is False}
    token = request.COOKIES.get("go_session", "")
    try:
        if context["attempt"]["status"] != "reviewed" or not context["attempt"].get("result_published_at"):
            raise backend.BackendError(409, "Сначала опубликуйте результат проверки.")
        if not selected or not selected <= incorrect:
            raise backend.BackendError(400, "Выберите задания с ошибками в этой попытке.")
        worksheet_id = context["attempt"]["worksheet_id"]
        source = backend.get_json(f"/api/v1/teacher/worksheets/{worksheet_id}", token)
        items = [
            {"task_version_id": item["task_version_id"], "max_score": item["max_score"], "settings": item["settings"]}
            for item in sorted(source["items"], key=lambda item: item["position"]) if str(item["id"]) in selected
        ]
        if len(items) != len(selected):
            raise backend.BackendError(409, "Состав исходного варианта изменился. Обновите страницу.")
        draft = backend.get_json("/api/v1/teacher/worksheets/draft", token, "POST", {
            "title": f"Работа над ошибками · {source['title']}"[:WORKSHEET_TITLE_LIMIT],
            "subject": source["subject"], "max_attempts": 1, "expected_revision": 0, "items": items,
        })
    except backend.BackendError as error:
        return render_teacher_review(request, attempt, error, context=context)
    return redirect(f"/teacher/builder/?draft={draft['id']}")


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
    return redirect(reverse("teacher-review", args=[attempt]) + f"?item={item}#answer-{item}")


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
        "score_summary": score_summary(context["answers"]),
    })
    section = request.GET.get("view", "result")
    published = bool(context["attempt"].get("result_published_at"))
    incorrect = [answer for answer in context["answers"] if (answer.get("result") or {}).get("is_correct") is False] if published else []
    comments = [answer for answer in context["answers"] if (answer.get("result") or {}).get("comment")] if published else []
    if section == "errors" and incorrect:
        selected = next((answer for answer in incorrect if answer == context["active_answer"]), incorrect[0])
    elif section == "comments" and comments:
        selected = next((answer for answer in comments if answer == context["active_answer"]), comments[0])
    else:
        section, selected = "result", None
    context.update(result_section=section, selected_answer=selected, incorrect_answers=incorrect, commented_answers=comments)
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
