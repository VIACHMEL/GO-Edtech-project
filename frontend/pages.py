"""Страницы сайта: данные и авторизация приходят из Go."""

from os import stat

from django.conf import settings
from django.contrib.staticfiles import finders
from django.http import Http404, JsonResponse
from django.middleware.csrf import rotate_token
from django.shortcuts import redirect, render
from django.views.decorators.http import require_GET, require_POST, require_http_methods

import backend_client as backend
import learning_ui
from overview_ui import overview_context


LANDING_REVIEWS = ()

SAMPLE_LANDING_REVIEWS = (
    {
        "quote": "Пока один ученик решает, я разбираю задачу со вторым. За один час получается провести два оплачиваемых занятия.",
        "feature": "Параллельные занятия",
    },
    {
        "quote": "Выдаю каждому свой вариант и вижу, где кто остановился. Переключаюсь между досками и успеваю разобрать ошибки с обоими.",
        "feature": "Совместная доска",
    },
    {
        "quote": "Нахожу задачи нужного типа и сохраняю варианты к урокам заранее. На занятии сразу начинаем решать.",
        "feature": "Подготовка к уроку",
    },
    {
        "quote": "Вижу, сколько принесли параллельные уроки и какие оплаты ещё жду.",
        "feature": "CRM преподавателя",
    },
)


@require_GET
def index(request):
    show_review_preview = settings.DEBUG and settings.LANDING_REVIEW_PREVIEW and not LANDING_REVIEWS
    reviews = SAMPLE_LANDING_REVIEWS if show_review_preview else LANDING_REVIEWS
    return render(request, "index.html", {"reviews": reviews, "review_preview": show_review_preview})


def home_after_auth(role, invite=False):
    if role == "teacher":
        return "/teacher/"
    return "/student/?invite=1#student-invite" if invite else "/student/"


@require_http_methods(["GET", "POST"])
def register(request):
    fields = {name: request.POST.get(name, "") for name in ("name", "email", "role")}
    invite = request.GET.get("invite") == "1"
    if request.method == "POST":
        if fields["role"] not in ("teacher", "student"):
            return render(request, "register.html", {"fields": fields, "invite": invite,
                          "error": "Выберите роль: преподаватель или ученик."}, status=400)
        password = request.POST.get("password", "")
        try:
            profile = backend.get_json("/api/v1/register", method="POST", data={
                **fields, "password": password,
            })
        except backend.BackendError as error:
            message = "Этот email уже зарегистрирован" if error.status == 409 else error.message
            return render(request, "register.html", {"fields": fields, "invite": invite, "error": message}, status=error.status)
        try:
            data = backend.get_json("/api/v1/login", method="POST", data={
                "email": fields["email"], "password": password,
            })
        except backend.BackendError as error:
            return render(request, "login.html", {
                "error": "Аккаунт создан, но автоматический вход не удался. Войдите вручную.",
                "invite": invite, "email": fields["email"], "password_recovery_enabled": settings.PASSWORD_RECOVERY_ENABLED,
            }, status=error.status)
        rotate_token(request)
        response = redirect(home_after_auth(profile["role"], invite))
        response.set_cookie("go_session", data["token"], max_age=86400,
                            httponly=True, secure=settings.SESSION_COOKIE_SECURE,
                            samesite="Lax", path="/")
        return response
    role = request.GET.get("role", "")
    return render(request, "register.html", {"fields": {"role": role if role in ("teacher", "student") else ""}, "invite": invite})


@require_GET
def not_connected(request, title, active):
    try:
        profile = backend.get_json("/api/v1/me", request.COOKIES.get("go_session", ""))
    except backend.BackendError as error:
        return backend_error(request, error)
    teacher = profile["role"] == "teacher"
    return render(request, "not_connected.html", {
        "profile": profile, "live": True, "page_title": title, "active_page": active,
        "base_template": "teacher_base.html" if teacher else "student_base.html",
        "workspace_role": "Преподаватель" if teacher else "Ученик",
        "workspace_label": "Кабинет", "workspace_home": "/teacher/" if teacher else "/student/",
    })


@require_GET
def teacher_builder(request):
    from task_bank import label_tasks

    token = request.COOKIES.get("go_session", "")
    filters = {name: request.GET.get(name, "").strip()
               for name in ("subject", "year", "task_number", "task_type", "limit", "exam_type")}
    try:
        profile = backend.get_json("/api/v1/me", token)
        if profile["role"] != "teacher":
            raise backend.BackendError(403, "Требуется роль преподавателя.")
        builder = backend.get_teacher_builder(filters, token)
        if request.GET.get("part") == "bank":
            label_tasks(builder["tasks"])
            response = JsonResponse({"tasks": builder["tasks"]})
            response["Cache-Control"] = "no-store"
            return response
        draft_id = request.GET.get("draft", "")
        worksheet_id = request.GET.get("worksheet", "")
        selected_id = draft_id or worksheet_id
        builder.update({"worksheet_id": 0, "revision": 0, "selected_tasks": [], "max_attempts": 1})
        if selected_id:
            if len(selected_id) > 19 or not selected_id.isascii() or not selected_id.isdecimal() or not 0 < int(selected_id) < 2**63:
                raise Http404("Вариант не найден")
            path = f"/api/v1/teacher/worksheets/{int(selected_id)}/draft"
            variant = backend.get_json(path if draft_id else path + "?view=editor", token)
            builder.update(draft_title=variant["title"], selected_tasks=variant["tasks"],
                           max_attempts=variant["max_attempts"])
            if not draft_id and variant["status"] != "draft":
                builder.update(source_id=variant["id"], source_status=variant["status"])
            else:
                builder.update(worksheet_id=variant["id"], revision=variant["revision"])
    except backend.BackendError as error:
        return backend_error(request, error)
    builder["user_id"] = profile["id"]
    label_tasks(builder["tasks"])
    label_tasks(builder["selected_tasks"])
    response = render(request, "teacher_builder.html", {
        "profile": profile, "live": True, "page_title": "Конструктор", "active_page": "builder",
        "builder": builder, "filters": filters,
    })
    response["Cache-Control"] = "no-store"
    return response


@require_GET
def solve(request):
    attempt = request.GET.get("attempt", "")
    if not attempt:
        return redirect("/student/assignments/")
    if not attempt.isascii() or not attempt.isdecimal() or len(attempt) > 19:
        raise Http404("Попытка не найдена")
    try:
        token = request.COOKIES.get("go_session", "")
        path = f"/api/v1/attempts/{int(attempt)}"
        variant = backend.get_json(path + "/solve", token)
        if variant.get("can_answer"):
            answers = backend.get_json(path + "/answers", token)
            by_item = {answer["worksheet_item_id"]: answer.get("answer_data") for answer in answers}
            for task in variant["tasks"]:
                task["photo_urls"] = learning_ui.answer_photo_urls(int(attempt), task["id"], by_item.get(task["id"]))
    except backend.BackendError as error:
        if error.status == 404:
            raise Http404("Попытка не найдена") from error
        return backend_error(request, error)
    board_bundle = finders.find("solve-board/dist/solve-board.js")
    try:
        board_version = str(stat(board_bundle).st_mtime_ns) if board_bundle else ""
    except FileNotFoundError:
        board_version = ""
    response = render(request, "solve.html", {
        "variant": variant,
        "board_version": board_version,
    })
    response["Cache-Control"] = "no-store"
    return response


def backend_error(request, error):
    if error.status == 401:
        response = redirect("/login/")
        response.delete_cookie("go_session")
        return response
    return render(request, "login.html", {"error": error.message}, status=error.status)


@require_http_methods(["GET", "POST"])
def login(request):
    error, status = "", 200
    invite = request.GET.get("invite") == "1"
    if invite and request.method == "GET" and request.COOKIES.get("go_session"):
        try:
            profile = backend.get_json("/api/v1/me", request.COOKIES["go_session"])
            if profile.get("role") == "student":
                return redirect(home_after_auth("student", invite=True))
        except backend.BackendError:
            pass  # An expired session should still reach the sign-in form.
    email = request.POST.get("email", "")
    remember = request.POST.get("remember") == "on"
    if request.method == "POST":
        try:
            data = backend.get_json("/api/v1/login", method="POST", data={
                "email": email,
                "password": request.POST.get("password", ""),
            })
            profile = backend.get_json("/api/v1/me", data["token"])
            rotate_token(request)
            response = redirect(home_after_auth(profile["role"], invite))
            response.set_cookie("go_session", data["token"], max_age=86400 if remember else None,
                                httponly=True, secure=settings.SESSION_COOKIE_SECURE,
                                samesite="Lax", path="/")
            return response
        except backend.BackendError as exc:
            error, status = exc.message, exc.status
    return render(request, "login.html", {
        "error": error, "email": email, "remember": remember, "invite": invite,
        "password_recovery_enabled": settings.PASSWORD_RECOVERY_ENABLED,
    }, status=status)


@require_POST
def logout(request):
    try:
        backend.get_json("/api/v1/logout", request.COOKIES.get("go_session", ""), "POST")
    except backend.BackendError as error:
        return backend_error(request, error)
    response = redirect("/login/")
    response.delete_cookie("go_session")
    return response


@require_GET
def account(request):
    token = request.COOKIES.get("go_session", "")
    try:
        profile = backend.get_json("/api/v1/me", token)
    except backend.BackendError as error:
        return backend_error(request, error)
    teacher = profile["role"] == "teacher"
    roster = {}
    if teacher:
        try:
            page = backend.get_teacher_students(token=token)
            roster["students"] = {"total": page.get("total", "—"), "active_count": page.get("active_count")}
        except backend.BackendError:
            roster["students"] = {"total": "—", "active_count": None}
    response = render(request, "teacher.html" if teacher else "student.html", {
        "profile": profile, "live": True, "page_title": "Обзор", "active_page": "overview",
        "workspace_role": "Преподаватель" if teacher else "Ученик",
        "workspace_label": "Кабинет", "workspace_home": "/teacher/" if teacher else "/student/",
        "roster": roster, "invite": request.GET.get("invite") == "1", **overview_context(profile["role"], token),
    })
    response["Cache-Control"] = "no-store"
    return response
