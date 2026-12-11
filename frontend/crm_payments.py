"""Display-only payment suggestions. The CRM ledger stores money, not lesson credits."""
from django.utils import timezone
from django.utils.dateparse import parse_datetime

MAX_MINOR = 10_000_000_000


def lesson_price(rate, minutes):
    # Same integer rounding as Go lessonCharge, including half a kopeck.
    return (rate * minutes + 30) // 60 if rate and minutes else None


def payment_suggestion(student, today):
    last_day = student.get("last_lesson_on") or ""
    actual_minutes = student.get("last_lesson_minutes")
    stamp = student.get("last_school_start_at")
    if stamp:
        day = timezone.localdate(parse_datetime(stamp)).isoformat()
        # Prefer the explicitly recorded CRM meeting if both sources share a date.
        if last_day < day <= today.isoformat():
            last_day, actual_minutes = day, student.get("last_school_minutes")
    package = student.get("billing") == "package"
    usual_minutes = student.get("lesson_minutes")
    minutes = (usual_minutes or actual_minutes) if package else (actual_minutes or usual_minutes)
    count = (student.get("package_lessons") or 1) if package else 1
    rate = student.get("rate_minor") or 0
    unit = lesson_price(rate, minutes)
    total = unit * count if unit else None
    return {"date": last_day or today.isoformat(), "from_lesson": bool(last_day),
            "minutes": minutes, "count": count, "rate": rate, "unit": unit,
            "amount_minor": total if total and total <= MAX_MINOR else None}


def advance_estimate(activity):
    """Estimate at today's terms; no allocation of payments to particular lessons."""
    balance = max(0, activity.get("balance", 0))
    rate, duration = activity.get("rate_minor"), activity.get("lesson_minutes")
    unit = lesson_price(rate, duration)
    if not balance or not unit:
        return None, activity.get("advance_minutes")
    # Price each full meeting with ledger rounding. An exactly prepaid 8 × 45 min
    # must not turn into 7 meetings / 359 min because of fractional kopecks.
    full, rest = divmod(balance, unit)
    minutes = full * duration + min(duration - 1, rest * 60 // rate)
    return full, minutes


def meeting_count(n):
    if n == 0:
        return "Меньше одного занятия"
    if n % 10 == 1 and n % 100 != 11:
        return f"{n} полное занятие"
    if 2 <= n % 10 <= 4 and not 12 <= n % 100 <= 14:
        return f"{n} полных занятия"
    return f"{n} полных занятий"
