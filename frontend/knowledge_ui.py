"""Cabinet pages for knowledge materials and their audiences."""

import json
import re
from urllib.parse import parse_qs, urlsplit

from django.shortcuts import redirect, render
from django.views.decorators.http import require_http_methods

import backend_client as backend
from learning_ui import request_error
from task_bank import EXAMS, EXAM_TOPICS, SUBJECTS


PAGE_SIZE = 20
FILE_LIMIT = 10 * 1024 * 1024
EXAM_OPTIONS = {
    f"{exam}:{subject}": {"label": f"{EXAMS[exam]} · {SUBJECTS[subject]}", "total": len(topics)}
    for (subject, exam), topics in EXAM_TOPICS.items()
}
YOUTUBE_HOSTS = {"youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com",
                 "youtube-nocookie.com", "www.youtube-nocookie.com"}


def youtube_cover(url):
    try:
        source = urlsplit(url)
        host = source.hostname or ""
    except ValueError:
        return "", ""
    parts = source.path.strip("/").split("/")
    identifier = ""
    if host in {"youtu.be", "www.youtu.be"} and len(parts) == 1:
        identifier = parts[0]
    elif host in YOUTUBE_HOSTS:
        if parts == ["watch"]:
            identifier = parse_qs(source.query).get("v", [""])[0]
        elif len(parts) == 2 and parts[0] in {"shorts", "live", "embed"}:
            identifier = parts[1]
    cover = f"https://i.ytimg.com/vi/{identifier}/mqdefault.jpg" if re.fullmatch(r"[a-zA-Z0-9_-]{11}", identifier) else ""
    return host, cover


def chosen_exam(material):
    return f"{material['exam_type']}:{material['subject']}" if material.get("exam_type") and material.get("subject") else ""


def material_payload(form, recipients, exam_key):
    try:
        revision = int(form["revision"] or 0)
        number = int(form["task_number"] or 0)
        student_ids = [int(student) for student in recipients]
        if not 0 <= revision < 2**63 or any(not 0 < student < 2**63 for student in student_ids):
            raise ValueError
    except ValueError as error:
        raise backend.BackendError(400, "Проверьте номер задания и список учеников.") from error
    if exam_key and exam_key not in EXAM_OPTIONS or not 0 <= number <= EXAM_OPTIONS.get(exam_key, {}).get("total", 0):
        raise backend.BackendError(400, "Выберите экзамен и номер задания из списка.")
    exam, _, subject = exam_key.partition(":")
    return {**form, "revision": revision, "student_ids": student_ids,
            "exam_type": exam, "subject": subject, "task_number": number}


def material_form(request, token, base_path, context, video_id):
    api_path = f"{base_path}/{video_id}" if video_id else base_path
    existing = backend.get_json(api_path, token) if video_id else {}
    is_file = bool(existing.get("file_name")) if video_id else request.GET.get("kind") == "file"
    form, recipients, exam_key = existing, [str(student) for student in existing.get("student_ids", [])], chosen_exam(existing)
    status = 200
    if request.method == "POST":
        form = {name: request.POST.get(name, "") for name in ("title", "description", "url", "revision", "task_number")}
        if is_file:
            form["url"] = ""
        form["file_name"] = existing.get("file_name", "")
        recipients = request.POST.getlist("student")
        exam_key = request.POST.get("exam", "")
        try:
            payload = material_payload({key: value for key, value in form.items() if key != "file_name"}, recipients, exam_key)
            if is_file and not video_id:
                file = request.FILES.get("file")
                if not file:
                    raise backend.BackendError(400, "Выберите PDF, DOCX или PPTX.")
                if file.size > FILE_LIMIT:
                    raise backend.BackendError(413, "Документ должен быть не больше 10 МиБ.")
                backend.post_private_file(base_path + "/upload", token, "metadata", json.dumps(payload), file.name, file.read())
            else:
                backend.get_json(api_path, token, "PUT" if video_id else "POST", payload)
        except backend.BackendError as error:
            if error.status not in (400, 409, 413, 415, 422, 429, 503):
                raise
            context["error"] = error.message
            status = error.status
        else:
            return redirect("teacher-knowledge")

    selected = set(recipients)
    students = backend.get_teacher_students(status="active", token=token)["students"]
    for student in students:
        student["selected"] = str(student["id"]) in selected
    context.update({
        "video": form, "students": students, "is_file": is_file, "exam_key": exam_key,
        "exam_options": EXAM_OPTIONS, "numbers": range(1, 28),
    })
    return status


@require_http_methods(["GET", "POST"])
def knowledge(request, role, video_id=None, adding=False):
    token = request.COOKIES.get("go_session", "")
    teacher = role == "teacher"
    base_path = f"/api/v1/{role}/knowledge/materials"
    is_form = teacher and (adding or video_id is not None)
    if request.method == "POST" and not is_form:
        return request_error(backend.BackendError(405, "Здесь можно только просматривать материалы."))

    context = {
        "page_title": "База знаний", "active_page": "knowledge", "teacher": teacher,
        "cabinet_template": f"{role}_base.html", "list_route": f"{role}-knowledge",
        "video_id": video_id, "is_form": is_form,
    }
    status = 200
    try:
        profile = backend.get_json("/api/v1/me", token)
        if profile["role"] != role:
            raise backend.BackendError(403, "Этот раздел недоступен для вашей роли.")
        context["profile"] = profile
        if is_form:
            result = material_form(request, token, base_path, context, video_id)
            if not isinstance(result, int):
                return result
            status = result
        else:
            before = request.GET.get("before", "")
            if before and (len(before) > 19 or not before.isascii() or not before.isdecimal()):
                raise backend.BackendError(400, "Некорректная страница базы знаний.")
            materials = backend.get_json(f"{base_path}?limit={PAGE_SIZE + 1}" + (f"&before_id={before}" if before else ""), token)
            context["materials"] = materials[:PAGE_SIZE]
            context["before"] = before
            if len(materials) > PAGE_SIZE:
                context["next_before"] = materials[PAGE_SIZE - 1]["id"]
            for item in context["materials"]:
                item["exam_label"] = EXAM_OPTIONS.get(chosen_exam(item), {}).get("label", "")
                if item.get("file_name"):
                    item["file_type"] = item["file_name"].rsplit(".", 1)[-1].upper()
                    item["cover"] = f"{base_path}/{item['id']}/preview"
                    item["href"] = f"{base_path}/{item['id']}/download"
                else:
                    item["host"], item["cover"] = youtube_cover(item["url"])
                    item["href"] = item["url"]
    except backend.BackendError as error:
        return request_error(error)

    response = render(request, "knowledge.html", context, status=status)
    response["Cache-Control"] = "no-store"
    return response
