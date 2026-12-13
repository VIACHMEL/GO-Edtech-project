"""Cabinet pages for videos and their audiences."""

from urllib.parse import urlsplit

from django.shortcuts import redirect, render
from django.views.decorators.http import require_http_methods

import backend_client as backend
from learning_ui import request_error


PAGE_SIZE = 20


@require_http_methods(["GET", "POST"])
def knowledge(request, role, video_id=None, adding=False):
    token = request.COOKIES.get("go_session", "")
    teacher = role == "teacher"
    base_path = f"/api/v1/{role}/knowledge/videos"
    is_form = teacher and (adding or video_id is not None)
    if request.method == "POST" and not is_form:
        return request_error(backend.BackendError(405, "Здесь можно только просматривать видео."))

    context = {
        "page_title": "База знаний",
        "active_page": "knowledge",
        "teacher": teacher,
        "cabinet_template": f"{role}_base.html",
        "list_route": f"{role}-knowledge",
        "video_id": video_id,
        "is_form": is_form,
    }
    status = 200
    try:
        profile = backend.get_json("/api/v1/me", token)
        if profile["role"] != role:
            raise backend.BackendError(403, "Этот раздел недоступен для вашей роли.")
        context["profile"] = profile
        if is_form:
            api_path = f"{base_path}/{video_id}" if video_id else base_path
            if request.method == "POST":
                video = {name: request.POST.get(name, "") for name in ("title", "description", "url", "revision")}
                recipients = request.POST.getlist("student")
                context["video"] = video
                context["recipients"] = recipients
                try:
                    revision = int(video["revision"] or 0)
                    student_ids = [int(student) for student in recipients]
                    if not 0 <= revision < 2**63 or any(not 0 < student < 2**63 for student in student_ids):
                        raise ValueError
                    backend.get_json(api_path, token, "PUT" if video_id else "POST", {
                        **video, "revision": revision, "student_ids": student_ids,
                    })
                except ValueError:
                    context["error"] = "Проверьте, кому вы открываете доступ."
                    status = 400
                except backend.BackendError as error:
                    if error.status not in (400, 409):
                        raise
                    context["error"] = error.message
                    status = error.status
                else:
                    return redirect("teacher-knowledge")
            elif video_id:
                context["video"] = backend.get_json(api_path, token)
                context["recipients"] = [str(student) for student in context["video"].get("student_ids", [])]

            context["students"] = backend.get_teacher_students(status="active", token=token)["students"]
            for student in context["students"]:
                student["selected"] = str(student["id"]) in context.get("recipients", ())
        else:
            before = request.GET.get("before", "")
            if before and (len(before) > 19 or not before.isascii() or not before.isdecimal()):
                raise backend.BackendError(400, "Некорректная страница видеотеки.")
            videos = backend.get_json(f"{base_path}?limit={PAGE_SIZE + 1}" + (f"&before_id={before}" if before else ""), token)
            context["videos"] = videos[:PAGE_SIZE]
            context["before"] = before
            if len(videos) > PAGE_SIZE:
                context["next_before"] = videos[PAGE_SIZE - 1]["id"]
            for video in context["videos"]:
                try:
                    video["host"] = urlsplit(video["url"]).hostname
                except ValueError:
                    video["host"] = "Смотреть видео"
    except backend.BackendError as error:
        return request_error(error)

    response = render(request, "knowledge.html", context, status=status)
    response["Cache-Control"] = "no-store"
    return response
