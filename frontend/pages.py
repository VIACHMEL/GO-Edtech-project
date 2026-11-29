"""Страницы сайта: данные и авторизация приходят из Go."""

from datetime import datetime, timezone

from django.conf import settings
from django.contrib.staticfiles import finders
from django.http import Http404
from django.middleware.csrf import rotate_token
from django.shortcuts import redirect, render
from django.utils.dateparse import parse_datetime
from django.views.decorators.http import require_GET, require_POST, require_http_methods

import backend_client as backend
import learning_ui


@require_GET
def index(request):
    return render(request, "index.html")


@require_GET
def login_help(request):
    return render(request, "login_help.html")


@require_http_methods(["GET", "POST"])
def register(request):
    fields = {name: request.POST.get(name, "") for name in ("name", "email", "role")}
    if request.method == "POST":
        password = request.POST.get("password", "")
        try:
            profile = backend.get_json("/api/v1/register", method="POST", data={
                **fields, "password": password,
            })
        except backend.BackendError as error:
            message = "Этот email уже зарегистрирован" if error.status == 409 else error.message
            return render(request, "register.html", {"fields": fields, "error": message}, status=error.status)
        try:
            data = backend.get_json("/api/v1/login", method="POST", data={
                "email": fields["email"], "password": password,
            })
        except backend.BackendError as error:
            return render(request, "login.html", {
                "error": "Аккаунт создан, но автоматический вход не удался. Войдите вручную.",
            }, status=error.status)
        rotate_token(request)
        response = redirect("/teacher/" if profile["role"] == "teacher" else "/student/")
        response.set_cookie("go_session", data["token"], max_age=86400,
                            httponly=True, secure=settings.SESSION_COOKIE_SECURE,
                            samesite="Lax", path="/")
        return response
    return render(request, "register.html", {"fields": {"role": "student"}})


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
    token = request.COOKIES.get("go_session", "")
    filters = {name: request.GET.get(name, "").strip()
               for name in ("subject", "year", "task_number", "task_type", "limit")}
    try:
        profile = backend.get_json("/api/v1/me", token)
        if profile["role"] != "teacher":
            raise backend.BackendError(403, "Требуется роль преподавателя.")
        builder = backend.get_teacher_builder(filters, token)
        draft_id = request.GET.get("draft", "")
        builder.update({"worksheet_id": 0, "revision": 0, "selected_tasks": [], "max_attempts": 1})
        if draft_id:
            if len(draft_id) > 19 or not draft_id.isascii() or not draft_id.isdecimal() or not 0 < int(draft_id) < 2**63:
                raise Http404("Черновик не найден")
            draft = backend.get_json(f"/api/v1/teacher/worksheets/{int(draft_id)}/draft", token)
            builder.update({"worksheet_id": draft["id"], "revision": draft["revision"],
                            "draft_title": draft["title"], "selected_tasks": draft["tasks"],
                            "max_attempts": draft["max_attempts"]})
        assignment_context = learning_ui.builder_assignment_context(request, token)
    except backend.BackendError as error:
        return backend_error(request, error)
    builder["user_id"] = profile["id"]
    response = render(request, "teacher_builder.html", {
        "profile": profile, "live": True, "page_title": "Конструктор", "active_page": "builder",
        "builder": builder, "filters": filters,
        **assignment_context,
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
    response = render(request, "solve.html", {
        "variant": variant,
        "board_assets_ready": bool(finders.find("solve-board/dist/solve-board.js")),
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
            response = redirect("/teacher/" if profile["role"] == "teacher" else "/student/")
            response.set_cookie("go_session", data["token"], max_age=86400 if remember else None,
                                httponly=True, secure=settings.SESSION_COOKIE_SECURE,
                                samesite="Lax", path="/")
            return response
        except backend.BackendError as exc:
            error, status = exc.message, exc.status
    return render(request, "login.html", {"error": error, "email": email, "remember": remember}, status=status)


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
    student_work = None
    if teacher:
        for key, fetch in (("students", backend.get_teacher_students), ("groups", backend.get_teacher_groups)):
            try:
                page = fetch(token=token)
                roster[key] = {"total": page.get("total", "—"), "active_count": page.get("active_count")}
            except backend.BackendError:
                # The cabinet's links are usable even when a summary endpoint is unavailable.
                roster[key] = {"total": "—", "active_count": None}
    else:
        try:
            assignments = backend.get_json("/api/v1/student/assignments", token)
            active = [work for work in assignments if work["status"] == "active"]
            if active:
                no_deadline = datetime.max.replace(tzinfo=timezone.utc)
                student_work = min(active, key=lambda work: (
                    parse_datetime(work["due_at"]) if work.get("due_at") else no_deadline, -work["id"],
                ))
                raw_due = student_work.get("due_at")
                if raw_due:
                    deadline = parse_datetime(raw_due).astimezone(learning_ui.MOSCOW)
                    student_work["due_label"] = deadline.strftime("%d.%m.%Y, %H:%M")
        except backend.BackendError:
            # Main navigation remains available during a learning API outage.
            pass
    response = render(request, "teacher.html" if teacher else "student.html", {
        "profile": profile, "live": True, "page_title": "Обзор", "active_page": "overview",
        "workspace_role": "Преподаватель" if teacher else "Ученик",
        "workspace_label": "Кабинет", "workspace_home": "/teacher/" if teacher else "/student/",
        "roster": roster, "student_work": student_work,
    })
    response["Cache-Control"] = "no-store"
    return response
