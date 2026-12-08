"""Редактор визитки. Данные — через Go API."""
import json

from django.http import Http404
from django.shortcuts import redirect, render
from django.views.decorators.cache import never_cache
from django.views.decorators.http import require_http_methods

import backend_client as backend
from pages import backend_error
from card_forms import CardForm
from card_constants import (
    ACTION_DELETE, ACTION_PUBLISH, ACTION_SAVE, ACTION_UNPUBLISH,
    BLOCK_TYPES, CARD_API_PATH, CARD_PAGE_PATH, CARD_PUBLIC_PREFIX, FONTS, PALETTES,
)


@never_cache
@require_http_methods(["GET", "POST"])
def teacher_card(request):
    token = request.COOKIES.get("go_session", "")
    try:
        profile = backend.get_json("/api/v1/me", token)
        if profile["role"] != "teacher":
            raise backend.BackendError(403, "Требуется роль преподавателя")
        card = backend.get_json(CARD_API_PATH, token)
    except backend.BackendError as error:
        return backend_error(request, error)

    if request.method != "POST":
        return _render(request, card, profile)

    action = request.POST.get("action", ACTION_SAVE)
    if action == ACTION_PUBLISH:
        return _publish(request, token, card, profile)
    if action == ACTION_UNPUBLISH:
        backend.get_json(CARD_API_PATH + "/unpublish", token, "POST")
        return redirect(CARD_PAGE_PATH)
    if action == ACTION_DELETE:
        backend.get_json(CARD_API_PATH, token, "DELETE")
        return redirect(CARD_PAGE_PATH)
    return _save(request, token, card, profile)


def _save(request, token, card, profile):
    ok, response = _save_draft(request, token, card, profile)
    return response if not ok else redirect(CARD_PAGE_PATH)


def _publish(request, token, card, profile):
    ok, response = _save_draft(request, token, card, profile)
    if not ok:
        return response
    backend.get_json(CARD_API_PATH + "/publish", token, "POST")
    return redirect(CARD_PAGE_PATH)


def _save_draft(request, token, card, profile):
    """Returns (success, response_or_none)."""
    form = CardForm(request.POST)
    raw_blocks = request.POST.get("blocks_json", "")
    if form.is_valid():
        try:
            backend.get_json(CARD_API_PATH, token, "PUT", form.payload())
            return True, None
        except backend.BackendError as error:
            if error.status not in (400, 409):
                raise
            form.add_error(None, error.message)
    return False, _render(request, card, profile, form=form, blocks_json=raw_blocks)


def _render(request, card, profile, form=None, blocks_json=None):
    if form is None:
        form = CardForm(initial={
            "palette": card["theme"]["palette"],
            "font": card["theme"]["font"],
            "revision": card["revision"],
        })
    if blocks_json is None:
        blocks_json = json.dumps(card["blocks"], ensure_ascii=False)
    public_url = ""
    if card.get("slug") and card["status"] == "published":
        public_url = f"{CARD_PUBLIC_PREFIX}{card['slug']}/"
    return render(request, "teacher_card.html", {
        "profile": profile,
        "card": card,
        "form": form,
        "public_url": public_url,
        "blocks_json": blocks_json,
        "block_types": BLOCK_TYPES,
        "palettes": PALETTES,
        "fonts": FONTS,
        "action_save": ACTION_SAVE,
        "action_publish": ACTION_PUBLISH,
        "action_unpublish": ACTION_UNPUBLISH,
        "action_delete": ACTION_DELETE,
        "active_page": "card",
        "page_title": "Визитка",
        "live": True,
    })


@require_http_methods(["GET"])
def public_card(request, slug):
    """Публичная страница визитки (доступна без входа)."""
    try:
        # Запрос к публичному эндпоинту Go (без токена)
        card = backend.get_json(f"/api/v1/public/cards/{slug}")
    except backend.BackendError as error:
        if error.status == 404:
            raise Http404("Визитка не найдена или снята с публикации")
        return backend_error(request, error)

    return render(request, "card_public.html", {
        "card": card,
        "page_title": "Визитка репетитора",
    })