"""Task bank and preview backed by the Go catalog and worksheet API."""

import json
from urllib.parse import urlencode

from django.http import Http404, JsonResponse
from django.shortcuts import redirect, render
from django.views.decorators.http import require_GET, require_POST, require_http_methods

import backend_client as backend
from learning_ui import request_error


FILTERS = ("subject", "year", "task_number", "task_type", "limit", "id", "exam_type", "difficulty")
SUBJECTS = {"math": "Математика", "informatics": "Информатика"}
TASK_TYPES = {"short_answer": "Краткий ответ", "extended_answer": "Развёрнутый ответ"}
EXAMS = {"ege": "ЕГЭ", "oge": "ОГЭ"}
DIFFICULTIES = {"base": "Базовый", "advanced": "Средний", "high": "Сложный", "unknown": "Сложность не указана"}
WORKSHEET_TITLE_LIMIT = 200


def label_tasks(tasks):
    for task in tasks:
        task["subject_label"] = SUBJECTS.get(task["subject"], task["subject"])
        task["type_label"] = TASK_TYPES.get(task["task_type"], task["task_type"])
        task["difficulty_label"] = DIFFICULTIES.get(task.get("difficulty"), DIFFICULTIES["unknown"])
        task["exam_label"] = EXAMS.get(task.get("exam_type"), "")


def teacher_profile(token):
    profile = backend.get_json("/api/v1/me", token)
    if profile["role"] != "teacher":
        raise backend.BackendError(403, "Требуется роль преподавателя.")
    return profile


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
    return "/teacher/builder/?" + urlencode({"draft": result["id"]})


@require_http_methods(["GET", "POST"])
def teacher_bank(request):
    token = request.COOKIES.get("go_session", "")
    if request.method == "POST":
        wants_json = request.headers.get("Accept") == "application/json"
        try:
            draft_url = draft_from_bank(request, token)
        except backend.BackendError as error:
            if wants_json:
                return JsonResponse({"error": error.message}, status=error.status)
            return request_error(error)
        if wants_json:
            return JsonResponse({"draft_url": draft_url}, status=201)
        return redirect(draft_url)

    filters = {name: request.GET.get(name, "").strip() for name in FILTERS}
    filters["limit"] = filters["limit"] or "20"
    active_filters = {name: value for name, value in filters.items() if value}
    before_id = request.GET.get("before_id", "").strip()
    query = {"view": "catalog", **active_filters}
    if before_id:
        query["before_id"] = before_id
    try:
        profile = teacher_profile(token)
        page = backend.get_json("/api/v1/teacher/tasks?" + urlencode(query), token)
    except backend.BackendError as error:
        if request.headers.get("Accept") == "application/json":
            return JsonResponse({"error": error.message}, status=error.status)
        return request_error(error)
    label_tasks(page["tasks"])
    if request.headers.get("Accept") == "application/json":
        response = JsonResponse(page)
        response["Cache-Control"] = "no-store"
        return response
    response = render(request, "teacher_bank.html", {
        "profile": profile, "page_title": "Банк заданий", "active_page": "bank",
        "tasks": page["tasks"], "filters": filters, "subjects": SUBJECTS, "task_types": TASK_TYPES,
        "exams": EXAMS, "difficulties": DIFFICULTIES,
        "first_url": "?" + urlencode(active_filters) if before_id else "",
        "next_url": "?" + urlencode({**active_filters, "before_id": page["next_before_id"]})
        if page["next_before_id"] else "",
    })
    response["Cache-Control"] = "no-store"
    return response


@require_POST
def pick_bank_tasks(request):
    try:
        payload = json.loads(request.body)
        if not isinstance(payload, dict):
            raise ValueError
    except (ValueError, UnicodeError):
        return JsonResponse({"error": "Некорректные условия подбора."}, status=400)
    try:
        result = backend.get_json(
            "/api/v1/teacher/tasks/pick", request.COOKIES.get("go_session", ""), "POST", payload,
        )
    except backend.BackendError as error:
        return JsonResponse({"error": error.message}, status=error.status)
    response = JsonResponse(result)
    response["Cache-Control"] = "no-store"
    return response


@require_http_methods(["GET", "POST"])
def teacher_generate(request):
    token = request.COOKIES.get("go_session", "")
    try:
        profile = teacher_profile(token)
    except backend.BackendError as error:
        return request_error(error)
    subject = request.POST.get("subject", "informatics")
    exam = request.POST.get("exam_type", "ege")
    common = request.POST.get("difficulty", "")
    columns = tuple(request.POST.getlist(field) for field in ("number", "count", "level"))
    rows = list(zip(*columns)) or [("", "1", "")]
    groups, error, status = [], "", 200
    if request.method == "POST":
        try:
            if len({len(column) for column in columns}) != 1:
                raise ValueError
            requirements = [
                {"task_number": int(number), "count": int(count),
                 "difficulty": "" if level == "any" else level or common}
                for number, count, level in rows
            ]
            result = backend.get_json("/api/v1/teacher/tasks/pick", token, "POST", {
                "subject": subject, "exam_type": exam, "requirements": requirements,
            })
            groups = result["groups"]
            for group in groups:
                group["level_label"] = DIFFICULTIES.get(group["difficulty"], "Любая сложность")
                label_tasks(group["tasks"])
        except ValueError:
            error, status = "Укажите номер и количество в каждой строке.", 400
        except backend.BackendError as failure:
            error, status = failure.message, failure.status
    response = render(request, "teacher_generate.html", {
        "profile": profile, "page_title": "Автоподбор варианта", "active_page": "bank",
        "subjects": SUBJECTS, "exams": EXAMS, "difficulties": DIFFICULTIES,
        "subject": subject, "exam": exam, "common": common, "rows": rows,
        "groups": groups, "error": error,
        "found": sum(len(group["tasks"]) for group in groups),
        "missing": sum(group["missing"] for group in groups),
    }, status=status)
    response["Cache-Control"] = "no-store"
    return response


def valid_worksheet_cursor(value):
    return len(value) <= 19 and value.isascii() and value.isdecimal() and int(value) < 2**63


@require_GET
def teacher_worksheets(request):
    before = request.GET.get("before_id", "0")
    if not valid_worksheet_cursor(before):
        return request_error(backend.BackendError(400, "Некорректная страница вариантов."))
    token = request.COOKIES.get("go_session", "")
    try:
        profile = teacher_profile(token)
        result = backend.get_json("/api/v1/teacher/worksheets?" + urlencode({"limit": 21, "before_id": before}), token)
    except backend.BackendError as error:
        return request_error(error)
    worksheets = result["worksheets"]
    for worksheet in worksheets:
        worksheet["subject_label"] = SUBJECTS.get(worksheet["subject"], worksheet["subject"])
        worksheet["clone_title"] = f"Копия · {worksheet['title']}"[:WORKSHEET_TITLE_LIMIT]
    response = render(request, "teacher_worksheets.html", {
        "profile": profile, "page_title": "Варианты", "active_page": "worksheets",
        "worksheets": worksheets[:20], "total": result.get("total"),
        "before": before != "0", "next_before": worksheets[19]["id"] if len(worksheets) > 20 else None,
        "before_id": before, "title_limit": WORKSHEET_TITLE_LIMIT,
    })
    response["Cache-Control"] = "no-store"
    return response


@require_POST
def teacher_worksheet_action(request, worksheet_id, action):
    if action not in {"clone", "archive"} or not 0 < worksheet_id < 2**63:
        raise Http404("Действие с вариантом не найдено.")
    token = request.COOKIES.get("go_session", "")
    before = request.POST.get("before_id", "0")
    payload = None
    if action == "clone":
        title = request.POST.get("title", "").strip()
        if not 1 <= len(title) <= WORKSHEET_TITLE_LIMIT:
            return request_error(backend.BackendError(400, "Введите название копии длиной до 200 символов."))
        payload = {"title": title}
    elif not valid_worksheet_cursor(before):
        return request_error(backend.BackendError(400, "Некорректная страница вариантов."))
    try:
        result = backend.get_json(f"/api/v1/teacher/worksheets/{worksheet_id}/{action}", token, "POST", payload)
    except backend.BackendError as error:
        return request_error(error)
    if action == "clone":
        return redirect("/teacher/builder/?" + urlencode({"draft": result["id"]}))
    if before != "0":
        return redirect("/teacher/worksheets/?" + urlencode({"before_id": before}))
    return redirect("teacher-worksheets")
