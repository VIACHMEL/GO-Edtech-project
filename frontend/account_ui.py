"""Django forms for account routes owned by Go."""

from django.conf import settings
from django.http import HttpResponse, HttpResponseBadRequest
from django.shortcuts import redirect, render
from django.views.decorators.http import require_http_methods

import backend_client as backend
from reviews_ui import render_private

AVATARS = ("Кот в очках", "Лягушка в наушниках", "Панда", "Лисёнок", "Осьминог",
           "Корги", "Сова", "Динозавр", "Зайка", "Пингвин")
ACCOUNT = "/api/v1/me/account"
RESET = "/api/v1/auth/password/reset/"
SECTIONS = {"profile": "Профиль", "notifications": "Уведомления", "security": "Безопасность", "appearance": "Оформление"}


@require_http_methods(["GET"])
def avatar_image(request, owner):
    try:
        data, mime = backend.get_private_photo(f"/api/v1/avatars/{owner}", request.COOKIES.get("go_session", ""))
    except backend.BackendError as error:
        return private(HttpResponse(status=error.status))
    return private(HttpResponse(data, content_type=mime, headers={"X-Content-Type-Options": "nosniff"}))


def save_avatar(request, token):
    path = "/api/v1/me/avatar"
    choice = request.POST.get("preset", "")
    if request.POST.get("reset_avatar") == "yes":
        return backend.get_json(path, token, "PUT", {"preset": 0})
    photo = request.FILES.get("photo")
    if photo:
        if photo.size > 5 * 1024 * 1024:
            raise backend.BackendError(413, "Выберите фото до 5 МБ.")
        return backend.post_private_photo(path, token, photo.read())
    if choice not in {str(n) for n in range(1, len(AVATARS) + 1)}:
        raise backend.BackendError(400, "Выберите аватарку или загрузите фото.")
    return backend.get_json(path, token, "PUT", {"preset": int(choice)})


def private(response, *, referrer_policy="no-referrer"):
    response["Cache-Control"] = "no-store"
    response["Referrer-Policy"] = referrer_policy
    return response


def session(response, token):
    response.set_cookie("go_session", token, httponly=True, secure=settings.SESSION_COOKIE_SECURE, samesite="Lax")
    return private(response)


@require_http_methods(["GET", "POST"])
def password_request(request):
    if not settings.PASSWORD_RECOVERY_ENABLED:
        return private(redirect("/login/"))
    email = request.POST.get("email", "").strip()
    context = {"email": email}
    status = 200
    if request.method == "POST":
        try:
            backend.get_json(RESET + "request", method="POST", data={"email": email})
            context["sent"] = True
        except backend.BackendError as error:
            context["error"], status = error.message, error.status
    return private(render(request, "login_help.html", context, status=status), referrer_policy="strict-origin")


@require_http_methods(["GET", "POST"])
def password_reset(request):
    if not settings.PASSWORD_RECOVERY_ENABLED:
        return private(redirect("/login/"))
    token = request.POST.get("token", "") if request.method == "POST" else request.GET.get("token", "")
    context = {"token": token if len(token) <= 256 else ""}
    status = 200
    if request.method == "POST":
        if request.POST.get("password") != request.POST.get("confirm"):
            context["error"], status = "Пароли не совпадают.", 400
        else:
            try:
                backend.get_json(RESET + "confirm", method="POST", data={"token": context["token"], "password": request.POST.get("password", "")})
                context["changed"] = True
            except backend.BackendError as error:
                context["error"], status = error.message, error.status
    return private(render(request, "reset_password.html", context, status=status), referrer_policy="strict-origin")


@require_http_methods(["GET", "POST"])
def account_settings(request):
    token = request.COOKIES.get("go_session", "")
    section = request.GET.get("section", "profile")
    if section not in SECTIONS:
        return private(HttpResponseBadRequest("Раздел настроек не найден."))
    try:
        profile = backend.get_json("/api/v1/me", token)
    except backend.BackendError as error:
        if error.status == 401:
            return private(redirect("/login/"))
        return private(render(request, "account_unavailable.html", {"error": error.message}, status=error.status))
    context = {"avatars": AVATARS, "profile": profile, "sections": SECTIONS, "section": section, "page_title": "Настройки",
               "base_template": f"{profile['role']}_base.html", "active_page": "settings",
               "workspace_home": f"/{profile['role']}/", "saved": request.GET.get("saved", "")}
    status = 200
    if request.method == "POST":
        action = request.POST.get("action", "")
        path = "/settings/?section=" + section + "&saved=" + action
        context["action"] = action
        try:
            if action == "avatar" and section == "profile":
                save_avatar(request, token)
            elif action == "profile" and section == "profile":
                backend.get_json("/api/v1/me", token, "PUT", {"name": request.POST.get("name", "")})
            elif action == "username" and section == "profile":
                backend.get_json(ACCOUNT, token, "PATCH", {"username": request.POST.get("username", "")})
            elif action == "reminders" and section == "notifications":
                backend.get_json(ACCOUNT, token, "PATCH", {"telegram_reminders": request.POST.get("reminders") == "on"})
            elif action == "password" and section == "security":
                result = backend.get_json("/api/v1/me/password", token, "POST",
                                          {"current_password": request.POST.get("current_password", ""), "new_password": request.POST.get("new_password", "")})
                return session(redirect(path), result["token"])
            elif action == "telegram-login-setting" and section == "security":
                result = backend.get_json("/api/v1/me/telegram/login-setting", token, "POST", {
                    "enabled": request.POST.get("enabled") == "yes",
                    "password": request.POST.get("current_password", ""),
                })
                return session(redirect(path), result["token"])
            elif action == "telegram-link" and section == "notifications":
                context["telegram_link"] = backend.get_json("/api/v1/me/telegram", token, "POST")["url"]
            elif action == "telegram-unlink" and section == "notifications":
                result = backend.get_json("/api/v1/me/telegram", token, "DELETE")
                return session(redirect(path), result["token"])
            else:
                raise ValueError
            if not context.get("telegram_link"):
                return private(redirect(path))
        except ValueError:
            return private(HttpResponseBadRequest("Проверьте данные формы."))
        except backend.BackendError as error:
            context["form_error"], status = error.message, error.status
            if action == "password" and status in (400, 403):
                context["password_field"] = "current" if status == 403 else "new"
            if action in ("profile", "username"):
                context["entered_name"] = request.POST.get("name", "")
                context["entered_username"] = request.POST.get("username", "")
    if section != "appearance":
        try:
            context["account"] = backend.get_json(ACCOUNT, token)
        except backend.BackendError as error:
            context.setdefault("error", error.message)
            status = status if status != 200 else error.status
    if section == "notifications" and not context.get("account", {}).get("telegram_linked"):
        try:
            context["telegram_config"] = backend.get_json("/api/v1/me/telegram/config", token)
        except backend.BackendError:
            context["telegram_config_unavailable"] = True
    return private(render_private(request, "account_settings.html", context, status=status), referrer_policy="same-origin")
