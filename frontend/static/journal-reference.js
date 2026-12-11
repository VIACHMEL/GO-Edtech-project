for (const popover of document.querySelectorAll(".journal-menu[popover]")) {
    const trigger = document.querySelector(`[popovertarget="${popover.id}"]`);
    const search = popover.querySelector("[data-journal-menu-search]");
    popover.addEventListener("toggle", () => {
        if (!popover.matches(":popover-open")) return;
        const bounds = trigger.getBoundingClientRect();
        const below = bounds.bottom + popover.offsetHeight + 12 <= innerHeight;
        popover.style.inset = "auto";
        popover.style.margin = "0";
        popover.style.left = `${Math.max(8, Math.min(bounds.left, innerWidth - popover.offsetWidth - 8))}px`;
        popover.style.top = `${Math.max(8, below ? bounds.bottom + 5 : bounds.top - popover.offsetHeight - 5)}px`;
        if (search) {
            search.value = "";
            search.dispatchEvent(new Event("input"));
            search.focus();
        } else {
            (popover.querySelector("[aria-current]") || popover.querySelector("button"))?.focus();
        }
    });
    search?.addEventListener("input", () => {
        const query = search.value.trim().toLocaleLowerCase("ru");
        for (const option of popover.querySelectorAll("[data-menu-option]")) {
            option.hidden = !option.textContent.toLocaleLowerCase("ru").includes(query);
        }
    });
}

const terms = document.querySelector("#journal-terms");
if (terms) {
    terms.addEventListener("toggle", () => {
        if (terms.matches(":popover-open")) terms.querySelector("[data-terms-focus]").focus();
        else document.querySelector('button[popovertarget="journal-terms"]:not([popovertargetaction])')?.focus();
    });
    terms.querySelector("[data-terms-cancel]").addEventListener("click", () => {
        terms.querySelector("form").reset();
        terms.hidePopover();
    });
}
for (const input of document.querySelectorAll(".journal-file-picker input")) {
    input.addEventListener("change", () => {
        input.parentElement.querySelector("[data-file-name]").textContent = input.files[0]?.name || "Файл не выбран";
    });
}
for (const popover of document.querySelectorAll("[data-journal-open]")) popover.showPopover();

const journalTable = document.querySelector("[data-journal-table]");
if (journalTable) {
    const table = journalTable.querySelector("table");
    const calendar = document.querySelector("[data-journal-calendar]");
    const views = [...document.querySelectorAll("[data-journal-view]")];
    const entries = [...document.querySelectorAll("[data-journal-select]")];
    const all = document.querySelector("[data-journal-all]");
    const bulk = document.querySelector("#journal-bulk");
    const count = document.querySelector("[data-journal-count]");

    function syncSelection() {
        if (!bulk) return;
        const visible = entries.filter(entry => !entry.closest("tr").hidden);
        const selected = entries.filter(entry => entry.checked).length;
        const filtered = visible.filter(entry => entry.checked).length;
        bulk.hidden = selected === 0 || !calendar.hidden;
        count.textContent = `Выбрано: ${selected}`;
        all.checked = visible.length > 0 && filtered === visible.length;
        all.indeterminate = filtered > 0 && !all.checked;
    }

    function selectView(button) {
        const view = button.dataset.journalView;
        journalTable.hidden = view === "calendar";
        calendar.hidden = !journalTable.hidden;
        table.classList.toggle("ref-list-view", view === "list");
        for (const item of views) item.setAttribute("aria-pressed", String(item === button));
        syncSelection();
    }

    for (const button of views) button.addEventListener("click", () => selectView(button));
    for (const lesson of calendar.querySelectorAll("[data-lesson-target]")) {
        lesson.addEventListener("click", () => selectView(views[0]));
    }
    const refresh = () => {
        for (const lesson of calendar.querySelectorAll("[data-lesson-target]")) {
            lesson.hidden = document.getElementById(lesson.dataset.lessonTarget).hidden;
        }
        const rows = [...table.querySelectorAll("[data-filter-row]:not([hidden])")];
        const done = rows.filter(row => ["completed", "trial"].includes(row.dataset.status));
        const values = {
            done: done.length,
            time: (done.reduce((sum, row) => sum + Number(row.dataset.minutes), 0) / 60).toLocaleString("ru", {maximumFractionDigits: 2}) + " ч",
            paid: rows.filter(row => row.dataset.payment === "paid").length,
            scheduled: rows.filter(row => row.dataset.status === "planned").length
        };
        for (const metric of document.querySelectorAll("[data-journal-metric]")) metric.textContent = values[metric.dataset.journalMetric];
        syncSelection();
    };
    refresh();
    const filters = document.querySelector('[data-row-filter="journal"]');
    filters.addEventListener("input", refresh);
    filters.addEventListener("change", refresh);
    for (const entry of entries) entry.addEventListener("change", syncSelection);
    all?.addEventListener("change", () => {
        for (const entry of entries) {
            if (!entry.closest("tr").hidden) entry.checked = all.checked;
        }
        syncSelection();
    });
}
