"""Запросы Django к Go API. Доступа к БД здесь нет."""

import json
from urllib.error import HTTPError, URLError
from urllib.request import Request, build_opener, ProxyHandler, HTTPRedirectHandler

from django.conf import settings


class BackendError(Exception):
    def __init__(self, status, message):
        self.status = status
        self.message = message
        super().__init__(message)


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def get_json(path, token="", method="GET", data=None):
    body = json.dumps(data).encode("utf-8") if data is not None else None
    return request_json(path, token, method, body, "application/json")


def post_private_photo(path, token, content):
    return request_json(path, token, "POST", content, "application/octet-stream")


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
        with opener.open(request, timeout=settings.BACKEND_TIMEOUT) as response:
            return json.load(response)
    except HTTPError as error:
        status = error.code if error.code in (400, 401, 403, 404, 409, 413, 415, 429) else 503
        message = "Go backend недоступен"
        if status != 503 or error.code == 503 and error.headers.get_content_type() == "application/json":
            try:
                message = json.load(error)["error"]
            except (ValueError, UnicodeError, KeyError, TypeError):
                if status != 503:
                    message = "Ошибка запроса"
        raise BackendError(status, message) from error
    except (URLError, OSError, ValueError, UnicodeError) as error:
        raise BackendError(503, "Go backend недоступен") from error


def get_private_photo(path, token):
    if not path.startswith("/api/v1/attempts/"):
        raise ValueError("Ожидается путь к фотографии попытки")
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
