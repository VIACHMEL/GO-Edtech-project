"""Month and week views backed by the Go lesson and assignment APIs."""

from datetime import date, datetime, timedelta
import calendar
from urllib.parse import urlencode

from django import forms
from django.http import HttpResponseNotAllowed, JsonResponse
from django.shortcuts import redirect
from django.urls import reverse
from django.utils import timezone
from django.utils.dateparse import parse_datetime
from django.views.decorators.http import require_http_methods

from django.utils.timezone import get_current_timezone
import backend_client as backend
from learning_ui import request_error
from reviews_ui import render_private


WEEKDAYS = ("Понедельник", "Вторник", "Среда", "Четверг", "Пятница", "Суббота", "Воскресенье")
MONTHS = ("Январь", "Февраль", "Март", "Апрель", "Май", "Июнь", "Июль", "Август", "Сентябрь", "Октябрь", "Ноябрь", "Декабрь")
SHORT_DAYS = ("Пн", "Вт", "Ср", "Чт", "Пт", "Сб", "Вс")
ASSIGNMENT_LIMIT = 100
LESSONS_API = "/api/v1/teacher/lessons"


class LessonForm(forms.Form):
    title = forms.CharField(
        label="Название", max_length=120, required=False,
        widget=forms.TextInput(attrs={"class": "text-input"}),
        error_messages={"required": "Введите название.", "max_length": "Допустимо до 120 символов."},
    )
    recipient = forms.RegexField(
        regex=r"\A(?:student|group):[1-9][0-9]{0,18}\Z",
        label="Ученик или группа", widget=forms.Select(attrs={"class": "text-input"}),
        error_messages={"required": "Выберите получателя.", "invalid": "Укажите корректного получателя."},
    )
    start_at = forms.DateTimeField(
        label="Начало",
        widget=forms.DateTimeInput(attrs={"type": "datetime-local", "class": "text-input", "step": "any"}),
        error_messages={"required": "Укажите начало.", "invalid": "Укажите корректное время начала."},
    )
    end_at = forms.DateTimeField(
        label="Окончание", required=False,
        widget=forms.DateTimeInput(attrs={"type": "datetime-local", "class": "text-input", "step": "any"}),
        error_messages={"required": "Укажите окончание.", "invalid": "Укажите корректное время окончания."},
    )
    expected_revision = forms.IntegerField(min_value=1, max_value=2**63 - 1, widget=forms.HiddenInput)

    def __init__(self, *, students, groups, lesson=None, day=None, **kwargs):
        initial = lesson_form_initial(lesson) if lesson else (
            {"start_at": f"{day.isoformat()}T16:00", "end_at": f"{day.isoformat()}T17:00"} if day else None)
        super().__init__(initial=initial, **kwargs)
        self.recipient_details = {
            f"{kind}:{item['id']}": {"name": item["name"], "exam": item.get("exam_type") or ""}
            for kind, entries in (("student", students), ("group", groups)) for item in entries
        }
        student_choices = [(f"student:{item['id']}", item["name"]) for item in students]
        group_choices = [(f"group:{item['id']}", item["name"]) for item in groups]
        choices = [("", "Выберите получателя")]
        if student_choices:
            choices.append(("Ученики", student_choices))
        if group_choices:
            choices.append(("Группы", group_choices))
        if lesson:
            original = self.initial["recipient"]
            if all(value != original for value, _ in student_choices + group_choices):
                choices.append((original, f"{lesson['recipient_name']} · прежний получатель"))
        else:
            del self.fields["expected_revision"]
        # Go checks the current revision and recipient against the same database transaction.
        self.fields["recipient"].widget.choices = choices

    def clean(self):
        cleaned = super().clean()
        start = cleaned.get("start_at")
        end = cleaned.get("end_at")
        if start and not end and "end_at" not in self.errors:
            end = cleaned["end_at"] = start + timedelta(hours=1)
        recipient = cleaned.get("recipient")
        if recipient and not cleaned.get("title"):
            kind = "Групповое занятие" if recipient.startswith("group:") else "Индивидуальное занятие"
            details = self.recipient_details.get(recipient, {})
            exam = {"oge": "ОГЭ", "ege": "ЕГЭ"}.get(details.get("exam"))
            cleaned["title"] = " · ".join(filter(None, (details.get("name"), kind, exam)))[:120]
        if start and end and end <= start:
            self.add_error("end_at", "Окончание должно быть позже начала.")
        return cleaned

    def payload(self):
        data = self.cleaned_data
        kind, recipient_id = data["recipient"].split(":")
        return {
            "title": data["title"], f"{kind}_id": int(recipient_id),
            "start_at": data["start_at"].astimezone(get_current_timezone()).isoformat(),
            "end_at": data["end_at"].astimezone(get_current_timezone()).isoformat(),
        } | ({"expected_revision": data["expected_revision"]} if "expected_revision" in data else {})


def calendar_week(value, today):
    selected = date.fromisoformat(value) if value else today
    monday = selected - timedelta(days=selected.weekday())
    return (
        monday - timedelta(days=7),
        [monday + timedelta(days=index) for index in range(7)],
        monday + timedelta(days=7),
    )


def calendar_url(role, week, **params):
    return f"/{role}/calendar/?" + urlencode({"week": week.isoformat(), **params})


def month_url(role, day, **params):
    return f"/{role}/calendar/?" + urlencode({"view": "month", "day": day.isoformat(), **params})


def lesson_form_initial(lesson):
    def local_input(key):
        value = parse_datetime(lesson[key]).astimezone(get_current_timezone()).replace(tzinfo=None)
        return value.isoformat() if value.second or value.microsecond else value.isoformat(timespec="minutes")

    recipient = f"group:{lesson['group_id']}" if lesson.get("group_id") else f"student:{lesson['student_id']}"
    return {
        "title": lesson["title"], "recipient": recipient, "expected_revision": lesson["revision"],
        "start_at": local_input("start_at"), "end_at": local_input("end_at"),
    }


def deadline_events(role, token, dates, students):
    api = f"/api/v1/{role}/assignments"
    assignments = backend.get_json(f"{api}?limit={ASSIGNMENT_LIMIT}", token)
    limited = len(assignments) == ASSIGNMENT_LIMIT and bool(
        backend.get_json(f"{api}?limit=1&before_id={assignments[-1]['id']}", token)
    )
    deadlines = []
    for work in assignments:
        if not work.get("due_at") or work["status"] != "active":
            continue
        deadline = parse_datetime(work["due_at"]).astimezone(get_current_timezone())
        if deadline.date() in dates:
            deadlines.append((deadline, work))
    if role == "teacher" and students is None and deadlines:
        students = backend.get_teacher_students(token=token)["students"]
    student_names = {student["id"]: student["name"] for student in students or []}
    return limited, [{
        "start": deadline, "time": deadline.strftime("%H:%M"), "title": work["worksheet_title"],
        "person": student_names.get(work["student_id"], "Ученик") if role == "teacher" else "",
        "url": f"/{role}/assignments/?" + urlencode({"assignment": work["id"]}),
    } for deadline, work in deadlines]


def mark_overlaps(events):
    # Half-open intervals: back-to-back lessons do not conflict. Deadlines are not lessons.
    active = []
    for lesson in sorted((e for e in events if "end" in e), key=lambda e: e["start"]):
        active = [e for e in active if e["end"] > lesson["start"]]
        for other in active:
            other["overlap"] = lesson["overlap"] = True
        active.append(lesson)


def lesson_events(role, token, monday, following):
    params={"from":monday.isoformat(),"to":following.isoformat()}
    # Legacy clients and this API default to Europe/Moscow if the parameter is omitted.
    if str(get_current_timezone())!="Europe/Moscow": params["timezone"]=str(get_current_timezone())
    query=urlencode(params)
    lessons = backend.get_json(f"/api/v1/{role}/lessons?{query}", token)
    events = []
    for lesson in lessons:
        start = parse_datetime(lesson["start_at"]).astimezone(get_current_timezone())
        end = parse_datetime(lesson["end_at"]).astimezone(get_current_timezone())
        events.append({
            "id": lesson["id"], "start": start, "end": end, "time": start.strftime("%H:%M"),
            "started_at": lesson.get("started_at"), "participants":lesson.get("participants") or [] if role=="teacher" else [],
            "recipient_key": f"group:{lesson['group_id']}" if lesson.get("group_id") else f"student:{lesson.get('student_id')}",
            "end_time": end.strftime("%H:%M" if start.date() == end.date() else "%d.%m %H:%M"),
            "title": lesson["title"], "person": lesson.get("recipient_name") or lesson.get("teacher_name"),
            "room_url": reverse(f"{role}-lesson-room", args=[lesson["id"]]),
            "individual": lesson.get("individual", bool(lesson.get("student_id"))),
            "url": calendar_url(role, monday, edit=lesson["id"]) + "#lesson-form" if role == "teacher" else "",
        })
    return events


@require_http_methods(["GET", "HEAD", "POST"])
def calendar_page(request, role):
    teacher = role == "teacher"
    writing = request.method == "POST"
    if writing and not teacher:
        return HttpResponseNotAllowed(["GET", "HEAD"])
    today = datetime.now(get_current_timezone()).date()
    month_mode = request.GET.get("view") == "month" or ("view" not in request.GET and "week" not in request.GET)
    try:
        previous, dates, following = calendar_week(request.GET.get("week", ""), today)
        if month_mode:
            selected = date.fromisoformat(request.GET["day"]) if request.GET.get("day") else today
            month = selected.replace(day=1)
            previous = (month - timedelta(days=1)).replace(day=1)
            following = (month + timedelta(days=32)).replace(day=1)
            dates = [month + timedelta(days=i) for i in range((following - month).days)]
            month_cells = [day for week in calendar.Calendar().monthdatescalendar(month.year, month.month) for day in week]
        else:
            selected = date.fromisoformat(request.GET["week"]) if request.GET.get("week") else today
            if request.GET.get("day"):
                focused = date.fromisoformat(request.GET["day"])
                if focused in dates:
                    selected = focused
            month_cells = []
    except (ValueError, OverflowError):
        return request_error(backend.BackendError(400, "Укажите корректную дату недели."))
    token = request.COOKIES.get("go_session", "")
    monday = dates[0]
    page_day = selected if month_mode else monday
    make_url = month_url if month_mode else calendar_url
    filter_kind = request.GET.get("kind", "")
    if filter_kind not in {"lesson", "deadline"}:
        filter_kind = ""
    kind_params = {"kind": filter_kind} if filter_kind else {}
    form = students = lesson = None
    edit_id = ""
    saved_status = 200
    has_recipients = False
    schedule_error = ""
    try:
        profile = backend.get_json("/api/v1/me", token)
        if profile["role"] != role:
            raise backend.BackendError(403, "Этот раздел недоступен для вашей роли.")
        if teacher and not writing and request.GET.get("availability"):
            try:
                begin = date.fromisoformat(request.GET["availability"])
                finish = date.fromisoformat(request.GET.get("until", request.GET["availability"])) + timedelta(days=1)
                if not 0 < (finish - begin).days <= 62: raise ValueError
            except (OverflowError, ValueError):
                return JsonResponse({"error": "Укажите период до 62 дней."}, status=400)
            if request.GET.get("slots") == "1":
                params = {name: request.GET.get(name, "") for name in ("open", "close", "gap", "minutes")}
                params.update({"from": begin.isoformat(), "to": finish.isoformat(), "timezone": str(get_current_timezone())})
                try:
                    result = backend.get_json("/api/v1/teacher/google-calendar/slots?" + urlencode(params), token)
                    response = JsonResponse(result)
                except backend.BackendError as error:
                    message = error.message if error.code in {"google_setup", "google_reconnect"} else (
                        "Не удалось проверить расписание. Повторите поиск или проверьте подключение Google Календаря.")
                    response = JsonResponse({"error": message}, status=error.status)
                response["Cache-Control"] = "no-store"
                return response
            busy = lesson_events(role, token, begin, finish)
            response = JsonResponse({"busy": [{"id": e["id"], "title": e["title"], "start": e["start"].strftime("%Y-%m-%dT%H:%M"),
                                               "end": e["end"].strftime("%Y-%m-%dT%H:%M")} for e in busy]})
            response["Cache-Control"] = "no-store"
            return response
        if teacher:
            edit_id = request.POST.get("lesson_id", "") if writing else request.GET.get("edit", "")
            if edit_id and (not edit_id.isascii() or not edit_id.isdecimal() or len(edit_id) > 19
                            or not 0 < int(edit_id) < 2**63):
                raise backend.BackendError(400, "Укажите корректный номер занятия.")
        if teacher and (writing or edit_id or request.GET.get("new") == "1"):
            path = f"{LESSONS_API}/{edit_id}" if edit_id else LESSONS_API
            lesson = backend.get_json(path, token) if edit_id else None
            students = backend.get_teacher_students(token=token)["students"]
            groups = backend.get_teacher_groups(status="active", token=token)["groups"]
            has_recipients = bool(students or groups or lesson)
            form = LessonForm(
                students=students, groups=groups, lesson=lesson, day=selected,
                data=request.POST if writing else None,
            )
            if not writing and lesson is None:
                slot = request.GET.get("slot", "")
                if len(slot) == 5:
                    try:
                        begin = datetime.strptime(selected.isoformat() + "T" + slot, "%Y-%m-%dT%H:%M")
                        minutes = min(1440, max(1, int(request.GET.get("minutes", "60"))))
                        form.initial.update(start_at=begin.isoformat(timespec="minutes"),
                                            end_at=(begin + timedelta(minutes=minutes)).isoformat(timespec="minutes"))
                    except (ValueError, OverflowError):
                        pass
                recipient = request.GET.get("recipient", "")
                if recipient and recipient in form.recipient_details:
                    form.initial["recipient"] = recipient
            if writing:
                with timezone.override(get_current_timezone()):
                    valid = form.is_valid()
                if valid:
                    try:
                        saved = backend.get_json(path, token, "PUT" if edit_id else "POST", form.payload())
                    except backend.BackendError as error:
                        if error.status not in (400, 404, 409, 503):
                            raise
                        form.add_error(None, error.message)
                        saved_status = error.status
                    else:
                        selected = parse_datetime(saved["start_at"]).astimezone(get_current_timezone()).date()
                        saved_week = selected - timedelta(days=selected.weekday())
                        options = {"google_sync": "pending"} if saved.get("google_sync_pending") else {}
                        redirect_url = (month_url(role, selected, **options) if month_mode else
                                        calendar_url(role, saved_week, **options, **({"day": selected.isoformat()} if selected != saved_week else {})))
                        response = redirect(redirect_url + f"#lesson-{saved['id']}")
                        response["Cache-Control"] = "no-store"
                        return response
                else:
                    saved_status = 400
        limited, events = deadline_events(role, token, dates, students)
        try:
            events.extend(lesson_events(role, token, monday, following))
        except backend.BackendError as error:
            if error.status != 503:
                raise
            schedule_error = "Не удалось загрузить занятия. Обновите страницу."
    except backend.BackendError as error:
        return request_error(error)

    mark_overlaps(events)
    by_date = {day: [] for day in dates}
    for event in sorted(events, key=lambda entry: entry["start"]):
        if filter_kind and filter_kind != ("lesson" if "end" in event else "deadline"):
            continue
        first_day = event["start"].date()
        last_day = ((event["end"] - timedelta(microseconds=1)).date() if "end" in event else first_day)
        for day in dates:
            if first_day <= day <= last_day:
                value = dict(event)
                if first_day != day:
                    value["time"] = event["start"].strftime("%d.%m %H:%M")
                if month_mode and teacher and event.get("id"):
                    value["url"] = month_url(role, day, edit=event["id"]) + "#lesson-form"
                by_date[day].append(value)
    days = [{"name": SHORT_DAYS[day.weekday()], "day": day,
             "lesson_count": sum("end" in event for event in by_date.get(day, [])),
             "deadline_count": sum("end" not in event for event in by_date.get(day, [])),
             "url": make_url(role, day, **kind_params) if month_mode else calendar_url(role, monday, day=day.isoformat(), **kind_params),
             "selected": day == selected, "today": day == today, "outside": day not in by_date,
             "events": by_date.get(day, [])} for day in (month_cells if month_mode else dates)]
    return render_private(request, "calendar.html", {
        "profile": profile, "base_template": f"{role}_base.html", "page_title": "Календарь",
        "active_page": "calendar", "workspace_home": f"/{role}/",
        "workspace_role": "Преподаватель" if teacher else "Ученик",
        "workspace_label": "Кабинет преподавателя" if teacher else "Кабинет ученика",
        "days": days, "start": monday, "end": dates[-1], "previous": previous, "following": following,
        "month_mode": month_mode, "month_heading": f"{MONTHS[page_day.month - 1]} {page_day.year}",
        "month_url": month_url(role, selected, **kind_params), "week_url": calendar_url(role, selected, **kind_params),
        "previous_url": make_url(role, previous, **kind_params), "following_url": make_url(role, following, **kind_params),
        "today_url": make_url(role, today, **kind_params), "short_days": SHORT_DAYS, "filter_kind": filter_kind,
        "type_links": [(kind, label, make_url(role, selected, **({"kind": kind} if kind else {})))
                       for kind, label in (("", "Все"), ("lesson", "Занятия"), ("deadline", "Сроки ДЗ"))],
        "agenda_day": selected, "agenda_weekday": WEEKDAYS[selected.weekday()], "agenda": by_date.get(selected, []),
        "limited": limited, "assignment_limit": ASSIGNMENT_LIMIT,
        "new_url": make_url(role, selected, new=1) + "#lesson-form" if teacher else "",
        "google_url": reverse("google-calendar") + "?" + urlencode({"day": selected.isoformat()}) if teacher else "",
        "google_sync_pending": teacher and request.GET.get("google_sync") == "pending",
        "cancel_url": make_url(role, page_day),
        "lesson_form": form, "edit_id": edit_id,
        "lesson_preview": {
            "recipients": form.recipient_details, "original": lesson_form_initial(lesson) if lesson else {},
            "slot_minutes": (form.initial.get("end_at") if not edit_id and request.GET.get("slot") else None),
            "first": dates[0].isoformat(), "last": dates[-1].isoformat(),
            "today": today.isoformat(), "available": not schedule_error,
            "busy": [{"start": event["start"].strftime("%Y-%m-%dT%H:%M"),
                      "title": event["title"], "end": event["end"].strftime("%Y-%m-%dT%H:%M"), "recipient": event["recipient_key"]}
                     for event in events if "end" in event and str(event["id"]) != edit_id],
        } if form else None,
        "current_lesson_url": make_url(role, page_day, edit=edit_id) + "#lesson-form" if edit_id else "",
        "has_recipients": has_recipients, "conflict": saved_status == 409, "schedule_error": schedule_error,
    }, status=saved_status)
