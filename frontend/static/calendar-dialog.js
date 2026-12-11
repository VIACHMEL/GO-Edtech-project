const lessonDialog = document.querySelector("dialog.calendar-dialog");
if (lessonDialog?.showModal) {
    lessonDialog.showModal();
    lessonDialog.addEventListener("cancel", event => {
        event.preventDefault();
        window.location.assign(lessonDialog.dataset.returnUrl);
    });
}

const lessonForm = document.querySelector(".calendar-lesson-form");
const lessonData = document.getElementById("calendar-lesson-data");
if (lessonForm && lessonData) {
    const data = JSON.parse(lessonData.textContent);
    const { recipient, start_at: start, end_at: end, title } = lessonForm.elements;
    const topic = lessonForm.querySelector("#lesson-topic");
    const editing = lessonForm.dataset.edit === "yes";
    const originalRecipient = recipient.value;
    const originalStart = start.value;
    const originalTitle = title.value;
    const minute = 60000;
    const read = value => Date.parse(value + "Z");
    const format = value => new Date(value).toISOString().slice(0, 16);
    const originalDuration = (read(end.value) - read(start.value)) / minute;
    const durationLabel = lessonForm.querySelector("[data-lesson-duration]");

    function duration() {
        if (editing && recipient.value === originalRecipient && originalDuration > 0) return originalDuration;
        const recent = data.busy.filter(item => item.recipient === recipient.value && item.start < start.value)
            .sort((a, b) => b.start.localeCompare(a.start))[0];
        return recent ? (read(recent.end) - read(recent.start)) / minute : 60;
    }

    function refresh() {
        const minutes = duration();
        durationLabel.textContent = recipient.value ? `Длительность: ${minutes} мин` : "";
        if (start.value) end.value = format(read(start.value) + minutes * minute);
        const person = data.recipients[recipient.value];
        const kind = recipient.value.startsWith("group:") ? "Групповое занятие" : "Индивидуальное занятие";
        const exam = {ege: "ЕГЭ", oge: "ОГЭ"}[person?.exam];
        const base = editing && recipient.value === originalRecipient && originalTitle
            ? originalTitle : [person?.name, kind, exam].filter(Boolean).join(" · ");
        title.value = topic.value.trim()
            ? base.slice(0, 117 - topic.value.trim().length) + " · " + topic.value.trim()
            : base.slice(0, 120);
    }

    for (const name of ["title", "end_at"]) {
        const row = lessonForm.querySelector(`[data-field="${name}"]`);
        if (!row.querySelector(".errorlist")) row.hidden = true;
    }
    topic.closest(".calendar-lesson-options").hidden = false;
    [recipient, start, topic].forEach(input => input.addEventListener("input", refresh));
    lessonForm.querySelectorAll("[data-shift]").forEach(button => button.addEventListener("click", () => {
        if (!originalStart) return;
        start.value = format(read(originalStart) + Number(button.dataset.shift) * minute);
        refresh();
        button.closest("details").open = false;
        start.focus();
    }));
    refresh();

    const windows = document.querySelector(".calendar-free-windows");
    if (windows && data.available) {
        windows.hidden = false;
        const from = windows.querySelector("[data-window-from]");
        const to = windows.querySelector("[data-window-to]");
        const earliest = data.today > data.first ? data.today : data.first;
        for (const field of [from, to]) {
            field.min = earliest;
            field.max = data.last;
        }
        from.value = start.value.slice(0, 10) >= earliest ? start.value.slice(0, 10) : earliest;
        to.value = data.last;
        const list = windows.querySelector("[data-windows-list]");
        const note = windows.querySelector("[data-windows-status]");
        windows.querySelector("[data-find-windows]").addEventListener("click", () => {
            list.replaceChildren();
            const opening = windows.querySelector("[data-window-start]").value;
            const closing = windows.querySelector("[data-window-end]").value;
            const breakField = windows.querySelector("[data-window-break]");
            if (!recipient.value || !from.value || !to.value || !from.validity.valid || !to.validity.valid ||
                from.value > to.value || !opening || !closing || opening >= closing || !breakField.validity.valid) {
                note.textContent = "Выберите получателя и корректный период в открытом календаре.";
                return;
            }
            const padding = Number(breakField.value) * minute;
            const length = duration() * minute;
            const slots = [];
            // Slot values are local wall-clock times encoded without an offset.
            const parts = new Intl.DateTimeFormat("en-GB", {timeZone: lessonForm.dataset.timezone || undefined,
                year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", hourCycle: "h23"
            }).formatToParts(new Date());
            const local = Object.fromEntries(parts.map(({type, value}) => [type, value]));
            const now = read(`${local.year}-${local.month}-${local.day}T${local.hour}:${local.minute}`);
            for (let day = read(from.value + "T00:00"); day <= read(to.value + "T00:00") && slots.length < 6; day += 1440 * minute) {
                const date = format(day).slice(0, 10);
                const finish = read(date + "T" + closing);
                for (let candidate = read(date + "T" + opening); candidate + length <= finish && slots.length < 6; candidate += 15 * minute) {
                    if (candidate <= now || data.busy.some(item => candidate < read(item.end) + padding && candidate + length > read(item.start) - padding)) continue;
                    slots.push(candidate);
                    candidate += length - 15 * minute;
                }
            }
            note.textContent = slots.length ? "Выберите подходящее окно, затем сохраните занятие." : "В этом периоде нет подходящих окон.";
            const label = new Intl.DateTimeFormat("ru", { dateStyle: "medium", timeStyle: "short", timeZone: "UTC" });
            for (const candidate of slots) {
                const button = document.createElement("button");
                button.type = "button";
                button.className = "secondary-button";
                button.textContent = label.format(candidate);
                button.addEventListener("click", () => { start.value = format(candidate); refresh(); start.focus(); });
                list.append(button);
            }
        });
    }
}
