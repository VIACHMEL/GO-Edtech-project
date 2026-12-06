"""Административные страницы получают данные только из Go API."""

from urllib.parse import urlencode

from django.conf import settings
from django.middleware.csrf import rotate_token
from django.shortcuts import redirect, render
from django.views.decorators.cache import never_cache
from django.views.decorators.http import require_GET, require_POST, require_http_methods
from django.views.csrf import csrf_failure as django_csrf_failure

import backend_client as backend


API = "/api/v1/admin/"
COOKIE = "go_admin_session"
COOKIE_PATH = "/admin/"
PAGES = {"overview": "Обзор", "users": "Пользователи", "imports": "Импорт"}
ROLES = {"admin": "Администратор", "teacher": "Преподаватель", "student": "Ученик"}
STATUSES = {"active": "Активен", "disabled": "Отключён"}
SOURCES = {"kompege.ru": "КЕГЭ", "3.shkolkovo.online": "Школково"}
RUN_STATES = {
    "running": "В работе", "completed": "Завершён",
    "completed_with_errors": "Завершён с ошибками", "failed": "Остановлен",
}


@never_cache
def csrf_failure(request, reason=""):
    if request.path != "/admin/login/":
        return django_csrf_failure(request, reason=reason)
    return render(request, "admin_login.html", {
        "login": request.POST.get("login", ""),
        "error": "Форма входа обновилась. Введите пароль ещё раз.",
    }, status=403)


@never_cache
@require_http_methods(["GET", "POST"])
def admin_login(request):
    login = request.POST.get("login", "")
    error, status = "", 200
    if request.method == "POST":
        try:
            data = backend.get_json(API + "login", method="POST", data={
                "login": login, "password": request.POST.get("password", ""),
            })
        except backend.BackendError as exc:
            error, status = exc.message, exc.status
        else:
            rotate_token(request)
            response = redirect("admin-overview")
            response.set_cookie(COOKIE, data["token"], path=COOKIE_PATH, httponly=True,
                                secure=settings.SESSION_COOKIE_SECURE, samesite="Strict")
            return response
    return render(request, "admin_login.html", {"login": login, "error": error}, status=status)


@never_cache
@require_POST
def admin_logout(request):
    try:
        backend.get_json(API + "logout", request.COOKIES.get(COOKIE, ""), method="POST")
    except backend.BackendError as error:
        if error.status != 401:
            return render(request, "admin_cabinet.html", {"error": error.message}, status=error.status)
    response = redirect("admin-login")
    response.delete_cookie(COOKIE, path=COOKIE_PATH, samesite="Strict")
    return response


def user_labels(user):
    return {**user, "role_label": ROLES.get(user["role"], user["role"]),
            "status_label": STATUSES.get(user["status"], user["status"])}


@never_cache
@require_GET
def admin_cabinet(request, section="overview", user_id=None):
    token = request.COOKIES.get(COOKIE, "")
    if not token:
        return redirect("admin-login")
    context = {"title": PAGES[section], "section": section, "roles": ROLES,
               "statuses": STATUSES, "sources": SOURCES}
    path = API + section
    filters = {}
    if user_id is not None:
        path += f"/{user_id}"
    elif section == "users":
        filters = {name: request.GET.get(name, "") for name in ("q", "role", "status", "before_id")}
    elif section == "imports":
        filters = {name: request.GET.get(name, "") for name in ("source", "errors")}
    if filters:
        path += "?" + urlencode({key: value for key, value in filters.items() if value})
    try:
        data = backend.get_json(path, token)
    except backend.BackendError as error:
        if error.status == 401:
            response = redirect("admin-login")
            response.delete_cookie(COOKIE, path=COOKIE_PATH, samesite="Strict")
            return response
        return render(request, "admin_cabinet.html", {**context, "error": error.message}, status=error.status)
    context["filters"] = filters
    if user_id is not None:
        context["selected"] = user_labels(data)
    elif section == "users":
        context["accounts"] = [user_labels(user) for user in data["users"]]
        if data.get("next"):
            context["next_url"] = "?" + urlencode({**filters, "before_id": data["next"]})
    else:
        context["runs"] = [
            {**run, "source_label": SOURCES.get(run["source"], run["source"]),
             "status_label": RUN_STATES.get(run["status"], run["status"])}
            for run in data["imports"]
        ]
        if section == "overview":
            context["counts"] = [(label, data["users"].get(role, 0)) for role, label in ROLES.items()]
    return render(request, "admin_cabinet.html", context)
