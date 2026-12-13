"""Запросы Django к Go API. Доступа к БД здесь нет."""

import json
from urllib.error import HTTPError, URLError
from urllib.parse import quote
from urllib.request import Request, build_opener, ProxyHandler, HTTPRedirectHandler

from uuid import uuid4

from django.conf import settings


WORKSPACE_ITEMS_PATH = "/api/v1/teacher/workspace/items"
WORKSPACE_FILE_LIMIT = 5 * 1024 * 1024
WORKSPACE_FILE_TYPES = ("application/pdf", "image/png", "image/jpeg")


class BackendError(Exception):
    def __init__(self, status, message, *, code=""):
        self.status = status
        self.message = message
        self.code = code
        super().__init__(message)


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def get_json(path, token="", method="GET", data=None):
    body = json.dumps(data).encode("utf-8") if data is not None else None
    return request_json(path, token, method, body, "application/json")


def post_private_photo(path, token, content):
    return request_json(path, token, "POST", content, "application/octet-stream")


def _json_timeout(path, method):
    # Browser -> Django -> Go -> Google may include refresh, lookup and insertion.
    # Go caps the whole flow at 12 s. Keep ordinary Go requests on the short deadline.
    resource = path.partition("?")[0]
    calendar = "/api/v1/teacher/google-calendar"
    lessons = "/api/v1/teacher/lessons"
    if method == "POST" and resource == "/api/v1/teacher/knowledge/materials/upload":
        return max(settings.BACKEND_TIMEOUT, 55)
    if (resource == calendar or resource.startswith(calendar + "/")
            or method == "POST" and resource == lessons
            or method == "PUT" and resource.startswith(lessons + "/")
                and resource[len(lessons) + 1:].isdecimal()):
        return max(settings.BACKEND_TIMEOUT, 15)
    return settings.BACKEND_TIMEOUT


def request_json(path, token, method, body, content_type, *, extra_headers=None):
    if not path.startswith("/") or path.startswith("//"):
        raise ValueError("Ожидается путь с одним начальным /")
    headers = {"Accept": "application/json", **(extra_headers or {})}
    if token:
        headers["Authorization"] = "Bearer " + token
    if body is not None:
        headers["Content-Type"] = content_type
    request = Request(settings.BACKEND_BASE_URL.rstrip("/") + path,
                      data=body, headers=headers, method=method)
    try:
        opener = build_opener(ProxyHandler({}), NoRedirect())
        with opener.open(request, timeout=_json_timeout(path, method)) as response:
            return json.load(response)
    except HTTPError as error:
        status = error.code if error.code in (400, 401, 403, 404, 409, 413, 415, 422, 429) else 503
        message = "Go backend недоступен"
        code = ""
        if status != 503 or error.code == 503 and error.headers.get_content_type() == "application/json":
            try:
                payload = json.load(error)
                message = payload["error"]
                if payload.get("code") in ("google_setup", "google_reconnect"):
                    code = payload["code"]
            except (ValueError, UnicodeError, KeyError, TypeError):
                if status != 503:
                    message = "Ошибка запроса"
        raise BackendError(status, message, code=code) from error
    except (URLError, OSError, ValueError, UnicodeError) as error:
        raise BackendError(503, "Go backend недоступен") from error


def get_private_photo(path, token):
    if not path.startswith(("/api/v1/attempts/", "/api/v1/avatars/")):
        raise ValueError("Ожидается путь к фотографии")
    request = Request(settings.BACKEND_BASE_URL.rstrip("/") + path,
                      headers={"Authorization": "Bearer " + token, "Accept": "image/jpeg, image/png"})
    try:
        opener = build_opener(ProxyHandler({}), NoRedirect())
        with opener.open(request, timeout=settings.BACKEND_TIMEOUT) as response:
            mime = response.headers.get_content_type()
            limit = 8 * 1024 * 1024  # Same size limit as the Go photo endpoint.
            content = response.read(limit + 1)
            if mime not in {"image/jpeg", "image/png"} or len(content) > limit:
                raise BackendError(503, "Сервер вернул некорректную фотографию.")
            return content, mime
    except HTTPError as error:
        status = error.code if error.code in (401, 403, 404) else 503
        raise BackendError(status, "Фотография недоступна.") from error
    except (URLError, OSError) as error:
        raise BackendError(503, "Фото не удалось загрузить.") from error


def post_workspace_file(token, title, filename, content):
    return post_private_file(WORKSPACE_ITEMS_PATH + "/upload", token, "title", title, filename, content)


def post_private_file(path, token, field, value, filename, content):
    boundary = uuid4().hex
    encoded_name = quote(filename, safe="")
    header = (
        f"--{boundary}\r\n"
        f'Content-Disposition: form-data; name="{field}"\r\n\r\n'
        f"{value}\r\n--{boundary}\r\n"
        'Content-Disposition: form-data; name="file"; filename="upload"; '
        f"filename*=utf-8''{encoded_name}\r\n"
        "Content-Type: application/octet-stream\r\n\r\n"
    ).encode("utf-8")
    body = header + content + f"\r\n--{boundary}--\r\n".encode("ascii")
    return request_json(
        path, token, "POST", body,
        f"multipart/form-data; boundary={boundary}",
    )


def get_workspace_file(item_id, token):
    path = f"{WORKSPACE_ITEMS_PATH}/{item_id}/download"
    request = Request(settings.BACKEND_BASE_URL.rstrip("/") + path, headers={
        "Authorization": "Bearer " + token,
        "Accept": ", ".join(WORKSPACE_FILE_TYPES),
    })
    try:
        opener = build_opener(ProxyHandler({}), NoRedirect())
        with opener.open(request, timeout=settings.BACKEND_TIMEOUT) as response:
            content = response.read(WORKSPACE_FILE_LIMIT + 1)
            mime = response.headers.get_content_type()
            filename = response.headers.get_filename()
            if not filename or mime not in WORKSPACE_FILE_TYPES or not content or len(content) > WORKSPACE_FILE_LIMIT:
                raise BackendError(503, "Сервер вернул некорректный файл.")
            return content, mime, filename
    except HTTPError as error:
        status = error.code if error.code in (401, 403, 404) else 503
        raise BackendError(status, "Файл недоступен.") from error
    except (URLError, OSError, ValueError, UnicodeError) as error:
        raise BackendError(503, "Не удалось скачать файл.") from error


def get_teacher_students(query="", status="all", token=""):
    from urllib.parse import urlencode
    return get_json("/api/v1/teacher/students?" + urlencode({"q": query, "status": status}), token)


def get_teacher_groups(query="", status="all", token=""):
    from urllib.parse import urlencode
    return get_json("/api/v1/teacher/groups?" + urlencode({"q": query, "status": status}), token)


def get_teacher_builder(filters, token):
    from urllib.parse import urlencode
    active = {key: value for key, value in filters.items() if value}
    if active.get("exam_type"):
        page = get_json("/api/v1/teacher/tasks?" + urlencode({"view": "catalog", **active}), token)
        tasks = page["tasks"]
    else:
        tasks = get_json("/api/v1/teacher/tasks?" + urlencode(active), token)
    return {
        "tasks": tasks,
        "draft_title": "", "selected_ids": [],
    }
