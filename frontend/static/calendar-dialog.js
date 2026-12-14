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
    const originalStart = data.original?.start_at || start.value;
    const originalTitle = title.value;
    const minute = 60000;
    const read = value => Date.parse(value + "Z");
    const format = value => new Date(value).toISOString().slice(0, 16);
    const lengthInput = lessonForm.querySelector("#lesson-length");
    let changedLength = false;
    const originalDuration = (read(data.original?.end_at || end.value) - read(data.original?.start_at || start.value)) / minute;
    const durationLabel = lessonForm.querySelector("[data-lesson-duration]");

    function duration() {
        if (changedLength) return lengthInput.validity.valid && lengthInput.value ? Number(lengthInput.value) : 0;
        if (data.slot_minutes && originalDuration > 0) return originalDuration;
        if (editing && recipient.value === originalRecipient && originalDuration > 0) return originalDuration;
        const recent = data.busy.filter(item => item.recipient === recipient.value && item.start < start.value)
            .sort((a, b) => b.start.localeCompare(a.start))[0];
        return recent ? (read(recent.end) - read(recent.start)) / minute : 60;
    }

    function refresh() {
        const minutes = duration();
        if (!changedLength) lengthInput.value = String(minutes);
        durationLabel.textContent = editing ? "Исходную длительность можно изменить." :
            data.slot_minutes ? "Начало и длительность взяты из выбранного окна. Их можно изменить." :
            "Предложено по предыдущему уроку с участником, иначе 60 минут. Можно изменить.";
        if (start.value && minutes > 0 && Number.isFinite(read(start.value) + minutes * minute) &&
            read(start.value) + minutes * minute <= 253402300799000) end.value = format(read(start.value) + minutes * minute);
        else end.value = "";
        checkTime();
        if (editing) {
            const describe = value => value ? value.slice(0, 10).split("-").reverse().join(".") + " " + value.slice(11, 16) : "—";
            lessonForm.querySelector("[data-before]").textContent = describe(originalStart) + " – " + describe(data.original.end_at);
            lessonForm.querySelector("[data-after]").textContent = describe(start.value) + " – " + describe(end.value);
            const submit = lessonForm.querySelector(".planner-actions button");
            if (submit) submit.textContent = start.value !== originalStart || end.value !== data.original.end_at ? "Перенести занятие" : "Сохранить изменения";
        }
        const person = data.recipients[recipient.value];
        const kind = recipient.value.startsWith("group:") ? "Групповое занятие" : "Индивидуальное занятие";
        const exam = {ege: "ЕГЭ", oge: "ОГЭ"}[person?.exam];
        const base = editing && recipient.value === originalRecipient && originalTitle
            ? originalTitle : [person?.name, kind, exam].filter(Boolean).join(" · ");
        title.value = topic.value.trim()
            ? base.slice(0, 117 - topic.value.trim().length) + " · " + topic.value.trim()
            : base.slice(0, 120);
    }

    const warning = lessonForm.querySelector("[data-time-warning]");
    let change = 0;
    async function checkTime() {
        const revision = ++change;
        const day = start.value.slice(0, 10), last = end.value.slice(0, 10);
        warning.hidden = true;
        if (!day || !last) return;
        let busy = data.busy, known = data.available;
        if (!known || day < data.first || last > data.last) {
            try {
                const url = new URL(location.pathname, location.origin);
                url.searchParams.set("availability", day); url.searchParams.set("until", last);
                const res = await fetch(url);
                if (!res.ok) throw new Error();
                const result = await res.json();
                busy = result.busy.filter(item => String(item.id) !== String(lessonForm.elements.lesson_id?.value)); known = true;
            } catch { known = false; }
        }
        if (revision !== change) return;
        const conflicts = busy.filter(item => read(start.value) < read(item.end) && read(end.value) > read(item.start));
        warning.textContent = !known ? "Не удалось проверить пересечения на эти даты." :
            conflicts.length ? "Это время пересекается с занятием «" + conflicts[0].title + "» (" + conflicts[0].start.slice(11,16) + "–" +
                conflicts[0].end.slice(11,16) + "). Можно выбрать другое время." : "";
        warning.hidden = !warning.textContent;
    }
    lengthInput.addEventListener("input", () => { changedLength = true; refresh(); });
    recipient.addEventListener("input", () => { changedLength = false; });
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
        const modes = lessonForm.querySelector(".planner-mode");
        modes.hidden = false;
        function mode(next) {
            windows.hidden = next !== "slots";
            const submit = lessonForm.querySelector('.planner-actions button[type="submit"]');
            if (submit) submit.disabled = next === "slots";
            for (const b of modes.querySelectorAll("button")) b.setAttribute("aria-pressed", String(b.dataset.planMode === next));
            lessonForm.querySelector('[data-field="start_at"]').hidden = next === "slots";
        }
        modes.addEventListener("click", e => { if (e.target.dataset.planMode) mode(e.target.dataset.planMode); });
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
        let search = 0;
        function invalidateSlots() {
            search++;
            list.replaceChildren();
            note.textContent = "";
        }
        for (const field of [windows, recipient, lengthInput, start, modes]) {
            field.addEventListener(field === modes ? "click" : "input", invalidateSlots);
        }
        windows.querySelector("[data-find-windows]").addEventListener("click", async () => {
            const revision = ++search;
            list.replaceChildren();
            const opening = windows.querySelector("[data-window-start]").value;
            const closing = windows.querySelector("[data-window-end]").value;
            const breakField = windows.querySelector("[data-window-break]");
            if (!recipient.value || !from.value || !to.value || !from.validity.valid || !to.validity.valid ||
                from.value > to.value || !opening || !closing || opening >= closing || !breakField.validity.valid) {
                note.textContent = !recipient.value ? "Сначала выберите ученика или группу." :
                    !from.validity.valid || !to.validity.valid || !from.value || !to.value || from.value > to.value ? "Выберите даты внутри открытого периода: от более ранней к поздней." :
                    opening >= closing || !opening || !closing ? "Конец рабочего дня должен быть позже начала." : "Перерыв должен быть от 0 до 120 минут.";
                return;
            }
            const minutes = duration();
            if (!Number.isInteger(minutes) || minutes < 1 || minutes > 1440) {
                note.textContent = "Укажите длительность от 1 до 1440 минут.";
                return;
            }
            const query = new URLSearchParams({
                slots: "1", availability: from.value, until: to.value, open: opening, close: closing,
                minutes: String(minutes), gap: breakField.value || "0"
            });
            note.textContent = "Проверяем расписание…";
            let result;
            try {
                const response = await fetch(location.pathname + "?" + query);
                result = await response.json();
                if (revision !== search) return;
                if (!response.ok || !Array.isArray(result.slots)) {
                    note.textContent = result.error || "Не удалось проверить расписание. Повторите поиск.";
                    return;
                }
            } catch {
                if (revision === search) note.textContent = "Не удалось проверить расписание. Повторите поиск.";
                return;
            }
            const source = result.google ? "Проверены Lentium и основной Google Календарь." : "Проверено расписание Lentium. Google Календарь не подключён.";
            note.textContent = source + (result.slots.length ? " Выберите время занятия." : " Подходящих окон нет.");
            const label = new Intl.DateTimeFormat("ru", { dateStyle: "medium", timeStyle: "short", timeZone: "UTC" });
            for (const candidate of result.slots) {
                const button = document.createElement("button");
                button.type = "button";
                button.className = "secondary-button";
                button.textContent = label.format(read(candidate)) + " – " + format(read(candidate) + minutes * minute).slice(11);
                button.addEventListener("click", () => { changedLength = true; lengthInput.value = String(minutes); start.value = candidate; mode("manual"); refresh(); start.focus(); });
                list.append(button);
            }
        });
    }
}
