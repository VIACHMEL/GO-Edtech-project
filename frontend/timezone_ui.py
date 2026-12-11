"""Per-request time zones. Dates stay absolute in the Go API; no process-global preference."""

from zoneinfo import ZoneInfo, ZoneInfoNotFoundError, available_timezones
from functools import lru_cache
from urllib.parse import unquote
from django.utils import timezone
from django.shortcuts import redirect
from django.http import HttpResponseBadRequest
from django.views.decorators.http import require_POST
from django.conf import settings


def zone(name):
    if (
        not name
        or len(name) > 90
        or name in {"localtime", "Factory"}
        or name.startswith(("posix/", "right/"))
    ):
        return None
    try:
        return ZoneInfo(name)
    except (ValueError, ZoneInfoNotFoundError):
        return None


class BrowserTimezone:
    def __init__(self, get_response):
        self.get_response = get_response

    def __call__(self, request):
        fixed = zone(request.COOKIES.get("edtech_tz"))
        device = zone(unquote(request.COOKIES.get("edtech_device_tz", "")))
        # UTC fallback for a browser that sends no detectable time zone.
        with timezone.override(fixed or device or ZoneInfo("UTC")):
            return self.get_response(request)


@lru_cache(maxsize=1)
def common_zones():
    return sorted(
        x
        for x in available_timezones()
        if "/" in x and not x.startswith(("posix/", "right/", "SystemV/", "Etc/"))
    )


def timezone_context(request):
    return {
        "timezone_name": timezone.get_current_timezone_name(),
        "timezone_fixed": request.COOKIES.get("edtech_tz", ""),
        "timezone_get": request.method in ("GET", "HEAD")
        and request.path.startswith(("/student/", "/teacher/", "/solve/", "/settings/"))
        and "callback" not in request.path,
        "timezone_options": common_zones if request.path.endswith("/settings/") else (),
    }


@require_POST
def choose_zone(request):
    value = request.POST.get("zone", "").strip()
    if value and not zone(value):
        return HttpResponseBadRequest("Выберите часовой пояс из списка.")
    response = redirect("/settings/?section=profile&saved=timezone")
    if value:
        response.set_cookie(
            "edtech_tz",
            value,
            max_age=31536000,
            samesite="Lax",
            secure=settings.SESSION_COOKIE_SECURE,
            httponly=True,
        )
    else:
        response.delete_cookie("edtech_tz", samesite="Lax")
    return response
