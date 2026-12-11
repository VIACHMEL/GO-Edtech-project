"""Teacher controls for the Google Calendar integration owned by Go."""

from datetime import date, datetime
from urllib.parse import urlencode, urlsplit

from django.shortcuts import redirect
from django.urls import reverse
from django.utils.dateparse import parse_datetime
from django.views.decorators.http import require_GET, require_http_methods

from django.utils.timezone import get_current_timezone
import backend_client as backend
from calendar_ui import month_url
from learning_ui import request_error
from reviews_ui import render_private


API = "/api/v1/teacher/google-calendar"
RESULTS = {
    "connected": "Google Календарь подключён.",
    "synced": "Занятие синхронизировано.",
    "disconnected": "Google Календарь отключён. Экспортированные события остаются в Google.",
    "cancelled": "Подключение Google отменено.",
}
ERROR_RESULTS = {
    "error": "Google не завершил подключение. Повторите попытку. Если ошибка повторится, сообщите администратору.",
    "expired": "Ссылка подключения истекла или уже использована. Нажмите «Подключить Google» ещё раз в том же браузере.",
    "google_setup": "Google не принял настройки приложения. Попросите администратора проверить OAuth-клиент, адрес возврата и доступность Calendar API.",
    "google_reconnect": "Google не предоставил доступ к событиям. Подключите аккаунт заново и разрешите доступ к календарю.",
}


def calendar_redirect(**parameters):
    response = redirect(reverse("google-calendar") + "?" + urlencode(parameters))
    response["Cache-Control"] = "no-store"
    response["Referrer-Policy"] = "no-referrer"
    return response


@require_GET
def google_calendar_callback(request):
    state = request.GET.get("state", "")
    provider_error = request.GET.get("error", "")
    code = "" if provider_error else request.GET.get("code", "")
    try:
        response = backend.get_json(API + "/callback", request.COOKIES.get("go_session", ""), "POST",
                                    {"state": state, "code": code})
    except backend.BackendError as error:
        result = error.code if error.code in ERROR_RESULTS else "expired" if error.status == 400 else "error"
        return calendar_redirect(result=result)
    # Go must consume the session-bound state even after refusal. Never echo Google query values.
    if provider_error and provider_error != "access_denied":
        setup_errors = {"invalid_client", "unauthorized_client", "redirect_uri_mismatch", "org_internal"}
        return calendar_redirect(result="google_setup" if provider_error in setup_errors else "error")
    return calendar_redirect(result="connected" if response["connected"] else "cancelled")


@require_http_methods(["GET", "POST"])
def google_calendar_page(request):
    token = request.COOKIES.get("go_session", "")
    fields = request.POST if request.method == "POST" else request.GET
    zone = get_current_timezone()
    status = 200
    error_message = ""
    try:
        raw_day = fields.get("day")
        day = date.fromisoformat(raw_day) if raw_day else datetime.now(zone).date()
        if not 1 <= day.year < 9999:
            raise ValueError
    except ValueError:
        return request_error(backend.BackendError(400, "Укажите корректную дату."))
    try:
        profile = backend.get_json("/api/v1/me", token)
        if profile["role"] != "teacher":
            raise backend.BackendError(403, "Этот раздел доступен преподавателям.")
        if request.method == "POST":
            action = fields.get("action")
            try:
                if action == "connect":
                    result = backend.get_json(API + "/connect", token, "POST", {})
                    target = urlsplit(result["authorization_url"])
                    if (target.scheme, target.netloc, target.path) != ("https", "accounts.google.com", "/o/oauth2/v2/auth"):
                        raise backend.BackendError(503, "Не удалось открыть авторизацию Google.")
                    response = redirect(result["authorization_url"])
                    response["Cache-Control"] = "no-store"
                    response["Referrer-Policy"] = "no-referrer"
                    return response
                if action == "disconnect":
                    backend.get_json(API + "/disconnect", token, "POST", {})
                    return calendar_redirect(day=day.isoformat(), result="disconnected")
                if action == "sync":
                    lesson_id = fields.get("lesson_id", "")
                    if not (lesson_id.isascii() and lesson_id.isdecimal() and len(lesson_id) <= 19
                            and 0 < int(lesson_id) < 2**63):
                        raise backend.BackendError(400, "Укажите корректный номер занятия.")
                    backend.get_json(f"{API}/lessons/{lesson_id}/sync", token, "POST", {})
                    return calendar_redirect(day=day.isoformat(), result="synced")
                raise backend.BackendError(400, "Действие не найдено.")
            except backend.BackendError as error:
                status, error_message = error.status, error.message
        data = backend.get_json(API + "?" + urlencode({"day": day.isoformat(), "timezone": str(zone)}), token)
    except backend.BackendError as error:
        return request_error(error)
    for window in data.get("windows") or []:
        window["start"] = parse_datetime(window["start"]).astimezone(zone)
        window["end"] = parse_datetime(window["end"]).astimezone(zone)
        elapsed = (window["end"].timestamp() - window["start"].timestamp()) // 60
        window["minutes"] = int(elapsed)
        window["plan_url"] = month_url("teacher", window["start"].date(), new=1,
                                       slot=window["start"].strftime("%H:%M"), minutes=min(60, int(elapsed)))
    for lesson in data.get("lessons") or []:
        lesson["start_at"] = parse_datetime(lesson["start_at"]).astimezone(zone)
        lesson["end_at"] = parse_datetime(lesson["end_at"]).astimezone(zone)
    result = request.GET.get("result", "")
    response = render_private(request, "google_calendar.html", {
        "profile": profile, "base_template": "teacher_base.html", "active_page": "calendar", "page_title": "Google Календарь",
        "calendar_url": month_url("teacher", day), "data": data, "day": day, "calendar_zone": str(zone),
        "message": RESULTS.get(result, ""), "error": error_message or ERROR_RESULTS.get(result, ""),
    }, status=status)
    response["Referrer-Policy"] = "same-origin"
    return response
