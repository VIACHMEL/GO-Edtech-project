"""Task bank and preview backed by the Go catalog and worksheet API."""

import json
from django.utils.html import strip_tags
from html import unescape
from urllib.parse import urlencode

from django.http import Http404, JsonResponse
from django.shortcuts import redirect, render
from django.template.loader import render_to_string
from django.utils.dateparse import parse_datetime
from django.views.decorators.http import require_GET, require_POST, require_http_methods

from django.utils.timezone import get_current_timezone
import backend_client as backend
from learning_ui import request_error


FILTERS = ("subject", "year", "task_number", "task_type", "limit", "id", "exam_type", "difficulty", "sort", "subtype", "q")
SUBJECTS = {"math": "Математика", "informatics": "Информатика"}
TASK_TYPES = {"short_answer": "Краткий ответ", "extended_answer": "Развёрнутый ответ"}
EXAMS = {"ege": "ЕГЭ", "oge": "ОГЭ"}
DIFFICULTIES = {"base": "Базовый", "advanced": "Средний", "high": "Сложный", "unknown": "Сложность не указана"}
WORKSHEET_DIFFICULTIES = {"base": "Базовая", "advanced": "Средняя", "high": "Высокая", "unknown": "Не определена"}
WORKSHEET_TITLE_LIMIT = 200
CATALOG_SORTS = {
    "number": "Номер задания",
    "difficulty_asc": "Сложность по возрастанию",
    "difficulty_desc": "Сложность по убыванию",
    "added": "Дата добавления",
    "id": "ID задания",
    "subtype": "Подтип задания",
}
EXAM_TOPICS = {
    ("informatics", "ege"): (
        "Информационные модели", "Таблицы истинности", "Поиск в базах данных",
        "Кодирование информации", "Анализ алгоритма", "Исполнитель Черепаха",
        "Объём графической и звуковой информации", "Комбинаторика", "Электронные таблицы",
        "Поиск в текстовом документе", "Объём символьной информации", "Исполнитель Редактор",
        "IP-адреса и маски", "Системы счисления", "Логические выражения", "Рекурсия",
        "Обработка числовой последовательности", "Траектории в таблице", "Теория игр",
        "Теория игр", "Теория игр", "Параллельные процессы", "Программы для исполнителя",
        "Обработка строк", "Обработка целых чисел", "Сортировка данных", "Анализ данных",
    ),
    ("informatics", "oge"): (
        "Объём информации", "Декодирование", "Логические выражения", "Кратчайший путь",
        "Формальный исполнитель", "Анализ программы", "Адреса в Интернете", "Поисковые запросы",
        "Пути в графе", "Системы счисления", "Поиск файлов по содержимому", "Поиск файлов по маске",
        "Презентация или документ", "Электронные таблицы", "Исполнитель Робот", "Программирование",
    ),
    ("math", "ege"): (
        "Планиметрия", "Векторы", "Стереометрия", "Вероятность", "Сложная вероятность",
        "Уравнения", "Преобразование выражений", "Производная", "Прикладные задачи",
        "Текстовые задачи", "Графики функций", "Наибольшее и наименьшее значения",
        "Уравнения", "Стереометрия", "Неравенства", "Финансовая математика",
        "Планиметрия", "Задачи с параметром", "Числа и их свойства",
    ),
    ("math", "oge"): (
        "Практическая задача", "Практическая задача", "Практическая задача", "Практическая задача",
        "Практическая задача", "Вычисления", "Числовая прямая", "Числа и выражения", "Уравнения",
        "Вероятность", "Графики функций", "Формулы", "Неравенства", "Прогрессии",
        "Треугольники", "Окружности", "Четырёхугольники", "Геометрия на клетчатой бумаге",
        "Геометрические утверждения", "Уравнения и неравенства", "Текстовые задачи",
        "Графики функций", "Геометрическая задача", "Доказательство", "Геометрическая задача",
    ),
}


def task_topic(subject, exam, number):
    topics = EXAM_TOPICS.get((subject, exam), ())
    return topics[number - 1] if isinstance(number, int) and 1 <= number <= len(topics) else ""


def label_tasks(tasks):
    for task in tasks:
        subject = task.get("subject", "")
        task_type = task.get("task_type", "")
        task["subject_label"] = SUBJECTS.get(subject, subject)
        task["catalog_excerpt"] = " ".join(unescape(strip_tags(task.get("content_text") or task.get("condition_html") or "")).split())[:220]
        task["type_label"] = TASK_TYPES.get(task_type, task_type)
        task["difficulty_label"] = DIFFICULTIES.get(task.get("difficulty"), DIFFICULTIES["unknown"])
        task["exam_label"] = EXAMS.get(task.get("exam_type"), "")
        task["topic_label"] = task_topic(subject, task.get("exam_type"), task.get("task_number"))
        block = task.get("related_block") or {}
        numbers = sorted({item["task_number"] for item in block.get("tasks", [])})
        if len(numbers) > 1 and task.get("task_number") in numbers:
            task["linked_numbers"] = (f"{numbers[0]}–{numbers[-1]}" if numbers[-1] - numbers[0] + 1 == len(numbers)
                                      else ", ".join(map(str, numbers)))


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
    filters["sort"] = filters["sort"] if filters["sort"] in CATALOG_SORTS else "number"
    subject_selected = filters["subject"] in SUBJECTS
    exam_selected = filters["exam_type"] in EXAMS
    show_difficulty = subject_selected and exam_selected and (filters["subject"], filters["exam_type"]) != ("math", "oge")
    oge_math = (filters["subject"], filters["exam_type"]) == ("math", "oge")
    if oge_math:
        filters["difficulty"] = ""
        if filters["sort"] in {"difficulty_asc", "difficulty_desc"}:
            filters["sort"] = "number"
    else:
        filters["subtype"] = ""
        if filters["sort"] == "subtype":
            filters["sort"] = "number"
    # Exact-ID lookups are also used by the manual replacement editor. Keep old
    # number-filtered bookmarks usable while gating the unfiltered catalog.
    searched = bool(filters["id"] or filters["q"] or (subject_selected and (exam_selected or filters["task_number"])))
    active_filters = {name: value for name, value in filters.items() if value}
    before_id = request.GET.get("before_id", "").strip()
    query = {"view": "catalog", **active_filters}
    if filters["q"]:
        text = filters["q"].casefold()
        matches = [f"{subject}:{exam}:{n}" for (subject, exam), topics in EXAM_TOPICS.items()
                   for n, label in enumerate(topics, 1) if text in label.casefold()]
        if matches:
            query["topic_keys"] = ",".join(matches)
    if before_id:
        query["before_id"] = before_id
    try:
        profile = teacher_profile(token)
        if request.GET.get("facets") in {"oge-subtypes", "availability"}:
            response = JsonResponse(backend.get_json("/api/v1/teacher/tasks?view=" + request.GET["facets"], token))
            response["Cache-Control"] = "no-store"
            return response
        page = {"tasks": [], "next_before_id": None}
        if searched:
            page = backend.get_json("/api/v1/teacher/tasks?" + urlencode(query), token)
    except backend.BackendError as error:
        if request.headers.get("Accept") == "application/json":
            return JsonResponse({"error": error.message}, status=error.status)
        return request_error(error)
    label_tasks(page["tasks"])
    if oge_math and not filters["task_number"] and page.get("task_number"):
        filters["task_number"] = str(page["task_number"])
    if request.headers.get("Accept") == "application/json":
        response = JsonResponse(page)
        response["Cache-Control"] = "no-store"
        return response
    topic_options = EXAM_TOPICS.get((filters["subject"], filters["exam_type"]), ())
    response = render(request, "teacher_bank.html", {
        "profile": profile, "page_title": "Банк заданий", "active_page": "bank",
        "tasks": page["tasks"], "filters": filters, "subjects": SUBJECTS, "task_types": TASK_TYPES,
        "total": page.get("total"), "searched": searched, "show_difficulty": show_difficulty,
        "subtypes": page.get("subtypes", []) if oge_math else [],
        "subtype_options": page.get("subtype_options", []) if oge_math else [],
        "oge_math": oge_math,
        "exams": EXAMS, "difficulties": DIFFICULTIES,
        "sorts": CATALOG_SORTS, "topic_options": dict(enumerate(topic_options, 1)),
        "exam_topics": {f"{s}:{e}": topics for (s, e), topics in EXAM_TOPICS.items()},
        "first_url": "?" + urlencode(active_filters) if searched and before_id else "",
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
    if request.GET.get("preview") == "1":
        for group in result["groups"]:
            label_tasks(group["tasks"])
            for task in group["tasks"]:
                task["preview"] = render_to_string("task_condition.html", {"task": task})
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
    mode = request.POST.get("mode", "common")
    columns = tuple(request.POST.getlist(field) for field in ("number", "count", "level"))
    rows = list(zip(*columns)) or [("", "1", "")]
    level_columns = tuple(request.POST.getlist(field) for field in ("level_number", "base", "advanced", "high"))
    any_counts = request.POST.getlist("any_count") or ["0"] * len(level_columns[0])
    level_columns += (any_counts,)
    level_rows = list(zip(*level_columns)) or [("", "0", "0", "0", "0")]
    requirements = []
    groups, error, status = [], "", 200
    if request.method == "POST":
        try:
            if mode == "levels":
                if len({len(column) for column in level_columns}) != 1:
                    raise ValueError
                for number, *counts in level_rows:
                    for level, count in zip(("base", "advanced", "high", ""), counts):
                        if int(count) < 0:
                            raise ValueError
                        if int(count):
                            requirements.append({"task_number": int(number), "count": int(count), "difficulty": level})
            else:
                if len({len(column) for column in columns}) != 1:
                    raise ValueError
                requirements = [
                    {"task_number": int(number), "count": int(count),
                     "difficulty": "" if level == "any" else level or common}
                    for number, count, level in rows
                ]
            if not requirements:
                raise ValueError
            result = backend.get_json("/api/v1/teacher/tasks/pick", token, "POST", {
                "subject": subject, "exam_type": exam, "requirements": requirements,
            })
            groups = result["groups"]
            for group in groups:
                group["level_label"] = DIFFICULTIES.get(group["difficulty"], "Любая сложность")
                group["topic_label"] = task_topic(subject, exam, group["task_number"])
                label_tasks(group["tasks"])
        except ValueError:
            error, status = "Укажите номер и количество в каждой строке.", 400
        except backend.BackendError as failure:
            error, status = failure.message, failure.status
    response = render(request, "teacher_generate.html", {
        "profile": profile, "page_title": "Автоподбор варианта", "active_page": "bank",
        "subjects": SUBJECTS, "exams": EXAMS, "difficulties": DIFFICULTIES,
        "subject": subject, "exam": exam, "common": common, "rows": rows,
        "mode": mode, "level_rows": level_rows,
        "exam_topics": {f"{s}:{e}": topics for (s, e), topics in EXAM_TOPICS.items()},
        "groups": groups, "error": error,
        "found": sum(len(group["tasks"]) for group in groups),
        "missing": sum(group["missing"] for group in groups),
    }, status=status)
    response["Cache-Control"] = "no-store"
    return response


def valid_worksheet_cursor(value):
    return len(value) <= 19 and value.isascii() and value.isdecimal() and int(value) < 2**63


@require_http_methods(["GET", "POST"])
def teacher_worksheets(request):
    before = request.GET.get("before_id", "0")
    if not valid_worksheet_cursor(before):
        return request_error(backend.BackendError(400, "Некорректная страница вариантов."))
    token = request.COOKIES.get("go_session", "")
    status = request.GET.get("status", "")
    subject = request.GET.get("subject", "")
    search = request.GET.get("q", "").strip()
    difficulty = request.GET.get("difficulty", "")
    options = {key: value for key, value in {"status": status, "subject": subject, "q": search, "difficulty": difficulty}.items() if value}
    archive_error = ""
    response_status = 200
    try:
        profile = teacher_profile(token)
        if request.method == "POST":
            requested_ids = request.POST.getlist("worksheet")
            if not requested_ids or len(requested_ids) > 20 or any(not valid_worksheet_cursor(value) or int(value) == 0 for value in requested_ids):
                raise backend.BackendError(400, "Выберите до 20 вариантов для переноса в архив.")
            selected = list(dict.fromkeys(map(int, requested_ids)))
            for completed, worksheet_id in enumerate(selected):
                try:
                    backend.get_json(f"/api/v1/teacher/worksheets/{worksheet_id}/archive", token, "POST", None)
                except backend.BackendError as error:
                    archive_error = f"Перенесено в архив {completed} из {len(selected)} вариантов. {error.message}"
                    response_status = error.status
                    break
            if not archive_error:
                page_query = urlencode({**options, **({"before_id": before} if before != "0" else {})})
                return redirect("/teacher/worksheets/" + ("?" + page_query if page_query else ""))
        result = backend.get_json("/api/v1/teacher/worksheets?" + urlencode({"limit": 21, "before_id": before, **options}), token)
    except backend.BackendError as error:
        if archive_error:
            return request_error(backend.BackendError(response_status, archive_error))
        return request_error(error)
    worksheets = result["worksheets"]
    for worksheet in worksheets:
        worksheet["subject_label"] = SUBJECTS.get(worksheet["subject"], worksheet["subject"])
        worksheet["difficulty_label"] = WORKSHEET_DIFFICULTIES.get(worksheet.get("difficulty"), WORKSHEET_DIFFICULTIES["unknown"])
        worksheet["clone_title"] = f"Копия · {worksheet['title']}"[:WORKSHEET_TITLE_LIMIT]
        if worksheet.get("updated_at"):
            worksheet["updated_label"] = parse_datetime(worksheet["updated_at"]).astimezone(get_current_timezone()).strftime("%d.%m.%Y, %H:%M")
    response = render(request, "teacher_worksheets.html", {
        "profile": profile, "page_title": "Варианты", "active_page": "worksheets",
        "worksheets": worksheets[:20], "total": result.get("total"),
        "difficulty": difficulty, "difficulties": WORKSHEET_DIFFICULTIES,
        "first_url": "?" + urlencode(options) if before != "0" else "",
        "next_url": "?" + urlencode({**options, "before_id": worksheets[19]["id"]}) if len(worksheets) > 20 else "",
        "subject": subject, "status": status, "search": search, "subjects": SUBJECTS,
        "before_id": before, "title_limit": WORKSHEET_TITLE_LIMIT, "archive_error": archive_error,
    }, status=response_status)
    response["Cache-Control"] = "no-store"
    return response


@require_POST
def teacher_worksheet_action(request, worksheet_id, action):
    if action not in {"clone", "archive", "delete"} or not 0 < worksheet_id < 2**63:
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
