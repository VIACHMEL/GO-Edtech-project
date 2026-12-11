"""Кабинет CRM. Данные читаются и сохраняются через Go API."""
from collections import Counter
from decimal import Decimal
from datetime import date, datetime, timedelta
from urllib.parse import urlencode
from uuid import uuid4

from django.http import Http404
from django.shortcuts import redirect, render
from django.utils.dateparse import parse_datetime
from django.views.decorators.cache import never_cache
from django.views.decorators.http import require_http_methods

from django.utils.timezone import get_current_timezone
import backend_client as backend
from crm_dashboard import (
    MONTHS, categories_for, chart_for, day_label, four_week_view, full_date_label, metric, month_bounds,
    percentage, previous_period, sparkline,
)
from crm_forms import (
    BILLING, EXPENSE_CATEGORIES, KINDS, LESSON_STATUSES, RETIRED_EXPENSE_CATEGORIES, STATUSES,
    EntryForm, PeriodForm, SettingsForm, StudentForm, as_rubles,
)
from pages import backend_error
from report_download import report_csv
from crm_payments import advance_estimate, meeting_count, payment_suggestion


API = "/api/v1/teacher/crm/"
PAGE = "/teacher/crm/"
TABS = {"summary": "Обзор", "students": "Ученики",
        "payments": "Оплаты", "expenses": "Расходы", "settings": "Настройки"}
LEDGER_TABS = {"lessons": "lesson", "payments": "payment", "expenses": "expense"}
TAB_ICONS = {"summary": "grid", "students": "person", "lessons": "calendar", "payments": "card", "expenses": "coins",
             "settings": "settings"}
WEEKDAYS = ("Пн", "Вт", "Ср", "Чт", "Пт", "Сб", "Вс")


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
    rubles = as_rubles(value)
    precision = 0 if value % 100 == 0 else 2
    return f"{rubles:,.{precision}f}".replace(",", "\u00a0").replace(".", ",") + "\u00a0₽"


def table_money(value):
    """Keep ledger precision, but omit ,00 when the amount is whole rubles."""
    return money(value)


def balance_label(value):
    return "Аванс" if value > 0 else "К оплате" if value < 0 else "Без остатка"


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
    start, end = month_bounds(today)
    if "month" in request.GET:
        try:
            selected = date.fromisoformat(request.GET["month"] + "-01")
            if selected.year < 1900 or selected.year > 9998:
                raise ValueError
            start, end = month_bounds(selected)
        except ValueError:
            raise Http404("Месяц не найден")
    initial = {"start": start, "end": end}
    bound = bool({"start", "end"} & request.GET.keys())
    form = PeriodForm(request.GET if bound else None, initial=initial)
    period = initial if not form.is_bound or not form.is_valid() else form.cleaned_data
    params = {"start": period["start"].isoformat(), "end": period["end"].isoformat()}
    return form, params


def show_summary(request, ctx, token, summary):
    form = SettingsForm(request.POST if request.method == "POST" else None, initial={
        "goal": as_rubles(summary["monthly_goal_minor"]),
        "weekly_goal_hours": (Decimal(summary.get("weekly_goal_minutes", 0))/60).quantize(Decimal(".01")).normalize(),
        "expense_budget": as_rubles(summary.get("expense_budget_minor")),
    })
    if request.method == "POST":
        ctx["status"] = save_form(form, API + "settings", token, "PUT")
        if ctx["status"] is None:
            return redirect(ctx["current_url"])
    ctx["settings_form"] = form


def dashboard(ctx, summary, before, today, month_mode):
    tab = ctx["tab"]
    if tab not in {"summary", "students", "lessons", "payments", "expenses"}:
        return
    chart_buckets = summary.get("months" if month_mode else "weeks") or []
    start, end = ctx["bounds"]
    if tab in {"expenses", "payments"} and not month_mode and (start, end) == month_bounds(start):
        chart_buckets = four_week_view(chart_buckets)
    summary["weekly_expense"] = round(summary["expense_minor"] * 7 / ((end - start).days + 1))
    lesson_cards = [
        ("Проведено уроков", "held_lessons", str, "calendar-check", "green"),
        ("Уроков по плану", "planned_lessons", str, "calendar", "amber"),
        ("Отменено уроков", "canceled_lessons", str, "calendar-x", "rose", True),
        ("Время проведённых уроков", "held_minutes", hours, "clock", "green"),
    ]
    cards = {
        "summary": [("Выручка", "income_minor", money, "coins", "green"),
                    ("Прибыль", "net_minor", money, "wallet", "amber"),
                    ("Активные ученики", "active_students", str, "users", "plain"),
                    ("Проведено часов", "held_minutes", hours, "clock", "rose")],
        "students": lesson_cards,
        "lessons": lesson_cards,
        "payments": [("Ученики заплатили", "income_minor", money, "coins", "green"),
                     ("Стоимость проведённых уроков", "charged_minor", money, "calendar", "amber"),
                     ("Ученики ещё должны", "debt_minor", money, "bell", "rose", True),
                     ("Внесено за будущие уроки", "advance_minor", money, "wallet", "green")],
        "expenses": [("Расходы за период", "expense_minor", money, "wallet", "green", True),
                     ("Постоянные", "recurring_expense_minor", money, "coins", "amber"),
                     ("Разовые", "one_time_expense_minor", money, "bookmark", "rose"),
                     ("Средний расход", "weekly_expense", money, "target", "plain")],
    }
    ctx["metrics"] = [metric(label, summary, before if key != "active_students" else {}, key, formatter, icon, tone, *options)
                      for label, key, formatter, icon, tone, *options in cards[tab]]
    spark_keys = {"income_minor": "income", "net_minor": "net", "held_lessons": "held", "planned_lessons": "planned",
                  "planned_minor": "planned_minor", "expense_minor": "expense", "weekly_expense": "expense"}
    for card, (_, key, *_rest) in zip(ctx["metrics"], cards[tab]):
        card["note"] = ctx.get("comparison_label", "") if card["trend"] else ""
        card["spark"] = sparkline([
            week["income"] - week["expense"] if key == "net_minor" else week.get(spark_keys[key], 0)
            for week in summary.get("weeks", []) if date.fromisoformat(week["from"]) <= today
        ]) if key in spark_keys else ""
    if tab == "summary":
        ctx["metrics"][-1]["period_scope"] = "Только проведённые записи CRM"
    if tab == "payments":
        for i, card in enumerate(ctx["metrics"]):
            card["period_scope"] = (
                f"с {start:%d.%m} по {end:%d.%m}" if i < 2 else f"остаток на {end:%d.%m.%Y}"
            )
    if tab == "expenses":
        for index, key in ((1, "recurring_expense_minor"), (2, "one_time_expense_minor")):
            ctx["metrics"][index]["note"] = f'{percentage(summary.get(key, 0), summary["expense_minor"])}% от расходов'
        if summary["expense_minor"] and not (summary.get("recurring_expense_minor") or summary.get("one_time_expense_minor")):
            ctx["metrics"][1]["note"] = ctx["metrics"][2]["note"] = "Тип расходов не указан"
        ctx["metrics"][3]["note"] = f"Расходы ÷ {(end - start).days + 1} календ. дн. × 7"
    categories = categories_for(summary) if tab == "expenses" and summary["expense_minor"] else []
    ctx["chart"] = chart_for(tab, chart_buckets, month_mode, categories)
    for bucket, group in zip(chart_buckets, ctx["chart"]["groups"]):
        group["future"] = date.fromisoformat(bucket["from"]) > today
        group["in_progress"] = date.fromisoformat(bucket["from"]) <= today < date.fromisoformat(bucket["to"])
        for bar in group["bars"]:
            bar["display"] = money(bar["value"]) if ctx["chart"]["money_axis"] else bar["value"]
    ctx["weekly_target"] = hours(summary["weekly_goal_minutes"]) if summary.get("weekly_goal_minutes") else ""
    ctx["expense_categories"], ctx["expense_counts"] = categories, summary.get("expense_categories", [])
    ctx["expense_count"] = sum(category["count"] for category in ctx["expense_counts"])
    ctx["expense_settings_url"] = query_url(PAGE, tab="settings", **ctx["period"]) + "#id_expense_budget"
    ctx["report_month_count"] = (end.year - start.year) * 12 + end.month - start.month + 1
    monthly_budget = summary.get("expense_budget_minor")
    if monthly_budget:
        month_count = ctx["report_month_count"]
        budget = monthly_budget * month_count
        used = summary["expense_minor"]
        ctx["budget"] = {"plan": money(budget), "used": money(used), "left": money(budget - used),
                         "percent": percentage(used, budget), "fill": min(100, percentage(used, budget)), "exceeded": used > budget}
    goal = summary["monthly_goal_minor"]
    if goal:
        month_count = ctx["report_month_count"]
        goal *= month_count
        received = percentage(summary["income_minor"], goal)
        ctx["income_goal"] = {
            "value": table_money(goal), "monthly": table_money(summary["monthly_goal_minor"]),
            "month_count": month_count, "month_name": f"{MONTHS[start.month - 1]} {start.year}",
            "percent": received, "fill": min(100, received),
        }
    ctx.update(crm_active_count=summary["active_students"], crm_paused_count=summary.get("paused_students", 0),
               crm_new_count=summary.get("new_students", 0), crm_student_count=summary.get("total_students", summary["active_students"]),
               period_income=money(summary["income_minor"]), payments_count=summary.get("payment_count", 0),
               expense_total=money(summary["expense_minor"]), finance=[
                   ("Доходы", money(summary["income_minor"])),
                   ("Расходы", money(summary["expense_minor"])),
                   ("Прибыль", money(summary["net_minor"])),
               ])
    ctx["activity"] = {item["id"]: item for item in summary.get("student_activity", [])}
    week_start = today + timedelta(days=7 - today.weekday())
    week_end = week_start + timedelta(days=6)
    ctx["forecast_range"] = f"{day_label(week_start)} — {day_label(week_end)}"
    ctx["reminders"] = []
    ctx["planned_charges"] = []
    for item in sorted(ctx["activity"].values(), key=lambda row: (row["balance"], row["id"])):
        if item["balance"] < 0:
            ctx["reminders"].append({
                **item, "amount": table_money(-item["balance"]), "initial": initials(item["name"]),
                "url": query_url(PAGE, tab="journal", student=item["id"], **ctx["period"]) + "#crm-ledger",
            })


def next_week_charges(ctx, token, today):
    """Use the teacher's next calendar week, not the selected report or server timezone."""
    start = today + timedelta(days=7 - today.weekday())
    end = start + timedelta(days=6)
    params = {"from": start, "to": end, "kind": "lesson", "limit": 100}
    grouped = {}
    while True:
        page = backend.get_json(query_url(API + "entries", **params), token)
        for e in page["entries"]:
            if e.get("lesson_status") != "planned":
                continue
            sid = e["student_id"]
            row = grouped.setdefault(sid, {"name": e["student_name"], "date": e["occurred_on"], "total": 0})
            row["date"] = min(row["date"], e["occurred_on"])
            row["total"] += e["amount_minor"]
        if not page.get("next"):
            break
        params["before"] = page["next"]
    for sid, row in sorted(grouped.items(), key=lambda v: (v[1]["date"], v[1]["name"], v[0]))[:3]:
        ctx["planned_charges"].append({**row, "day": date.fromisoformat(row["date"]), "amount": table_money(row["total"]),
            "url": query_url(PAGE, tab="journal", student=sid, kind="lesson", start=start, end=end) + "#crm-ledger"})


def initials(name):
    parts = name.split()
    return ("".join(part[0] for part in parts[:2]) if len(parts) > 1 else name[:2]).capitalize()


def schedule_context(ctx, request, token, now):
    today = now.date()
    start_of_week = today - timedelta(days=today.weekday())
    try:
        offset = max(-52, min(52, int(request.GET.get("week", "0"))))
    except ValueError:
        offset = 0
    if ctx["tab"] == "students":
        start_of_week += timedelta(days=7 * (1 + offset))
    last = start_of_week + timedelta(days=6)
    days = [start_of_week + timedelta(days=index) for index in range(7)]
    def calendar(start, end):
        return backend.get_json(query_url("/api/v1/teacher/lessons", **{"from": start, "to": end + timedelta(days=1)}), token)

    lessons = calendar(start_of_week, last)
    if not start_of_week <= today <= last:
        lessons += calendar(today, today)
    minutes, counts, today_rows = Counter(), Counter(), []
    for lesson in lessons:
        start = parse_datetime(lesson["start_at"]).astimezone(get_current_timezone())
        end = parse_datetime(lesson["end_at"]).astimezone(get_current_timezone())
        day = start.date()
        state = lesson.get("status", "")
        if state != "canceled":
            minutes[day] += (end - start) // timedelta(minutes=1)
            counts[day] += 1
        if day == today:
            person = lesson["recipient_name"]
            title = lesson["title"].removeprefix(f"{person} · ")
            today_rows.append({
                **lesson, "time": f"{start:%H:%M} — {end:%H:%M}", "person": person, "display_title": title,
                "status_label": {"held": "Проведено", "canceled": "Отменено", "moved": "Перенесено"}.get(state, "По расписанию"),
                "url": query_url("/teacher/calendar/", day=today.isoformat(), edit=lesson["id"]) + "#lesson-form",
            })
    maximum = max((minutes[day] for day in days), default=0) or 1
    ctx["crm_week"] = [{"day": day, "label": WEEKDAYS[day.weekday()], "day_label": day_label(day), "count": counts[day],
                        "hours": hours(minutes[day]), "height": round(minutes[day] * 100 / maximum),
                        "url": query_url("/teacher/calendar/", day=day.isoformat())} for day in days]
    ctx["week_range"] = f"{full_date_label(days[0])} — {full_date_label(days[-1])} {days[-1].year}"
    ctx["week_total"] = hours(sum(minutes[d] for d in days))
    ctx["crm_schedule"] = today_rows
    ctx["today_label"] = "Сегодня, " + full_date_label(today)
    ctx["calendar_add_url"] = query_url("/teacher/calendar/", day=today.isoformat(), new=1) + "#lesson-form"
    ctx["week_prev_url"] = query_url(PAGE, tab=ctx["tab"], **ctx["period"], week=offset - 1) if offset > -52 else ""
    ctx["week_next_url"] = query_url(PAGE, tab=ctx["tab"], **ctx["period"], week=offset + 1) if offset < 52 else ""


def show_students(request, ctx, token, today):
    selected = id_or_none(request.GET.get("card"))
    page = backend.get_json(query_url(API + "students", after=request.GET.get("after"), as_of=ctx["period"]["end"]), token)
    ctx["student_new_url"] = query_url(PAGE, tab="students", new=1, **ctx["period"]) + "#crm-card"
    ctx["students"] = page["students"]
    for student in ctx["students"]:
        student["rate"] = table_money(student["rate_minor"]) if student["rate_minor"] else ""
        last = student.get("last_lesson_on")
        student["last_crm_date"] = date.fromisoformat(last).strftime("%d.%m.%Y") if last else ""
        student["weekly_label"] = hours(student["weekly_minutes"])
        student["status_label"] = dict(STATUSES)[student["status"]]
        student["billing_label"] = dict(BILLING)[student["billing"]]
        n = student.get("package_lessons") or 0
        student["package_ending"] = "" if n % 10 == 1 and n % 100 != 11 else (
            "а" if 2 <= n % 10 <= 4 and not 12 <= n % 100 <= 14 else "ов"
        )
        student["card_url"] = query_url(PAGE, tab="students", card=student["id"], **ctx["period"]) + "#crm-card"
        student["journal_url"] = query_url(PAGE, tab="journal", student=student["id"], origin="students", **ctx["period"])
        student["payment_url"] = query_url(PAGE, tab="payments", student=student["id"], new="payment", **ctx["period"]) + "#crm-entry"
        activity = ctx["activity"].get(student["id"], {})
        student.update(lesson_display(activity), has_activity=bool(activity), initial=initials(student["name"]))
    if page.get("next"):
        ctx["next_url"] = query_url(PAGE, tab="students", after=page["next"], **ctx["period"])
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
            if initial.get("platform_student_id"):
                ctx["profile_terms_url"] = f"/teacher/students/{initial['platform_student_id']}/?tab=journal&terms=1"
        initial["rate"] = as_rubles(initial["rate_minor"])
        platform = backend.get_teacher_students(status="active", token=token)["students"]
        form = StudentForm(platform, request.POST if request.method == "POST" else None, initial=initial)
        account_id = initial.get("platform_student_id")
        ctx.update(student_form=form, editing=bool(selected),
                   account_name=dict(form.fields["platform_student_id"].choices).get(account_id, ""),
                   inherited_rate=table_money(initial["rate_minor"]) if initial.get("profile_rate") else "",
                   inherited_load=hours(initial["weekly_minutes"]) if initial.get("profile_hours") else "")
        if request.method == "POST":
            ctx["status"] = save_form(form, path, token, "PUT" if selected else "POST")
            if ctx["status"] is None:
                return redirect(query_url(PAGE, tab="students", **ctx["period"]))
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
    category = request.GET.get("category", "") if kind == "expense" else ""
    links = {"tab": ctx["tab"], "student": student_id, "kind": kind, "category": category, **ctx["period"]}
    origin = request.GET.get("origin")
    if origin not in ("students", "payments", "expenses"):
        origin = "payments" if kind == "payment" or ctx["tab"] == "payments" else "expenses" if kind == "expense" else "students"
    if ctx["tab"] == "journal":
        links["origin"] = origin
    header = {"tab": "journal", "student": student_id, "origin": origin, **ctx["period"]}
    ctx.update(
        student_id=student_id, kind=kind, journal_links=[
            (label, query_url(PAGE, **header, kind=key), kind == key)
            for key, label in [("", "Все записи"), *KINDS.items()]
        ],
        add_links=[(key, query_url(PAGE, **links, new=key) + "#crm-entry") for key in KINDS
                   if ctx["tab"] not in LEDGER_TABS or key == kind],
        journal_back=query_url(PAGE, **links) + "#crm-ledger", selected_category=category,
        register_back=query_url(PAGE, tab=origin, **ctx["period"]) + ("#student-register-title" if origin == "students" else "#crm-ledger"),
        register_back_label={"payments": "К таблице оплат", "expenses": "К расходам", "students": "К списку учеников"}[origin],
    )
    if ctx["tab"] == "journal":
        ctx["active_crm_tab"] = origin
    if student_id:
        student_path = f"{API}students/{student_id}"
        if new_kind == "payment" and not entry_id:
            student_path = query_url(student_path, as_of=today.isoformat())
        ctx["selected_student"] = backend.get_json(student_path, token)
        if ctx["tab"] == "payments" and kind == "payment":
            ctx["journal_back"] = query_url(PAGE, **header, kind=kind) + "#crm-ledger"
        if ctx["tab"] == "journal" and kind:
            ctx["add_links"] = [link for link in ctx["add_links"] if link[0] == kind]
    ctx["history_title"] = {"payment": "История оплат", "lesson": "Учёт занятий", "expense": "Расходы"}.get(kind, "Все операции")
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
                       "request_id": uuid4(), "student_id": student_id, "category": category}
            options = {"limit": 100}
            if entry_kind == "payment":
                options["as_of"] = today.isoformat()
            cards = backend.get_json(query_url(API + "students", **options), token)
            candidates = list(cards["students"])
            while cards.get("next"):
                cards = backend.get_json(query_url(API + "students", after=cards["next"], **options), token)
                candidates.extend(cards["students"])
            selected = ctx.get("selected_student")
            if selected and student_id not in {s["id"] for s in candidates}:
                candidates.append(selected)
            if entry_kind == "payment":
                suggestions = {str(s["id"]): payment_suggestion(s, today) for s in candidates}
                chosen = request.POST.get("student_id") if request.method == "POST" else str(student_id or "")
                suggestion = suggestions.get(chosen)
                if suggestion:
                    initial.update(occurred_on=suggestion["date"], amount=as_rubles(suggestion["amount_minor"]))
                ctx.update(payment_calculator=True, payment_defaults=suggestions, payment_today=today.isoformat(),
                           payment_count_input=request.POST.get("lesson_count", suggestion["count"] if suggestion else 1))
        if editing and entry_kind == "payment":
            card = ctx.get("selected_student")
            if not card or card["id"] != initial["student_id"]:
                card = backend.get_json(f"{API}students/{initial['student_id']}", token)
            ctx["edit_payment_terms"] = payment_suggestion(card, today)
        if entry_kind == "lesson":
            ctx["lesson_rates"] = ({str(initial["student_id"]): initial.get("lesson_rate_minor")} if editing
                                   else {str(s["id"]): s.get("rate_minor") for s in candidates})
        form = EntryForm(entry_kind, candidates, editing,
                         request.POST if request.method == "POST" else None, initial=initial)
        ctx.update(entry_form=form, entry_label=KINDS[entry_kind], entry_data=initial if editing else None,
                   expense_category_options=ctx["category_suggestions"] if entry_kind == "expense" else ())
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

    filter_params = {**dates, "kind": kind, "student": student_id, "category": category}
    page = backend.get_json(query_url(API + "entries", **filter_params, before=request.GET.get("before")), token)
    ctx["entries"] = page["entries"]
    if kind == "expense":
        ctx["expense_export_url"] = query_url(PAGE, **links, export="csv")
        all_links = {**links, "category": ""}
        category_counts = dict.fromkeys(EXPENSE_CATEGORIES, 0)
        category_counts.update((item["name"], item["count"]) for item in ctx.get("expense_counts", [])
                               if item["name"].casefold() not in RETIRED_EXPENSE_CATEGORIES)
        ctx["category_tabs"] = [
            {"label": "Все расходы", "url": query_url(PAGE, **all_links),
             "count": ctx.get("expense_count", len(ctx["entries"])), "active": not category, "icon": "grid"}
        ] + [{"label": name, "count": count, "active": category == name,
              "icon": category_icon(name), "url": query_url(PAGE, **{**links, "category": name})}
             for name, count in category_counts.items()]
        if request.method == "GET" and request.GET.get("export") == "csv":
            exported = backend.get_json(query_url(API + "entries", **filter_params, limit=100), token)
            entries = exported["entries"]
            while exported.get("next"):
                exported = backend.get_json(query_url(API + "entries", **filter_params, before=exported["next"], limit=100), token)
                entries.extend(exported["entries"])
            return report_csv("crm-expenses.csv", [
                ("Дата", "Категория", "Сумма, ₽", "Способ оплаты", "Ученик", "Описание", "Проект / назначение"),
                *((entry["occurred_on"], entry["category"], as_rubles(entry["amount_minor"]),
                   entry.get("payment_method"), entry["student_name"], entry["note"], entry.get("purpose", "")) for entry in entries),
            ])
    for entry in ctx["entries"]:
        entry["label"] = KINDS[entry["kind"]]
        entry["status_label"] = dict(LESSON_STATUSES).get(entry["lesson_status"], "")
        entry["amount"] = money(entry["amount_minor"])
        entry["edit_url"] = query_url(PAGE, **links, entry=entry["id"]) + "#crm-entry"
        entry["date_label"] = date.fromisoformat(entry["occurred_on"]).strftime("%d.%m.%Y")
        entry["icon"] = category_icon(entry["category"])
    if page.get("next"):
        ctx["next_url"] = query_url(PAGE, **links, before=page["next"])
    if ctx["tab"] == "payments" and not student_id:
        ctx["next_url"] = ""
        ctx["payment_rows"] = [{**item, **settlement_display(item), "initial": initials(item["name"]),
                                "journal_url": query_url(PAGE, tab="journal", student=item["id"], origin="payments", **ctx["period"]) + "#crm-ledger",
                                "payments_url": query_url(PAGE, tab="journal", kind="payment", student=item["id"], **ctx["period"]) + "#crm-ledger",
                                "add_url": query_url(PAGE, **{**links, "student": item["id"]}, new="payment") + "#crm-entry"}
                               for item in ctx["activity"].values() if item["paid"] or item["charged"] or item["balance"] != 0]


def lesson_display(activity):
    full, minutes = advance_estimate(activity)
    balance = max(0, activity.get("balance", 0))
    return {"debt_amount": table_money(-activity["balance"]) if activity.get("balance", 0) < 0 else "",
            "lessons": activity.get("held", 0), "period_hours": hours(activity.get("minutes", 0)),
            "advance_money": table_money(balance) if balance else "", "advance_lessons": meeting_count(full) if full is not None else "",
            "advance_time": hours(minutes) if minutes is not None and balance else ""}


def settlement_display(item):
    # The API balance is cumulative through the final day. Undo just this period's flows.
    closing = item["balance"]
    opening = closing - item["paid"] + item["charged"]
    return {
        "closing_amount": table_money(abs(closing)),
        "opening_display": table_money(opening).replace("-", "−"), "opening_label": balance_label(opening),
        "closing_display": table_money(closing).replace("-", "−"), "closing_label": balance_label(closing),
        "paid_display": table_money(item["paid"]), "charge_display": table_money(item["charged"]),
        "last_paid_on": date.fromisoformat(item["last_paid"]).strftime("%d.%m.%Y") if item.get("last_paid") else "",
    }


def category_icon(name):
    return {"сервисы": "coins", "реклама": "megaphone"}.get(name.lower(), "folder")


@never_cache
@require_http_methods(["GET", "POST"])
def teacher_crm(request):
    tab = request.GET.get("tab", "summary")
    if tab not in TABS and tab not in {"journal", "lessons"}:
        raise Http404
    token = request.COOKIES.get("go_session", "")
    now = datetime.now(get_current_timezone())
    today = now.date()
    period_form, period = monthly_period(request, today)
    if tab == "lessons" and request.method == "GET":
        return redirect(query_url(PAGE, tab="journal", kind="lesson", **period))
    start, end = (date.fromisoformat(period[key]) for key in ("start", "end"))
    month_mode = request.GET.get("chart") == "months" and tab in {"summary", "payments"}
    scope = {k: request.GET.get(k) for k in ("student", "kind", "category", "chart", "origin") if request.GET.get(k)}
    scope["tab"] = tab
    ctx = {
        "tab": tab, "page_title": "CRM", "active_page": "crm", "live": True,
        "period_form": period_form, "period": period, "current_url": request.get_full_path(),
        "status": 200, "bounds": (start, end), "start": start, "end": end,
        "title": "CRM",
        "month_input": start.strftime("%Y-%m"), "period_scope": scope,
        "reset_period_url": query_url(PAGE, **scope), "active_crm_tab": tab,
        "tabs": [(key, label, TAB_ICONS[key], query_url(PAGE, tab=key, **period)) for key, label in TABS.items()],
        "weeks_url": query_url(PAGE, tab=tab, **period, chart="weeks"),
        "months_url": query_url(PAGE, tab=tab, **period, chart="months"), "month_mode": month_mode,
        "payments_add_url": query_url(PAGE, tab="payments", new="payment", **period) + "#crm-entry",
        "today_label": "Сегодня, " + full_date_label(today),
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
            want_categories = tab in {"expenses", "journal"} and bool(request.GET.get("new") or request.GET.get("entry"))
            summary = backend.get_json(query_url(API + "summary", **dates, include="expense_categories" if want_categories else None), token)
            existing_categories = summary.get("category_suggestions", []) or [c["name"] for c in summary.get("expense_categories", [])]
            ctx["category_suggestions"] = tuple(dict.fromkeys([*EXPENSE_CATEGORIES, *(
                name for name in existing_categories if name.casefold() not in RETIRED_EXPENSE_CATEGORIES
            )]))
            before = {}
            if start <= today < end:
                ctx["comparison_notice"] = f"На {today:%d.%m.%Y} период ещё не завершён. Сравнение будет доступно после его окончания."
            elif start > today:
                ctx["comparison_notice"] = "Будущий период. Сравнение итогов недоступно."
            if tab not in {"settings", "journal"} and start.year > 1900 and end <= today:
                before_start, before_end = previous_period(start, end)
                ctx["comparison_label"] = f"к {before_start:%d.%m.%Y} – {before_end:%d.%m.%Y}"
                before = backend.get_json(query_url(API + "summary", **{"from": before_start, "to": before_end}), token)
            dashboard(ctx, summary, before, today, month_mode)
            if tab in {"summary", "students"}:
                schedule_context(ctx, request, token, now)
            if tab == "summary":
                next_week_charges(ctx, token, today)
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
