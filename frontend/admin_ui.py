"""Административные страницы получают данные только из Go API."""

from urllib.parse import urlencode

from django.conf import settings
from django.middleware.csrf import rotate_token
from django.shortcuts import redirect, render
from django.urls import reverse
from django.utils.dateparse import parse_datetime
from django.views.decorators.cache import never_cache
from django.views.decorators.debug import sensitive_post_parameters, sensitive_variables
from django.views.decorators.http import require_GET, require_POST, require_http_methods
from django.views.csrf import csrf_failure as django_csrf_failure

import backend_client as backend


API = "/api/v1/admin/"
COOKIE = "go_admin_session"
COOKIE_PATH = "/admin/"
PAGES = {"overview": "Обзор", "users": "Пользователи", "imports": "Импорт"}
ROLES = {"admin": "Администратор", "teacher": "Преподаватель", "student": "Ученик"}
ROLE_COUNTS = {"teacher": "Преподаватели", "student": "Ученики", "admin": "Администраторы"}
STATUSES = {"active": "Активен", "disabled": "Заморожен"}
ACCOUNT_NOTICES = {"activate": "Доступ восстановлен.", "freeze": "Доступ заморожен.",
                   "delete": "Учётная запись удалена.", "password": "Пароль заменён. Прежние сеансы завершены."}
SOURCES = {"kompege.ru": "КЕГЭ", "3.shkolkovo.online": "Школково"}
BANK_SOURCES = {**SOURCES, "giagid.ru": "ГИАгид"}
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
            "status_label": STATUSES.get(user["status"], user["status"]),
            "registered": parse_datetime(user["created_at"]) if user.get("created_at") else None}


def import_labels(run):
    return {**run, "source_label": SOURCES.get(run["source"], run["source"]),
            "status_label": RUN_STATES.get(run["status"], run["status"]),
            "started": parse_datetime(run["started_at"]) if run.get("started_at") else None}


@never_cache
@require_GET
def admin_cabinet(request, section="overview", user_id=None):
    return render_cabinet(request, section, user_id)


@never_cache
@require_POST
def admin_account_action(request, user_id):
    token = request.COOKIES.get(COOKIE, "")
    if not token:
        return redirect("admin-login")
    action = request.POST.get("action", "")
    try:
        result = backend.get_json(f"{API}users/{user_id}/actions", token, "POST", {
            "action": action, "confirm_id": request.POST.get("confirm_id", "").strip(),
        })
    except backend.BackendError as error:
        return render_cabinet(request, "users", user_id, action_error=error)
    if result.get("session_revoked"):
        response = redirect("admin-login")
        response.delete_cookie(COOKIE, path=COOKIE_PATH, samesite="Strict")
        return response
    destination = reverse("admin-users") if action == "delete" else reverse("admin-user", args=[user_id])
    return redirect(f"{destination}?{urlencode({'changed': action})}")


@never_cache
@require_POST
@sensitive_post_parameters("password", "confirm")
@sensitive_variables("password", "token")
def admin_account_password(request, user_id):
    token = request.COOKIES.get(COOKIE, "")
    if not token:
        return redirect("admin-login")
    password = request.POST.get("password", "")
    if password != request.POST.get("confirm", ""):
        error = backend.BackendError(400, "Пароли не совпадают.")
        return render_cabinet(request, "users", user_id, password_error=error)
    try:
        result = backend.get_json(f"{API}users/{user_id}/password", token, "POST", {"password": password})
    except backend.BackendError as error:
        return render_cabinet(request, "users", user_id, password_error=error)
    if result.get("session_revoked"):
        response = redirect("admin-login")
        response.delete_cookie(COOKIE, path=COOKIE_PATH, samesite="Strict")
        return response
    destination = reverse("admin-user", args=[user_id])
    return redirect(f"{destination}?changed=password")


def render_cabinet(request, section, user_id, action_error=None, password_error=None):
    token = request.COOKIES.get(COOKIE, "")
    if not token:
        return redirect("admin-login")
    context = {"title": PAGES[section], "section": section, "roles": ROLES,
               "statuses": STATUSES, "sources": SOURCES}
    if action_error:
        context["action_error"] = action_error.message
    elif password_error:
        context["password_error"] = password_error.message
    elif section == "users":
        context["notice"] = ACCOUNT_NOTICES.get(request.GET.get("changed"))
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
        context["runs"] = [import_labels(run) for run in data["imports"]]
        if bank := data.get("bank"):
            context["bank"] = {
                "total": bank["total"],
                "sources": [(BANK_SOURCES.get(source, source), count)
                            for source, count in sorted(bank["by_source"].items(), key=lambda item: (-item[1], item[0]))],
            }
        if section == "overview":
            active = data.get("active_users", {})
            context["counts"] = [
                (role, label, count, count - active[role] if role in active else None)
                for role, label in ROLE_COUNTS.items() for count in (data["users"].get(role, 0),)
            ]
            sources = data.get("sources", {run["source"]: run for run in data["imports"]})
            context["import_sources"] = [(key, label, import_labels(sources[key]) if key in sources else None)
                                         for key, label in SOURCES.items()]
    error = action_error or password_error
    return render(request, "admin_cabinet.html", context, status=error.status if error else 200)
