"""Кабинет CRM. Данные читаются и сохраняются через Go API."""
from calendar import monthrange
from datetime import date, datetime
from urllib.parse import urlencode
from uuid import uuid4

from django.http import Http404
from django.shortcuts import redirect, render
from django.views.decorators.cache import never_cache
from django.views.decorators.http import require_http_methods

import backend_client as backend
from crm_forms import BILLING, KINDS, LESSON_STATUSES, STATUSES, EntryForm, PeriodForm, SettingsForm, StudentForm, as_rubles
from pages import backend_error
from learning_ui import MOSCOW


API = "/api/v1/teacher/crm/"
PAGE = "/teacher/crm/"
TABS = {"summary": "Обзор", "students": "Ученики", "lessons": "Занятия",
        "payments": "Оплаты", "expenses": "Расходы", "settings": "Настройки"}
LEDGER_TABS = {"lessons": "lesson", "payments": "payment", "expenses": "expense"}


def query_url(base, **params):
    query = urlencode({key: val for key, val in params.items() if val is not None and val != ""})
    return f"{base}?{query}" if query else base


def id_or_none(raw):
    if raw in (None, ""):
        return None
    if len(raw) > 19 or not raw.isascii() or not raw.isdecimal() or not 0 < int(raw) < 2**63:
        raise Http404("Запись не найдена")
    return int(raw)


def money(value):
    if value is None:
        return "—"
    return f"{as_rubles(value):,.2f}".replace(",", "\u00a0").replace(".", ",") + "\u00a0₽"


def hours(value):
    quotient, rest = divmod(value, 60)
    return f"{quotient} ч {rest:02d} мин" if rest else f"{quotient} ч"


def save_form(form, path, token, method):
    if not form.is_valid():
        return 400
    try:
        backend.get_json(path, token, method, form.payload())
    except backend.BackendError as error:
        if error.status not in (400, 404, 409):
            raise
        form.add_error(None, error.message)
        return error.status
    return None


def monthly_period(request, today):
    initial = {"start": today.replace(day=1),
               "end": today.replace(day=monthrange(today.year, today.month)[1])}
    bound = bool({"start", "end"} & request.GET.keys())
    form = PeriodForm(request.GET if bound else None, initial=initial)
    period = initial if not form.is_bound or not form.is_valid() else form.cleaned_data
    params = {"start": period["start"].isoformat(), "end": period["end"].isoformat()}
    return form, params


def show_summary(request, ctx, token, summary):
    form = SettingsForm(request.POST if request.method == "POST" else None, initial={
        "goal": as_rubles(summary["monthly_goal_minor"]),
        "weekly_goal_minutes": summary["weekly_goal_minutes"],
    })
    if request.method == "POST":
        ctx["status"] = save_form(form, API + "settings", token, "PUT")
        if ctx["status"] is None:
            return redirect(ctx["current_url"])
    ctx["settings_form"] = form


def dashboard(ctx, summary):
    cards = {
        "summary": [("Получено", money(summary["income_minor"]), "green"),
                    ("Прибыль", money(summary["net_minor"]), "green"),
                    ("Активные ученики", summary["active_students"], "amber"),
                    ("Проведено", hours(summary["held_minutes"]), "lilac")],
        "students": [("Активные ученики", summary["active_students"], "green"),
                     ("Нагрузка в неделю", hours(summary["weekly_minutes"]), "lilac"),
                     ("План на четыре недели", money(summary["monthly_plan_minor"]), "amber")],
        "lessons": [("Проведено занятий", summary["held_lessons"], "green"),
                    ("Проведено часов", hours(summary["held_minutes"]), "lilac"),
                    ("Запланировано часов", hours(summary["planned_minutes"]), "amber")],
        "payments": [("Получено", money(summary["income_minor"]), "green"),
                     ("Начислено", money(summary["charged_minor"]), "amber"),
                     ("Долг на конец периода", money(summary["debt_minor"]), "rose"),
                     ("Аванс на конец периода", money(summary["advance_minor"]), "lilac")],
        "expenses": [("Расходы", money(summary["expense_minor"]), "rose"),
                     ("Получено", money(summary["income_minor"]), "green"),
                     ("Прибыль", money(summary["net_minor"]), "amber")],
    }
    tab = ctx["tab"]
    ctx["metrics"] = cards.get(tab, [])
    series = {
        "summary": [("income", "Поступления"), ("expense", "Расходы")],
        "students": [("held", "Проведённые занятия")],
        "lessons": [("held", "Проведённые занятия")],
        "payments": [("income", "Поступления")],
        "expenses": [("expense", "Расходы")],
    }.get(tab, [])
    weeks = summary.get("weeks") or []
    maximum = max((week[key] for week in weeks for key, _ in series), default=0)
    if maximum:
        ctx["chart_legend"] = [label for _, label in series]
        ctx["chart"] = [
            {"label": f'{date.fromisoformat(week["from"]):%d.%m}–{date.fromisoformat(week["to"]):%d.%m}',
             "values": [(label, round(week[key] * 100 / maximum),
                         week[key] if key == "held" else money(week[key])) for key, label in series]}
            for week in weeks
        ]
    ctx["finance"] = [
        ("Поступления", money(summary["income_minor"])),
        ("Расходы", money(summary["expense_minor"])),
        ("Прибыль", money(summary["net_minor"])),
    ]


def show_students(request, ctx, token, today):
    selected = id_or_none(request.GET.get("card"))
    page = backend.get_json(query_url(API + "students", after=request.GET.get("after")), token)
    ctx["students"] = page["students"]
    for student in ctx["students"]:
        student["balance"] = money(abs(student["balance_minor"]))
        student["rate"] = money(student["rate_minor"])
        student["weekly_label"] = hours(student["weekly_minutes"])
        student["status_label"] = dict(STATUSES)[student["status"]]
        student["billing_label"] = dict(BILLING)[student["billing"]]
        student["card_url"] = query_url(PAGE, tab="students", card=student["id"])
        student["journal_url"] = query_url(PAGE, tab="journal", student=student["id"])
    if page.get("next"):
        ctx["next_url"] = query_url(PAGE, tab="students", after=page["next"])
    if selected or "new" in request.GET:
        path = API + "students" + (f"/{selected}" if selected else "")
        initial = backend.get_json(path, token) if selected else {
            "rate_minor": 0, "weekly_minutes": 0, "started_on": today,
        }
        if selected:
            ctx["card_stats"] = {
                "paid": money(initial["paid_minor"]), "charged": money(initial["charged_minor"]),
                "held": hours(initial["held_minutes"]), "last_paid": initial["last_paid_on"],
            }
            if initial.get("platform_student_id") and (initial.get("profile_rate") or initial.get("profile_hours")):
                ctx["profile_terms_url"] = f"/teacher/students/{initial['platform_student_id']}/?tab=journal&terms=1"
        initial["rate"] = as_rubles(initial["rate_minor"])
        platform = backend.get_teacher_students(status="active", token=token)["students"]
        form = StudentForm(platform, request.POST if request.method == "POST" else None, initial=initial)
        ctx.update(student_form=form, editing=bool(selected))
        if request.method == "POST":
            ctx["status"] = save_form(form, path, token, "PUT" if selected else "POST")
            if ctx["status"] is None:
                return redirect(query_url(PAGE, tab="students"))
    elif request.method == "POST":
        raise Http404


def show_journal(request, ctx, token, dates, today):
    student_id = id_or_none(request.GET.get("student"))
    kind = LEDGER_TABS.get(ctx["tab"], request.GET.get("kind", ""))
    if kind and kind not in KINDS:
        raise Http404
    entry_id = id_or_none(request.GET.get("entry"))
    new_kind = request.GET.get("new")
    entry_path = API + "entries" + (f"/{entry_id}" if entry_id else "")
    links = {"tab": ctx["tab"], "student": student_id, "kind": kind, **ctx["period"]}
    header = {"tab": "journal", "student": student_id, **ctx["period"]}
    ctx.update(
        student_id=student_id, kind=kind, journal_links=[
            (label, query_url(PAGE, **header, kind=key), kind == key)
            for key, label in [("", "Все записи"), *KINDS.items()]
        ],
        add_links=[(label, query_url(PAGE, **links, new=key)) for key, label in KINDS.items()
                   if ctx["tab"] not in LEDGER_TABS or key == kind],
        journal_back=query_url(PAGE, **links),
    )
    if student_id:
        ctx["selected_student"] = backend.get_json(f"{API}students/{student_id}", token)
    if entry_id or new_kind:
        editing = bool(entry_id)
        if editing:
            initial = backend.get_json(entry_path, token)
            if initial["voided"]:
                raise Http404("Запись отменена")
            entry_kind = initial["kind"]
            initial["amount"] = as_rubles(initial["amount_minor"]) if initial["fixed_charge"] or entry_kind != "lesson" else None
            candidates = [{"id": initial["student_id"], "name": initial["student_name"]}] if initial["student_id"] else []
        else:
            entry_kind = new_kind
            if entry_kind not in KINDS:
                raise Http404
            initial = {"occurred_on": today, "duration_minutes": 60, "lesson_status": "held",
                       "request_id": uuid4(), "student_id": student_id}
            candidates = backend.get_json(query_url(API + "students", limit=100), token)["students"]
            selected = ctx.get("selected_student")
            if selected and student_id not in {s["id"] for s in candidates}:
                candidates.append(selected)
        form = EntryForm(entry_kind, candidates, editing,
                         request.POST if request.method == "POST" else None, initial=initial)
        ctx.update(entry_form=form, entry_label=KINDS[entry_kind], entry_data=initial if editing else None)
        if request.method == "POST":
            if request.POST.get("action") == "void" and editing:
                revision = id_or_none(request.POST.get("revision"))
                if not revision:
                    raise Http404
                try:
                    backend.get_json(query_url(entry_path, revision=revision), token, "DELETE")
                except backend.BackendError as error:
                    if error.status != 409:
                        raise
                    ctx["void_error"] = error.message
                    ctx["status"] = 409
                else:
                    return redirect(ctx["journal_back"])
            else:
                ctx["status"] = save_form(form, entry_path, token, "PUT" if editing else "POST")
                if ctx["status"] is None:
                    return redirect(ctx["journal_back"])
    elif request.method == "POST":
        raise Http404

    page = backend.get_json(query_url(API + "entries", **dates, kind=kind, student=student_id,
                                     before=request.GET.get("before")), token)
    ctx["entries"] = page["entries"]
    for entry in ctx["entries"]:
        entry["label"] = KINDS[entry["kind"]]
        entry["status_label"] = dict(LESSON_STATUSES).get(entry["lesson_status"], "")
        entry["amount"] = money(entry["amount_minor"])
        entry["edit_url"] = query_url(PAGE, **links, entry=entry["id"])
    if page.get("next"):
        ctx["next_url"] = query_url(PAGE, **links, before=page["next"])


@never_cache
@require_http_methods(["GET", "POST"])
def teacher_crm(request):
    tab = request.GET.get("tab", "summary")
    if tab not in TABS and tab != "journal":
        raise Http404
    token = request.COOKIES.get("go_session", "")
    today = datetime.now(MOSCOW).date()
    period_form, period = monthly_period(request, today)
    ctx = {
        "tab": tab, "page_title": "CRM", "active_page": "crm", "live": True,
        "period_form": period_form, "period": period, "current_url": request.get_full_path(),
        "status": 200,
        "tabs": [(key, label, query_url(PAGE, tab=key, **period)) for key, label in TABS.items()],
    }
    dates = {"from": period["start"], "to": period["end"]}
    try:
        profile = backend.get_json("/api/v1/me", token)
        if profile["role"] != "teacher":
            raise backend.BackendError(403, "Требуется роль преподавателя")
        ctx["profile"] = profile
        if period_form.is_bound and not period_form.is_valid():
            ctx["status"] = 400
        else:
            summary = backend.get_json(query_url(API + "summary", **dates), token)
            dashboard(ctx, summary)
            if tab == "students":
                response = show_students(request, ctx, token, today)
            elif tab == "journal" or tab in LEDGER_TABS:
                response = show_journal(request, ctx, token, dates, today)
            else:
                response = show_summary(request, ctx, token, summary)
            if response is not None:
                return response
    except backend.BackendError as error:
        if error.status != 400 or "profile" not in ctx:
            return backend_error(request, error)
        ctx.update(query_error=error.message, status=400)
    return render(request, "teacher_crm.html", ctx, status=ctx["status"])
