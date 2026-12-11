"""Prepare CRM charts and presentation labels from the Go summary."""
from calendar import monthrange
from collections import Counter
from datetime import date, timedelta
from math import ceil, log10

from crm_forms import RETIRED_EXPENSE_CATEGORIES


MONTHS = ("январь", "февраль", "март", "апрель", "май", "июнь", "июль", "август", "сентябрь", "октябрь", "ноябрь", "декабрь")
SHORT_MONTHS = ("янв", "фев", "мар", "апр", "мая", "июн", "июл", "авг", "сен", "окт", "ноя", "дек")
MONTHS_IN_DATES = ("января", "февраля", "марта", "апреля", "мая", "июня", "июля", "августа", "сентября", "октября", "ноября", "декабря")
CATEGORY_COLORS = ("#466643", "#84a36b", "#c4d6ab", "#e4cbae", "#b8a9b5")


def day_label(day):
    return f"{day.day} {SHORT_MONTHS[day.month - 1]}"


def full_date_label(day):
    return f"{day.day} {MONTHS_IN_DATES[day.month - 1]}"


def month_bounds(day):
    return day.replace(day=1), day.replace(day=monthrange(day.year, day.month)[1])


def previous_period(start, end):
    bounds = month_bounds(start)
    if (start, end) == bounds:
        return month_bounds(start - timedelta(days=1))
    return start - (end - start) - timedelta(days=1), start - timedelta(days=1)


def period_label(start, end, monthly=False):
    if monthly:
        return f"{MONTHS[start.month - 1].capitalize()} {start.year}"
    if start == end:
        return day_label(start)
    first = start.day if start.month == end.month else day_label(start)
    return f"{first}–{day_label(end)}"


def caption_change(value, previous):
    if not previous:
        return ""
    percent = 100 * (value - previous) / abs(previous)
    return f"{percent:+.1f}%".replace(".", ",").replace("-", "−")


def metric(label, current, previous, key, formatter, icon, tone, invert=False, note=""):
    value = current.get(key, 0)
    before = previous.get(key)
    trend = caption_change(value, before) if before else ""
    return {
        "label": label, "value": formatter(value), "icon": icon, "tone": tone, "trend": trend,
        "down": before is not None and value < before, "bad": bool(trend) and ((value > before) if invert else value < before),
        "note": note, "spark": trend,
    }


def percentage(value, total):
    return round(100 * value / total) if total else 0


def categories_for(summary):
    total = summary["expense_minor"]
    categories = summary.get("expense_categories") or []
    current = [item for item in categories
               if item["name"].casefold() not in RETIRED_EXPENSE_CATEGORIES and item["name"] != "Прочие"]
    slices = [item.copy() for item in current[:4]]
    remainder = total - sum(item["amount"] for item in slices)
    if remainder:
        slices.append({"name": "Прочие", "amount": remainder})
    slices.sort(key=lambda item: item["amount"], reverse=True)
    offset = 0
    for item, color in zip(slices, CATEGORY_COLORS):
        item["start"] = offset * 100 / total
        offset += item["amount"]
        item.update(color=color, percent=percentage(item["amount"], total), end=offset * 100 / total)
    return slices


def sparkline(values):
    if len(values) < 2:
        return ""
    low, high = min(values), max(values)
    if low == high:
        return ""
    points = [(2 + index * 64 / (len(values) - 1), 27 - (value - low) * 23 / (high - low))
              for index, value in enumerate(values)]
    return " ".join(f"{x:.2f},{y:.2f}" for x, y in points)


def four_week_view(weeks):
    if len(weeks) != 5:
        return weeks
    first, last = weeks[-2:]
    combined = {**first, "to": last["to"]}
    for key in ("income", "expense", "held", "charged", "planned", "planned_minor"):
        combined[key] = first.get(key, 0) + last.get(key, 0)
    categories = Counter(first.get("categories", {}))
    categories.update(last.get("categories", {}))
    combined["categories"] = dict(categories)
    return [*weeks[:-2], combined]


def chart_for(tab, buckets, month_mode, expense_categories):
    titles = {"summary": "Выручка и прибыль", "students": "Динамика занятий по неделям", "lessons": "Динамика занятий",
              "payments": "Оплаты и стоимость занятий", "expenses": "Расходы по категориям по неделям"}
    series = {
        "summary": [("income", "Выручка", "#52754d"), ("net", "Прибыль", "#a8bd87")],
        "students": [("held", "Проведено", "#52754d"), ("planned", "Запланировано", "#a8bd87")],
        "lessons": [("held", "Проведено", "#52754d"), ("planned", "Запланировано", "#a8bd87")],
        "payments": [("income", "Поступило", "#52754d"), ("charged", "Стоимость проведённых уроков", "#a8bd87")],
        "expenses": [(item["name"], item["name"], item["color"]) for item in expense_categories],
    }[tab]
    has_totals = tab in {"students", "lessons"}
    rows = []
    for bucket in buckets:
        values = {**bucket, "net": bucket["income"] - bucket["expense"]}
        if tab == "expenses":
            selected = bucket.get("categories", {})
            values = {name: selected.get(name, 0) for name, _, _ in series}
            if "Прочие" in values:
                values["Прочие"] = bucket["expense"] - sum(value for name, value in values.items() if name != "Прочие")
        rows.append([values.get(key, 0) for key, _, _ in series])
    money_axis = not has_totals
    scale_unit = 100 if money_axis else 1
    tick_count = 4
    magnitude = max((max(values, default=0) for values in rows), default=0)
    minimum = min((min(values, default=0) for values in rows), default=0)
    raw_step = max(1, ceil((max(magnitude, 0) - min(minimum, 0)) / (tick_count * scale_unit)))
    base = 10 ** int(log10(raw_step))
    step = next(factor * base for factor in (1, 2, 5, 10) if factor * base >= raw_step) * scale_unit
    if has_totals:
        step = max(2, step)
    negative_ticks = ceil(abs(min(minimum, 0)) / step)
    positive_ticks = max(tick_count - negative_ticks, ceil(max(0, magnitude) / step))
    high, low = positive_ticks * step, -negative_ticks * step

    def y(value):
        return round((high - value) * 100 / (high - low), 3)

    groups = []
    for bucket, values in zip(buckets, rows):
        bars = []
        for value, (_, label, color) in zip(values, series):
            bars.append({"label": label, "value": value, "color": color, "top": min(y(value), y(0)), "height": abs(y(value) - y(0))})
        groups.append({
            "label": period_label(date.fromisoformat(bucket["from"]), date.fromisoformat(bucket["to"]), month_mode),
            "bars": bars,
        })
    return {"title": titles[tab], "legend": [{"label": label, "color": color} for _, label, color in series],
            "groups": groups, "money_axis": money_axis,
            "ticks": [{"top": y(value), "label": f"{value // scale_unit:,}".replace(",", " ")}
                      for value in range(high, low - 1, -step)]}
