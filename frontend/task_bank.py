"""Task bank backed by the existing Go catalog and worksheet draft endpoints."""

from urllib.parse import urlencode

from django.shortcuts import redirect, render
from django.views.decorators.http import require_http_methods

import backend_client as backend
from learning_ui import request_error


FILTERS = ("subject", "year", "task_number", "task_type", "limit")
SUBJECTS = {"math": "Математика", "informatics": "Информатика"}
TASK_TYPES = {"short_answer": "Краткий ответ", "extended_answer": "Развёрнутый ответ"}


def draft_from_bank(request, token):
    choices = request.POST.getlist("task")
    subject = ""
    version_ids = []
    if not 1 <= len(choices) <= 100:
        raise backend.BackendError(400, "Выберите от 1 до 100 заданий.")
    for choice in choices:
        version, _, selected_subject = choice.partition(":")
        if len(version) > 19 or not version.isascii() or not version.isdecimal() or not 0 < int(version) < 2**63:
            raise backend.BackendError(400, "Некорректная версия задания.")
        if not selected_subject or (subject and subject != selected_subject):
            raise backend.BackendError(400, "Выберите задания по одному предмету.")
        subject = selected_subject
        version_ids.append(int(version))
    result = backend.get_json("/api/v1/teacher/worksheets/draft", token, "POST", {
        "title": "Новый вариант", "subject": subject, "max_attempts": 1, "expected_revision": 0,
        "items": [{"task_version_id": version, "max_score": "1.00"} for version in dict.fromkeys(version_ids)],
    })
    return redirect(f"/teacher/builder/?draft={result['id']}")


@require_http_methods(["GET", "POST"])
def teacher_bank(request):
    token = request.COOKIES.get("go_session", "")
    if request.method == "POST":
        try:
            return draft_from_bank(request, token)
        except backend.BackendError as error:
            return request_error(error)

    filters = {name: request.GET.get(name, "").strip() for name in FILTERS}
    filters["limit"] = filters["limit"] or "20"
    try:
        profile = backend.get_json("/api/v1/me", token)
        if profile["role"] != "teacher":
            raise backend.BackendError(403, "Требуется роль преподавателя.")
        query = urlencode({name: value for name, value in filters.items() if value})
        tasks = backend.get_json("/api/v1/teacher/tasks?" + query, token)
    except backend.BackendError as error:
        return request_error(error)
    for task in tasks:
        task["subject_label"] = SUBJECTS.get(task["subject"], task["subject"])
        task["type_label"] = TASK_TYPES.get(task["task_type"], task["task_type"])
    response = render(request, "teacher_bank.html", {
        "profile": profile, "page_title": "Банк заданий", "active_page": "bank",
        "tasks": tasks, "filters": filters, "subjects": SUBJECTS, "task_types": TASK_TYPES,
    })
    response["Cache-Control"] = "no-store"
    return response
