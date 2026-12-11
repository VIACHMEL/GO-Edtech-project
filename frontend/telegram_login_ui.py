"""Browser half of Telegram sign-in; Go alone verifies the bot and issues sessions."""
import re
from urllib.parse import urlsplit

from django.conf import settings
from django.http import JsonResponse
from django.middleware.csrf import rotate_token
from django.shortcuts import redirect, render
from django.urls import reverse
from django.views.decorators.http import require_http_methods

import backend_client as backend
from account_ui import private, session

ROUTE = "/api/v1/auth/telegram/"
COOKIE = "edtech_tg_login"
TICKET = re.compile(r"[A-Za-z0-9_-]{48}")
SECRET = re.compile(r"[a-f0-9]{64}")


def valid_launch(url, ticket):
    parts = urlsplit(url)
    return (parts.scheme == "https" and parts.netloc == "t.me"
            and bool(re.fullmatch(r"/[A-Za-z0-9_]{5,32}", parts.path))
            and parts.query == "start=signin_" + ticket and not parts.fragment)


@require_http_methods(["GET", "POST"])
def telegram_login(request):
    route = reverse("telegram-login")
    wants_json = request.headers.get("Accept") == "application/json"

    def page(context, status=200):
        return private(render(request, "telegram_login.html", context, status=status),
                       referrer_policy="same-origin")

    def failure(message, status):
        if wants_json:
            return private(JsonResponse({"error": message}, status=status))
        return page({"error": message}, status)

    action = request.POST.get("action") if request.method == "POST" else "view"
    try:
        if action == "start":
            data = backend.get_json(ROUTE + "start", method="POST")
            ticket, secret, url = data.get("ticket", ""), data.get("browser_secret", ""), data.get("url", "")
            if not (TICKET.fullmatch(ticket) and SECRET.fullmatch(secret) and valid_launch(url, ticket)):
                return failure("Не удалось открыть бота. Попробуйте позже или войдите по паролю.", 503)
            wait = route + "?request=" + ticket
            response = private(JsonResponse({"url": url, "wait_url": wait}) if wants_json else redirect(wait))
            response.set_cookie(COOKIE, secret, max_age=300, httponly=True,
                                secure=settings.SESSION_COOKIE_SECURE, samesite="Strict", path=route)
            return response
        if action not in ("check", "view"):
            return failure("Неизвестное действие.", 400)
        ticket = request.POST.get("ticket", "") if action == "check" else request.GET.get("request", "")
        if action == "view" and not ticket:
            return page({})
        secret = request.COOKIES.get(COOKIE, "")
        if not (TICKET.fullmatch(ticket) and SECRET.fullmatch(secret)):
            return failure("Запрос истёк или открыт в другом браузере. Начните вход заново.", 400)
        data = backend.get_json(ROUTE + "status", method="POST",
                                data={"ticket": ticket, "browser_secret": secret, "finish": action == "check"})
        if action == "check" and data.get("token") and data.get("role") in ("student", "teacher"):
            home = "/" + data["role"] + "/"
            rotate_token(request)
            response = session(JsonResponse({"destination": home}) if wants_json else redirect(home), data["token"])
            response.delete_cookie(COOKIE, path=route, samesite="Strict")
            return response
        if (data.get("ticket") != ticket or data.get("state") not in ("pending", "approved")
                or not valid_launch(data.get("url", ""), ticket)):
            return failure("Не удалось проверить вход. Начните заново.", 503)
        if wants_json:
            return private(JsonResponse({"state": data["state"]}))
        return page({"handoff": data})
    except backend.BackendError as error:
        return failure(error.message, error.status)
