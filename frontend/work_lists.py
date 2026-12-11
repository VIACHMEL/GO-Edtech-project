"""Display groupings for already-authorized homework rows. No extra reads or writes."""
def queue_batches(rows, ordered=False):
    if ordered:
        # Keep server chronology, including when a worksheet appears again later.
        from itertools import groupby
        return [{"title": group[0].get("worksheet_title"), "subject": group[0].get("subject"), "rows": group}
                for _, batch in groupby(rows, key=lambda row: row.get("worksheet_id"))
                if (group := list(batch))]
    by_variant = {}
    for row in rows:
        key = ("worksheet", row["worksheet_id"]) if row.get("worksheet_id") else ("title", row.get("worksheet_title"), row.get("subject"))
        group = by_variant.setdefault(key, {"title": row.get("worksheet_title"), "subject": row.get("subject"), "rows": []})
        group["rows"].append(row)
    return list(by_variant.values())


def profile_agenda_groups(rows):
    buckets = {key: [] for key in ("late", "submitted", "scheduled", "undated")}
    for row in rows:
        key = ("submitted" if row.get("attempt_status") in {"submitted", "reviewed"} else
               "late" if row.get("deadline_passed") and row.get("status") == "active" else
               "scheduled" if row.get("local_deadline") else "undated")
        buckets[key].append(row)
    for key in ("late","scheduled"):
        buckets[key].sort(key=lambda row: row["local_deadline"])
    return [{"key": key, "title": title, "rows": buckets[key]} for key, title in (
        ("late", "Срок прошёл"), ("submitted", "Сданные работы"),
        ("scheduled", "Ближайшие сроки"), ("undated", "Без срока сдачи")) if buckets[key]]
