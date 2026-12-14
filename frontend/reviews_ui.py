"""Views for teacher grading and the student's published result."""

from decimal import Decimal
from html import unescape
import re
from urllib.parse import urlencode

from django.http import Http404, HttpResponse
from django.shortcuts import redirect, render
from django.urls import reverse
from django.utils.html import strip_tags
from django.views.decorators.http import require_GET, require_POST

import backend_client as backend
from learning_ui import PHOTO_NAME, answer_photo_urls, assignment_list, homework_navigation, request_error
from task_bank import WORKSHEET_TITLE_LIMIT


def score_text(value):
    return "" if value is None else format(Decimal(str(value)).normalize(), "f").replace(".", ",")


def condition_excerpt(markup):
    # Navigation is plain text; keep the full typeset formula in the condition, not raw TeX in the index.
    text = unescape(strip_tags(markup or ""))
    text = re.sub(r"\\\(.*?\\\)|\\\[.*?\\\]|\$\$.*?\$\$", "…", text, flags=re.DOTALL)
    return " ".join(text.split())


def attempt_context(request, attempt_id, role, *, selected_item=None):
    token = request.COOKIES.get("go_session", "")
    profile = backend.get_json("/api/v1/me", token)
    if profile["role"] != role:
        raise backend.BackendError(403, "Этот раздел недоступен для вашей роли.")
    path = f"/api/v1/attempts/{attempt_id}"
    attempt = backend.get_json(path, token)
    if role == "student" and attempt["status"] == "draft":
        return {"attempt": attempt}
    assignment = backend.get_json(f"/api/v1/assignments/{attempt['assignment_id']}", token)
    if role=="student" and assignment.get("lesson_id") and not attempt.get("result_published_at"):
        return {"attempt":attempt,"assignment":assignment,"waiting_lesson":assignment["lesson_id"]}
    answers = backend.get_json(path + "/answers?view=review", token)
    is_teacher = role == "teacher"
    for answer in answers:
        data = answer.get("data" if is_teacher else "answer_data")
        if data:
            answer["photo_urls"] = answer_photo_urls(attempt_id, answer["worksheet_item_id"], data)
        answer["content_text"] = answer.get("content", "")
        answer["condition_excerpt"] = condition_excerpt(answer.get("condition_html") or answer["content_text"])
        result = answer if is_teacher else (answer.get("result") or {})
        value = result.get("score")
        answer["display_score"] = score_text(value)
        answer["display_maximum"] = score_text(answer.get("max_score"))
        if is_teacher:
            exam = {"oge":"ОГЭ", "ege":"ЕГЭ"}.get(answer.get("exam_type"))
            if exam and answer.get("exam_number"):
                answer["catalog_label"] = f"{exam} № {answer['exam_number']}"
            maximum = Decimal(str(answer.get("max_score") or 0))
            # Existing variants may use fractional scores; never offer a score above this item’s maximum.
            choices={Decimal(i) for i in range(min(int(maximum),100)+1)} | {maximum}
            if value is not None: choices.add(Decimal(str(value)))
            answer["score_choices"]=[(format(c,"f"),score_text(c),value is not None and c==Decimal(str(value))) for c in sorted(choices)]
        if result.get("is_correct") is True:
            answer["mark"], answer["mark_label"] = "correct", "Верно"
        elif result.get("is_correct") is False:
            answer["mark"], answer["mark_label"] = ("partial", "Частично") if value and Decimal(value) > 0 else ("incorrect", "Есть ошибка")
        elif value is not None:
            answer["mark"], answer["mark_label"] = "graded", "Проверено"
        elif attempt["status"] == "draft":
            answer["mark"], answer["mark_label"] = "pending", "Без ответа" if answer.get("live_state") == -1 else "В работе"
        else:
            answer["mark"], answer["mark_label"] = "pending", "Не проверено"
        answer["can_select_auto_grade"] = bool(is_teacher and attempt["status"] == "submitted" and value is None
                                                and answer.get("can_auto_grade") and answer.get("grade_status") not in {"auto", "manual"})
    selected_item = request.GET.get("item", "") if selected_item is None else str(selected_item)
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
        "score": score_text(earned), "max_score": score_text(maximum),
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


def review_queue_filters(request, default="review"):
    try:
        filters = homework_navigation(request.GET)
    except backend.BackendError:
        filters = {}
    if filters.get("tab") not in {"review", "reviewed", "lesson"}:
        filters["tab"] = default
    return filters


def render_teacher_review(request, attempt_id, error=None, *, context=None, selected_item=None, form_values=None):
    if context is None:
        try:
            context = attempt_context(request, attempt_id, "teacher", selected_item=selected_item)
        except backend.BackendError as failure:
            return request_error(failure)
    status = context["attempt"]["status"]
    queue = review_queue_filters(request, "lesson" if context["assignment"].get("lesson_id") else "reviewed" if status == "reviewed" else "review")
    summary = score_summary(context["answers"], teacher=True)
    if status == "submitted" and not (error or selected_item or request.GET.get("item")):
        answers = context["answers"]
        first_error = next((answer for answer in answers if answer.get("is_correct") is False), context["active_answer"])
        context["active_answer"] = next((answer for answer in answers if answer.get("score") is None), first_error)
    current = context["active_answer"]
    if current:
        index = context["answers"].index(current)
        sequence = context["answers"][index + 1:] + context["answers"][:index]
        context["next_error"] = next((answer for answer in sequence if answer.get("is_correct") is False), None)
        context["previous_answer"] = context["answers"][index - 1] if index else None
        context["next_answer"] = context["answers"][index + 1] if index + 1 < len(context["answers"]) else None
    if form_values and current:
        raw = str(form_values.get("score","")).replace(",",".")
        current["score_choices"]=[(key,label,raw==key) for key,label,_ in current.get("score_choices",[])]
    incorrect_answers = [answer for answer in context["answers"] if answer.get("is_correct") is False]
    title = context["assignment"].get("worksheet_title") or "Проверка работы"
    context.update({
        "has_pending_auto": any(a["can_select_auto_grade"] for a in context["answers"]),
        "review_title": title,
        "can_create_correction": status == "reviewed"
        and bool(context["attempt"].get("result_published_at"))
        and bool(incorrect_answers),
        "incorrect_answers": incorrect_answers,
        "comment_count": sum(bool(str(answer.get("comment") or "").strip()) for answer in context["answers"]),
        "can_publish": status == "submitted" and bool(context["answers"]) and summary["graded"] == len(context["answers"]),
        "review_query": urlencode(queue),
        "review_queue_url": reverse("teacher-assignments") + "?" + urlencode(queue),
        "form_values": form_values,
        "page_title": "Проверка работы", "active_page": "reviews",
        "error_message": error.message if error else "",
        "score_summary": summary,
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
    form_values = None
    if action == "review":
        score = request.POST.get("score", "").strip()
        comment = request.POST.get("comment", "")
        payload.update(score=score.replace(",", "."), comment=comment)
        form_values = {"score": score[:20], "comment": comment[:5000]}
    try:
        backend.get_json(f"/api/v1/attempts/{attempt}/answers/{item}/{action}",
                         request.COOKIES.get("go_session", ""), "POST", payload)
    except backend.BackendError as error:
        return render_teacher_review(request, attempt, error, selected_item=item, form_values=form_values)
    query = urlencode({"item": item, **review_queue_filters(request)})
    return redirect(reverse("teacher-review", args=[attempt]) + f"?{query}")


@require_POST
def review_selection(request, attempt):
    try:
        context = attempt_context(request, attempt, "teacher")
    except backend.BackendError as error:
        return request_error(error)
    chosen = set(request.POST.getlist("item"))
    candidates = {f"{answer['worksheet_item_id']}:{answer['answer_revision']}": answer
                  for answer in context["answers"] if answer["can_select_auto_grade"]}
    if context["attempt"]["status"] != "submitted" or not chosen or not chosen <= candidates.keys():
        return render_teacher_review(request, attempt, backend.BackendError(
            409, "Выберите задания, доступные для автопроверки. Если ответы изменились, обновите страницу."), context=context)
    token = request.COOKIES.get("go_session", "")
    completed = 0
    for key, answer in candidates.items():
        if key not in chosen:
            continue
        item = answer["worksheet_item_id"]
        try:
            backend.get_json(f"/api/v1/attempts/{attempt}/answers/{item}/auto-grade",
                             token, "POST", {"revision": answer["answer_revision"]})
        except backend.BackendError as error:
            return render_teacher_review(request, attempt, backend.BackendError(
                error.status, f"Проверено {completed} из {len(chosen)} выбранных. {error.message}"))
        completed += 1
    return redirect(reverse("teacher-review", args=[attempt]) + "?" + urlencode(review_queue_filters(request)))


@require_POST
def publish_result(request, attempt):
    try:
        backend.get_json(f"/api/v1/attempts/{attempt}/publish", request.COOKIES.get("go_session", ""), "POST")
    except backend.BackendError as error:
        return render_teacher_review(request, attempt, error)
    query = urlencode(review_queue_filters(request, "reviewed"))
    return redirect(reverse("teacher-review", args=[attempt]) + "?" + query)


@require_GET
def student_result(request, attempt):
    try:
        context = attempt_context(request, attempt, "student")
    except backend.BackendError as error:
        return request_error(error)
    if context.get("waiting_lesson"):
        return redirect("student-lesson-room", lesson=context["waiting_lesson"])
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
        section_answers = incorrect
    elif section == "comments" and comments:
        section_answers = comments
    elif section == "result" and published and any(
        str(a.get("worksheet_item_id")) == request.GET.get("item") for a in context["answers"]
    ):
        section_answers = context["answers"]
    else:
        section, section_answers = "result", []
    selected = next((answer for answer in section_answers if answer == context["active_answer"]), section_answers[0] if section_answers else None)
    context.update(result_section=section, selected_answer=selected, section_answers=section_answers,
                   incorrect_answers=incorrect, commented_answers=comments)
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
