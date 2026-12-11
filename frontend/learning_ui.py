"""HTTP calls from Django forms to the existing Go learning API."""

import json
import re
from datetime import datetime, timedelta, timezone
from urllib.parse import urlencode
from uuid import UUID, uuid4

from django.http import Http404, HttpResponse, JsonResponse
from django.shortcuts import redirect, render
from django.urls import reverse
from django.utils.dateparse import parse_datetime
from django.views.decorators.http import require_GET, require_POST

from django.utils.timezone import get_current_timezone
import backend_client as backend

PHOTO_NAME = re.compile(r"[a-f0-9]{64}\.(?:jpg|png)")


def form_deadline(value):
    if not value:
        return None
    return datetime.strptime(value, "%Y-%m-%dT%H:%M").replace(tzinfo=get_current_timezone()).isoformat()


def answer_photo_urls(attempt, item, data):
    photos = (data or {}).get("photos")
    if not isinstance(photos, list):
        return []
    return [
        reverse("attempt-photo", args=[attempt, item, name])
        for name in photos if isinstance(name, str) and PHOTO_NAME.fullmatch(name)
    ]


@require_POST
def save_worksheet(request):
    try:
        payload = json.loads(request.body)
        worksheet_id = payload.pop("worksheet_id", 0)
        if type(worksheet_id) is not int or not 0 <= worksheet_id < 2**63:
            raise ValueError
    except (ValueError, TypeError, AttributeError):
        return JsonResponse({"error": "Некорректный черновик."}, status=400)
    path = "/api/v1/teacher/worksheets"
    path += f"/{worksheet_id}/draft" if worksheet_id else "/draft"
    return go_json_response(lambda: backend.get_json(
        path, request.COOKIES.get("go_session", ""),
        "PUT" if worksheet_id else "POST", payload,
    ))


def builder_assignment_context(request, token):
    worksheet_id = request.GET.get("worksheet", "")
    if not worksheet_id.isascii() or not worksheet_id.isdecimal() or len(worksheet_id) > 19:
        return {}
    worksheet = backend.get_json(f"/api/v1/teacher/worksheets/{worksheet_id}", token)
    students = backend.get_teacher_students(status="active", token=token)["students"]
    groups = backend.get_teacher_groups(status="active", token=token)["groups"]
    return {"worksheet": worksheet, "students": students, "groups": groups, "distribution": str(uuid4())}


def request_error(error):
    if error.status == 401:
        return redirect("/login/")
    return HttpResponse(error.message, status=error.status, content_type="text/plain; charset=utf-8")


@require_POST
def create_invitation(request):
    try:
        invitation = backend.get_json(
            "/api/v1/teacher/invitations", request.COOKIES.get("go_session", ""), "POST",
            {"expires_at": (datetime.now(timezone.utc) + timedelta(days=7)).isoformat()},
        )
    except backend.BackendError as error:
        return request_error(error)
    response = render(request, "teacher_invitation.html", {
        "page_title": "Приглашение ученика", "active_page": "students",
        "invitation_code": invitation["token"],
    })
    response["Cache-Control"] = "no-store"
    return response


@require_POST
def accept_invitation(request):
    code = request.POST.get("token", "").strip()
    if not re.fullmatch(r"[a-f0-9]{64}", code):
        return request_error(backend.BackendError(400, "Проверьте код приглашения."))
    try:
        backend.get_json("/api/v1/invitations/accept", request.COOKIES.get("go_session", ""), "POST", {"token": code})
    except backend.BackendError as error:
        return request_error(error)
    return redirect("/student/assignments/")


@require_POST
def assign_worksheet(request):
    token = request.COOKIES.get("go_session", "")
    recipient = request.POST.get("recipient", "")
    kind, _, target = recipient.partition(":")
    if not recipient:
        kind, target = "student", request.POST.get("student_id", "")
    mode = request.POST.get("feedback_mode", "teacher_review")
    try:
        worksheet_id = int(request.POST.get("worksheet_id", ""))
        target_id = int(target)
        distribution = str(UUID(request.POST.get("distribution", "")))
        if kind not in ("student", "group") or not 0 < target_id < 2**63 or not 0 < worksheet_id < 2**63:
            raise ValueError
    except ValueError:
        return request_error(backend.BackendError(400, "Выберите вариант и получателя."))
    if mode not in ("teacher_review", "immediate"):
        return request_error(backend.BackendError(400, "Выберите режим проверки."))
    try:
        due_at = form_deadline(request.POST.get("due_at", ""))
    except ValueError:
        return request_error(backend.BackendError(400, "Укажите дату и время сдачи."))
    path = "/api/v1/teacher/assignments"
    if kind == "group":
        path += "/group"
    payload = {
        "worksheet_id": worksheet_id, f"{kind}_id": target_id,
        "distribution": distribution, "feedback_mode": mode,
    }
    if due_at:
        payload["due_at"] = due_at
    try:
        assignment = backend.get_json(path, token, "POST", payload)
    except backend.BackendError as error:
        return request_error(error)
    if kind == "group":
        if not assignment:
            return redirect("teacher-assignments")
        assignment = assignment[0]
    return redirect(f"/teacher/assignments/?assignment={assignment['id']}&tab=deliveries&issued=1")


def homework_navigation(params):
    query = {}
    if params.get("sort") in {"deadline","deadline_desc","oldest","newest"}: query["sort"]=params["sort"]
    if params.get("q", "").strip():
        query["q"] = params["q"].strip()[:160]
    tab = params.get("tab")
    if tab in {"active", "deliveries", "completed", "drafts", "review", "reviewed", "pending", "lesson"}:
        query["tab"] = tab
    for name in ("student", "before_id"):
        value = params.get(name, "")
        if not value:
            continue
        if not re.fullmatch(r"[1-9][0-9]{0,18}", value) or int(value) >= 2**63:
            raise backend.BackendError(400, "Некорректный фильтр или страница работ.")
        query[name] = value
    return query


@require_POST
def manage_assignment(request, assignment):
    try:
        navigation = homework_navigation(request.GET)
    except backend.BackendError as error:
        return request_error(error)
    action = request.POST.get("action")
    if action == "deadline":
        try:
            payload = {"due_at": form_deadline(request.POST.get("due_at", ""))}
        except ValueError:
            return request_error(backend.BackendError(400, "Укажите дату и время сдачи."))
    elif action == "withdraw":
        action, payload = "status", {"status": "cancelled"}
    elif action == "remind":
        try:
            backend.get_json(f"/api/v1/assignments/{assignment}/remind",
                             request.COOKIES.get("go_session", ""), "POST",
                             {"operation_id": request.POST.get("operation_id", "")})
        except backend.BackendError as error:
            return request_error(error)
        return redirect("/teacher/assignments/?" + urlencode({"assignment": assignment, "reminder": "sent", **navigation}))
    else:
        raise Http404("Действие не найдено.")
    try:
        backend.get_json(
            f"/api/v1/assignments/{assignment}/{action}", request.COOKIES.get("go_session", ""), "PUT", payload,
        )
    except backend.BackendError as error:
        return request_error(error)
    return redirect("/teacher/assignments/?" + urlencode({"assignment": assignment, **navigation}))


def teacher_homework_page(token, params):
    return backend.get_json("/api/v1/teacher/homework?" + urlencode(params), token)


def homework_count_label(count, forms):
    if 11 <= count % 100 <= 14:
        return forms[2]
    return forms[0] if count % 10 == 1 else forms[1] if 2 <= count % 10 <= 4 else forms[2]


def delivery_summary(recipients):
    """Only presentation: individual states and deadlines come from Go."""
    deadlines = {parse_datetime(row["due_at"]).astimezone(get_current_timezone()) if row.get("due_at") else None for row in recipients}
    deadline = next(iter(deadlines)) if len(deadlines) == 1 else None
    return {
        "submitted_count": sum(row.get("attempt_status") in ("submitted", "reviewed") for row in recipients),
        "overdue_count": sum(bool(row.get("deadline_passed")) and row.get("status") == "active"
                             and row.get("attempt_status") not in ("submitted", "reviewed") for row in recipients),
        "task_count": max(((row.get("progress") or {}).get("total", 0) for row in recipients), default=0),
        "recipient_count": len(recipients),
        "recipient_label": homework_count_label(len(recipients), ("ученик", "ученика", "учеников")),
        "deadline_mixed": len(deadlines) > 1,
        "local_deadline": deadline.strftime("%d.%m.%Y, %H:%M") if deadline else "",
    }


def homework_timeline(assignment, attempts):
    events = []
    for attempt in attempts:
        for field, label, icon, tone in (
            ("started_at", "Начата попытка", "check", "green"),
            ("submitted_at", "Работа сдана", "file", "gold"),
            ("result_published_at", "Результат опубликован", "check", "green"),
        ):
            if attempt.get(field):
                events.append((parse_datetime(attempt[field]), label, icon, tone, attempt["attempt_no"]))
    if assignment.get("display_state") == "overdue":
        events.append((parse_datetime(assignment["due_at"]), "Срок сдачи истёк", "clock", "rose", None))
    return [
        {"label": label, "icon": icon, "tone": tone, "attempt_no": number,
         "time": stamp.astimezone(get_current_timezone()).strftime("%d.%m.%Y, %H:%M")}
        for stamp, label, icon, tone, number in sorted(events, key=lambda event: event[0])
    ]


def homework_row_presentation(row):
    status = row.get("status")
    attempt = row.get("attempt_status")
    row["display_state"] = (
        "cancelled" if status == "cancelled" else
        "submitted" if attempt in {"submitted", "reviewed"} else
        "closed" if status == "closed" else
        "overdue" if row["deadline_passed"] and status == "active" else "active"
    )
    progress = row.get("progress")
    if progress and progress["total"]:
        row["progress_percent"] = round(100 * progress["saved"] / progress["total"])


def assignment_list(request, role, review_mode=False):
    from work_lists import queue_batches
    token = request.COOKIES.get("go_session", "")
    progress = None
    recipients = []
    teacher_homework = role == "teacher" and not review_mode
    section = request.GET.get("section", "recipients") if teacher_homework else "recipients"
    if section not in {"recipients", "tasks", "history"}:
        section = "recipients"
    variant_tasks = []
    base = request.path if review_mode else f"/{role}/assignments/"
    selected_id = request.GET.get("assignment", "")
    queue_mode = review_mode
    next_before, homework_total = None, None
    try:
        navigation = homework_navigation(request.GET)
        permitted_tabs = (
            {"deliveries", "active", "completed", "drafts"} if teacher_homework else
            {"review", "reviewed", "lesson"} if review_mode else {"active", "pending", "completed"}
        )
        tab = navigation.get("tab", "")
        if tab not in permitted_tabs:
            navigation.pop("tab", None)
            tab = "deliveries" if teacher_homework else "review" if review_mode else "active"
        if navigation.get("sort") in {"oldest", "newest"} and tab not in {"review", "reviewed"}:
            navigation.pop("sort")
        filter_student = navigation.get("student", "")
        before = navigation.pop("before_id", "")
        if teacher_homework or queue_mode or (role == "student" and not before and not selected_id):
            navigation["tab"] = tab
        list_params = {"limit": 20 if teacher_homework or queue_mode else 21}
        if teacher_homework or queue_mode or (role == "student" and "tab" in navigation):
            list_params["tab"] = tab
            if filter_student:
                list_params["student_id"] = filter_student
        if navigation.get("sort") and tab!="drafts": list_params["sort"]=navigation["sort"]
        if teacher_homework and navigation.get("q"):
            list_params["q"] = navigation["q"]
        if before:
            list_params["before_id"] = before
        profile = backend.get_json("/api/v1/me", token)
        if profile["role"] != role:
            raise backend.BackendError(403, "Этот раздел недоступен для вашей роли.")
        if teacher_homework and tab == "drafts":
            variants = backend.get_json("/api/v1/teacher/worksheets?" + urlencode({"limit": 21, "status": "draft", "before_id": before or 0, **({"q": navigation["q"]} if navigation.get("q") else {})}), token)
            draft_rows = variants["worksheets"]
            assignments, homework_total = [], None
            if len(draft_rows) > 20:
                draft_rows = draft_rows[:20]
                next_before = draft_rows[-1]["id"]
        elif teacher_homework or queue_mode:
            page = teacher_homework_page(token, list_params)
            assignments, homework_total = page["rows"], page["total"]
            next_before = page.get("next_before_id")
        else:
            assignments = backend.get_json(f"/api/v1/{role}/assignments?" + urlencode(list_params), token)
            if len(assignments) > 20:
                assignments = assignments[:20]
                next_before = assignments[-1]["id"]
        students = {}
        if role == "teacher" and tab != "drafts":
            students = {s["id"]: s for s in backend.get_teacher_students(token=token)["students"]}
        selected = next((a for a in assignments if str(a["id"]) == selected_id), None)
        if not queue_mode and selected is None and re.fullmatch(r"[1-9][0-9]{0,18}", selected_id):
            selected = backend.get_json(f"/api/v1/assignments/{selected_id}", token)
        if selected:
            recipients = [selected]
            if teacher_homework and selected.get("distribution_id"):
                page = teacher_homework_page(token, {"distribution_id": selected["distribution_id"]})
                recipients = page["rows"]
                selected = next((row for row in recipients if str(row["id"]) == selected_id), None)
                if selected is None:
                    raise backend.BackendError(404, "Назначение недоступно.")
        if selected and section == "tasks" and selected.get("worksheet_id"):
            path = f"/api/v1/teacher/worksheets/{selected['worksheet_id']}/draft?view=editor"
            variant_tasks = backend.get_json(path, token)["tasks"]
        attempts = backend.get_json(f"/api/v1/assignments/{selected['id']}/attempts", token) if selected and section != "tasks" else []
        if selected and not review_mode and attempts:
            if "progress" in selected and role != "student":
                progress = selected["progress"]
            else:
                progress = saved_attempt_progress(attempts, token)
    except backend.BackendError as error:
        return request_error(error)
    page_navigation = {**navigation, "before_id": before} if before else navigation
    rows = [*assignments, *recipients]
    now = datetime.now(timezone.utc)
    for assignment in rows:
        assignment["student"] = students.get(assignment["student_id"]) or {"name": assignment.get("student_name", "Ученик")}
        if teacher_homework and assignment.get("can_remind"):
            assignment["reminder_operation_id"] = str(uuid4())
        due_at = assignment.get("due_at")
        deadline = parse_datetime(due_at).astimezone(get_current_timezone()) if due_at else None
        if deadline:
            assignment["deadline_date"] = deadline
            assignment["local_deadline"] = deadline.strftime("%d.%m.%Y, %H:%M")
            assignment["deadline_input"] = deadline.strftime("%Y-%m-%dT%H:%M")
        submitted = assignment.get("submitted_at")
        if submitted:
            assignment["submitted_local"] = parse_datetime(submitted).astimezone(get_current_timezone())
            assignment["local_submitted"] = assignment["submitted_local"].strftime("%d.%m.%Y, %H:%M")
            age = max(0, int((now - assignment["submitted_local"]).total_seconds() // 3600))
            assignment["wait_label"] = "менее часа" if not age else f"{age} ч" if age < 24 else f"{age // 24} дн."
        if assignment.get("result_published_at"):
            date = parse_datetime(assignment["result_published_at"]).astimezone(get_current_timezone())
            assignment["local_published"] = date.strftime("%d.%m.%Y, %H:%M")
        assignment["deadline_passed"] = bool(deadline and deadline < now)
        assignment["open_url"] = base + "?" + urlencode({"assignment": assignment["id"], **page_navigation})
        if teacher_homework:
            homework_row_presentation(assignment)
    deliveries = {}
    if teacher_homework and tab == "deliveries":
        for a in assignments:
            delivery = deliveries.setdefault(a["distribution_id"], {"title": a["worksheet_title"], "recipients": [], "primary": a})
            delivery["recipients"].append(a)
            if a is selected:
                delivery["primary"] = a
    for delivery in deliveries.values():
        delivery.update(delivery_summary(delivery["recipients"]))
        delivery["primary"] = next(
            (row for row in delivery["recipients"] if str(row["student_id"]) == filter_student),
            next((row for row in delivery["recipients"] if row["display_state"] == "overdue"), delivery["primary"]),
        )
    homework_metrics = []
    if teacher_homework and not selected:
        # Count each list using the same scope as its destination tab.
        for key, label, icon, tone in (
            ("deliveries", "всего работ", "clipboard", "gold"), ("active", "активные", "play", "green"),
            ("completed", "завершённые", "check", "green"), ("drafts", "черновики", "clock", "amber"),
        ):
            target = {"tab": key}
            if navigation.get("q"):
                target["q"] = navigation["q"]
            if filter_student and key != "drafts":
                target["student"] = filter_student
            try:
                if key == "drafts":
                    if tab == "drafts":
                        worksheet_page = variants
                    else:
                        draft_filters = {"limit": 1, "status": "draft"}
                        if navigation.get("q"):
                            draft_filters["q"] = navigation["q"]
                        worksheet_page = backend.get_json("/api/v1/teacher/worksheets?" + urlencode(draft_filters), token)
                    count = worksheet_page.get("total") if navigation.get("q") else worksheet_page["counts"]["draft"]
                elif key == tab:
                    count = homework_total
                else:
                    filters = {"tab": key, "limit": 1}
                    if navigation.get("q"):
                        filters["q"] = navigation["q"]
                    if filter_student:
                        filters["student_id"] = filter_student
                    count = teacher_homework_page(token, filters)["total"]
            except (backend.BackendError, KeyError):
                count = None
            if key == "drafts" and count is not None:
                label = homework_count_label(count, ("черновик", "черновика", "черновиков"))
            homework_metrics.append((label, count, icon, tone, "?" + urlencode(target), key == tab, key))
    title = "Проверка работ" if review_mode else "Домашние работы"
    if review_mode:
        attempts = [attempt for attempt in attempts if attempt["status"] != "draft"]
    latest_attempt = None
    timeline = []
    if selected:
        latest_attempt = max(attempts, key=lambda attempt: attempt["attempt_no"], default=None)
        timeline = homework_timeline(selected, attempts) if teacher_homework else []
        for attempt in attempts:
            if attempt.get("result_published_by") and role == "teacher" and attempt["result_published_by"] == profile.get("id"):
                attempt["published_by_name"] = profile.get("name") or "Вы"
            stamp = attempt.get("result_published_at") or attempt.get("submitted_at") or attempt.get("started_at")
            if stamp:
                date = parse_datetime(stamp).astimezone(get_current_timezone())
                attempt["local_event_time"] = date.strftime("%d.%m.%Y, %H:%M")
    selected_delivery = delivery_summary(recipients)
    if teacher_homework and selected and selected.get("worksheet_id") and section != "tasks" and not selected_delivery["task_count"]:
        try:
            worksheet = backend.get_json(f"/api/v1/teacher/worksheets/{selected['worksheet_id']}", token)
            selected_delivery["task_count"] = len(worksheet["items"])
        except backend.BackendError:
            pass
    selected_delivery["task_label"] = homework_count_label(
        len(variant_tasks) if section == "tasks" else selected_delivery["task_count"],
        ("задание", "задания", "заданий"),
    )
    response = render(request, "live_assignments.html", {
        "profile": profile, "live": True, "base_template": f"{role}_base.html",
        "workspace_home": f"/{role}/", "workspace_role": "Преподаватель" if role == "teacher" else "Ученик",
        "page_title": title, "active_page": "reviews" if review_mode else "assignments",
        "review_batches": queue_batches(assignments, ordered=navigation.get("sort") in {"oldest","newest"}) if review_mode else [],
        "assignments": assignments, "selected": selected, "attempts": attempts,
        "progress": progress, "teacher_homework": teacher_homework, "homework_tab": tab,"homework_sort":navigation.get("sort",""),
        "deliveries": deliveries.values(), "homework_total": homework_total,
        "homework_search": navigation.get("q", ""), "filter_student_id": filter_student,
        "filter_student": students.get(int(filter_student)) if filter_student else None,
        "clear_homework_search": "?" + urlencode({k: v for k, v in navigation.items() if k != "q"}),
        "homework_query": urlencode(page_navigation), "before_id": before,
        "first_page": base + ("?" + urlencode(navigation) if navigation else "") if before else "",
        "next_page": base + "?" + urlencode({**navigation, "before_id": next_before}) if next_before else "",
        "is_teacher": role == "teacher", "review_mode": review_mode,
        "queue_mode": queue_mode, "students": students.values(), "recipients": recipients,
        "selected_delivery": selected_delivery,
        "reminder_sent": teacher_homework and request.GET.get("reminder") == "sent",
        "assignment_issued": teacher_homework and request.GET.get("issued") == "1",
        "assignment_section": section, "variant_tasks": variant_tasks,
        "homework_metrics": homework_metrics,
        "latest_attempt": latest_attempt, "homework_timeline": timeline,
        "draft_rows": draft_rows if teacher_homework and tab == "drafts" else [],
        "list_url": base + ("?" + urlencode(page_navigation) if page_navigation else ""),
        "progress_positions": range(1, progress["total"] + 1) if progress else [],
        "can_start": selected and selected["status"] == "active" and role == "student"
        and (any(a["status"] == "draft" for a in attempts) or len(attempts) < selected.get("max_attempts", 1)),
    })
    response["Cache-Control"] = "no-store"
    return response


def saved_attempt_progress(attempts, token):
    if not attempts:
        return None
    latest = max(attempts, key=lambda attempt: attempt["attempt_no"])
    answers = backend.get_json(f"/api/v1/attempts/{latest['id']}/answers", token)
    if not answers:
        return None
    filled = [answer for answer in answers if (
        answer["live_state"] != -1 if "live_state" in answer else bool(answer.get("answer_text") or answer.get("answer_data"))
    )]
    progress = {"total": len(answers), "saved": len(filled)}
    if all("position" in answer for answer in answers):
        progress["positions"] = [answer["position"] for answer in filled]
    return progress


@require_GET
def teacher_assignment_progress(request, assignment):
    token = request.COOKIES.get("go_session", "")
    try:
        profile = backend.get_json("/api/v1/me", token)
        if profile["role"] != "teacher":
            raise backend.BackendError(403, "Требуется роль преподавателя.")
        attempts = backend.get_json(f"/api/v1/assignments/{assignment}/attempts", token)
        progress = saved_attempt_progress(attempts, token)
    except backend.BackendError as error:
        return JsonResponse({"error": error.message}, status=error.status)
    response = JsonResponse({"progress": progress})
    response["Cache-Control"] = "no-store"
    return response


def issue_variant(item):
    date = parse_datetime(item.get("published_at") or item.get("updated_at") or "")
    when = date.astimezone(get_current_timezone()).strftime("%d.%m.%Y") if date else ""
    subject = {"math": "Математика", "informatics": "Информатика"}.get(item.get("subject"), item.get("subject"))
    return {"id": item["id"], "title": item["title"], "task_count": item.get("task_count"),
            "caption": " · ".join(filter(None, (item["title"], subject, when)))}


@require_GET
def teacher_assignments(request):
    if request.GET.get("new") == "1":
        token = request.COOKIES.get("go_session", "")
        try:
            profile = backend.get_json("/api/v1/me", token)
            if profile["role"] != "teacher":
                raise backend.BackendError(403, "Требуется роль преподавателя.")
            if request.GET.get("picker") == "variants":
                q = request.GET.get("q","").strip()[:160]
                page = backend.get_json("/api/v1/teacher/worksheets?" + urlencode({"status":"published", "limit":100, "q":q}), token)
                response = JsonResponse({"worksheets": [issue_variant(item) for item in page["worksheets"]], "total": page.get("total", len(page["worksheets"]))})
                response["Cache-Control"] = "no-store"
                return response
            context = builder_assignment_context(request, token)
            variants = backend.get_json("/api/v1/teacher/worksheets?status=published&limit=100", token)["worksheets"]
            if "worksheet" in context and context["worksheet"]["status"] != "published":
                raise backend.BackendError(409, "Сначала опубликуйте вариант.")
            if "worksheet" in context and all(item["id"] != context["worksheet"]["id"] for item in variants):
                worksheet = context["worksheet"]
                variants = [{**worksheet, "task_count": len(worksheet.get("items", []))}, *variants]
            if "students" not in context:
                context.update(students=backend.get_teacher_students(status="active", token=token)["students"],
                               groups=backend.get_teacher_groups(status="active", token=token)["groups"],
                               distribution=str(uuid4()))
            variants = [issue_variant(item) for item in variants]
            requested_recipient = request.GET.get("recipient", "")
            for kind, recipients in (("student", context["students"]), ("group", context["groups"])):
                if any(f"{kind}:{recipient['id']}" == requested_recipient for recipient in recipients):
                    context["initial_recipient"] = requested_recipient
        except backend.BackendError as error:
            return request_error(error)
        response = render(request, "homework_new.html", {
            "profile": profile, "page_title": "Новая домашняя работа", "active_page": "assignments",
            "variants": variants, **context,
        })
        response["Cache-Control"] = "no-store"
        return response
    return assignment_list(request, "teacher", review_mode=request.GET.get("tab") in {"review", "reviewed", "lesson"})


@require_GET
def student_assignments(request):
    return assignment_list(request, "student")


@require_POST
def start_attempt(request, assignment):
    try:
        result = backend.get_json(
            f"/api/v1/assignments/{assignment}/start", request.COOKIES.get("go_session", ""), "POST",
        )
    except backend.BackendError as error:
        return request_error(error)
    return redirect(f"/solve/?attempt={result['id']}")


def go_json_response(call):
    try:
        return JsonResponse(call())
    except backend.BackendError as error:
        return JsonResponse({"error": error.message}, status=error.status)


@require_POST
def save_answer(request, attempt, item):
    try:
        payload = json.loads(request.body)
        text, revision = payload["text"], payload["expected_revision"]
        if not isinstance(text, str) or type(revision) is not int or revision < 0:
            raise ValueError
    except (KeyError, TypeError, ValueError):
        return JsonResponse({"error": "Некорректный ответ."}, status=400)
    token = request.COOKIES.get("go_session", "")
    path = f"/api/v1/attempts/{attempt}/answers"

    def save():
        answers = backend.get_json(path, token)
        saved_answer = next((a for a in answers if a["worksheet_item_id"] == item), None)
        if saved_answer is None:
            raise backend.BackendError(404, "Ответ не найден.")
        return backend.get_json(f"{path}/{item}", token, "PUT", {
            "text": text, "data": saved_answer.get("answer_data"), "expected_revision": revision,
        })

    return go_json_response(save)


@require_POST
def upload_answer_photo(request, attempt, item):
    revision = request.GET.get("expected_revision", "")
    if not re.fullmatch(r"[0-9]{1,10}", revision) or int(revision) > 2147483647:
        return JsonResponse({"error": "Обновите страницу, чтобы получить текущую версию ответа."}, status=400)
    limit = 8 * 1024 * 1024
    content = request.read(limit + 1)
    if len(content) > limit:
        return JsonResponse({"error": "Фото должно быть не больше 8 МиБ."}, status=413)
    path = f"/api/v1/attempts/{attempt}/answers/{item}/photos?expected_revision={revision}"
    return go_json_response(lambda: backend.post_private_photo(path, request.COOKIES.get("go_session", ""), content))


@require_POST
def submit_attempt(request, attempt):
    return go_json_response(lambda: backend.get_json(
        f"/api/v1/attempts/{attempt}/submit", request.COOKIES.get("go_session", ""), "POST",
    ))
