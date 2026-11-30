"""Forms and pages for the private teacher workspace."""

from io import BytesIO
from urllib.parse import urlencode

from django.http import FileResponse
from django.shortcuts import redirect
from django.utils.dateparse import parse_datetime
from django.views.decorators.http import require_GET, require_http_methods

import backend_client as backend
from learning_ui import request_error
from reviews_ui import render_private


KINDS = {
    "note": {"label": "Заметка", "create": "Новая заметка"},
    "document": {"label": "Документ", "create": "Новый документ"},
    "table": {"label": "Таблица", "create": "Новая таблица"},
    "file": {"label": "Учебный файл", "create": "Загрузить файл"},
}
PAGE_SIZE = 20
MAX_ID_LENGTH = 19
FORM_LIMITS = {"title": 150, "text": 30000, "rows": 40, "columns": 10, "cell": 250}


def private(response):
    response["Cache-Control"] = "no-store"
    return response


def teacher_profile(token):
    profile = backend.get_json("/api/v1/me", token)
    if profile["role"] != "teacher":
        raise backend.BackendError(403, "Этот раздел доступен преподавателям.")
    return profile


def workspace_listing(request, token):
    before = request.GET.get("before_id", "")
    query = {"limit": PAGE_SIZE + 1}
    if before:
        query["before_id"] = before
    items = backend.get_json(backend.WORKSPACE_ITEMS_PATH + "?" + urlencode(query), token)
    visible = items[:PAGE_SIZE]
    for item in visible:
        item["kind_label"] = KINDS[item["kind"]]["label"]
        item["updated_date"] = parse_datetime(item["updated_at"])
    return {
        "items": visible, "before": before,
        "next_before": visible[-1]["id"] if len(items) > PAGE_SIZE else None,
    }


def initial_form(kind, item):
    content = (item or {}).get("content") or {}
    rows = []
    if kind == "table":
        rows = content.get("rows") or [["", ""], ["", ""]]
    return {
        "title": (item or {}).get("title", ""),
        "text": content.get("text", ""),
        "rows": rows,
        "columns": len(rows[0]) if rows else 0,
        "revision": (item or {}).get("revision"),
    }


def parse_form(request, form, kind, editing):
    form["title"] = request.POST.get("title", "")
    content = {}
    if kind in ("note", "document"):
        form["text"] = content["text"] = request.POST.get("text", "")
    if kind == "table":
        columns = request.POST.get("columns", "")
        cells = request.POST.getlist("cell")
        if not columns.isascii() or not columns.isdecimal() or len(columns) > 2:
            raise backend.BackendError(400, "Не удалось прочитать ячейки таблицы.")
        width = int(columns)
        if width < 1 or not cells or len(cells) % width:
            raise backend.BackendError(400, "В строках должно быть одинаковое число ячеек.")
        form["columns"] = width
        form["rows"] = content["rows"] = [cells[i:i + width] for i in range(0, len(cells), width)]
    payload = {"kind": kind, "title": form["title"], "content": content}
    if editing:
        form["revision"] = request.POST.get("expected_revision", "")
        rev = form["revision"]
        if not rev.isascii() or not rev.isdecimal() or len(rev) > MAX_ID_LENGTH:
            raise backend.BackendError(400, "Не удалось прочитать версию материала.")
        payload["expected_revision"] = int(rev)
    return payload


def save_workspace_form(request, token, form, kind, item):
    payload = parse_form(request, form, kind, editing=bool(item))
    if kind == "file" and not item:
        file = request.FILES.get("file")
        if file is None:
            raise backend.BackendError(400, "Выберите учебный файл.")
        if file.size > backend.WORKSPACE_FILE_LIMIT:
            raise backend.BackendError(413, "Выберите файл размером до 5 МБ.")
        return backend.post_workspace_file(token, payload["title"], file.name, file.read())
    path = backend.WORKSPACE_ITEMS_PATH
    if item:
        return backend.get_json(f"{path}/{item['id']}", token, "PUT", payload)
    return backend.get_json(path, token, "POST", payload)


@require_http_methods(["GET", "POST"])
def teacher_workspace(request, item_id=None):
    token = request.COOKIES.get("go_session", "")
    context = {"active_page": "workspace", "page_title": "Рабочая область", "kinds": KINDS}
    try:
        context["profile"] = teacher_profile(token)
        if item_id is None and request.method == "GET" and not request.GET.get("new"):
            context.update(workspace_listing(request, token))
            if not request.GET.get("before_id") and request.GET.get("view") != "list":
                first_note = next((item for item in context["items"] if item["kind"] == "note"), None)
                if first_note:
                    item_id = first_note["id"]
            if not item_id:
                return render_private(request, "teacher_workspace.html", context)
        item = backend.get_json(f"{backend.WORKSPACE_ITEMS_PATH}/{item_id}", token) if item_id is not None else None
        kind = item["kind"] if item else request.GET.get("new", "")
        if kind not in KINDS:
            raise backend.BackendError(404, "Такого типа материала нет.")
    except backend.BackendError as error:
        return private(request_error(error))

    editing = item is None or request.method == "POST" or request.GET.get("edit") == "1"
    error = None
    form = initial_form(kind, item)
    if request.method == "POST":
        try:
            saved = save_workspace_form(request, token, form, kind, item)
            return private(redirect("teacher-workspace-item", item_id=saved["id"]))
        except backend.BackendError as failure:
            if failure.status not in (400, 409, 413, 415):
                return private(request_error(failure))
            error = failure
    if "items" not in context:
        try:
            context.update(workspace_listing(request, token))
        except backend.BackendError:
            context["items"] = []
    return render_private(request, "teacher_workspace.html", {
        **context, "item": item, "kind": kind, "type": KINDS[kind], "editing": editing,
        "form": form, "limits": FORM_LIMITS, "error": error,
    }, status=error.status if error else 200)


@require_GET
def teacher_workspace_download(request, item_id):
    try:
        content, mime, filename = backend.get_workspace_file(item_id, request.COOKIES.get("go_session", ""))
    except backend.BackendError as error:
        return private(request_error(error))
    response = FileResponse(BytesIO(content), as_attachment=True, filename=filename, content_type=mime)
    response["X-Content-Type-Options"] = "nosniff"
    return private(response)
