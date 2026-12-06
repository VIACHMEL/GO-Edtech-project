for (const toolbar of document.querySelectorAll("[data-homework-tools]")) {
    const key = toolbar.dataset.homeworkTools;
    const table = document.querySelector(`[data-row-table="${key}"]`);
    const body = table.tBodies[0];
    const search = toolbar.querySelector("[data-row-search]");
    const deadline = toolbar.querySelector("[data-homework-deadline]");
    const sorter = toolbar.querySelector("[data-homework-sort]");
    const states = [...toolbar.querySelectorAll("[data-homework-state]")];
    const views = [...toolbar.querySelectorAll("[data-record-view]")];
    const empty = document.querySelector(`[data-row-empty="${key}"]`);
    const normalize = value => value.trim().toLocaleLowerCase("ru");
    const rows = [...body.querySelectorAll("[data-filter-row]")].map(row => ({
        row,
        searchText: normalize([
            row.dataset.title ?? "",
            ...[...row.querySelectorAll("[data-homework-name]")].map(name => name.dataset.homeworkName),
        ].join(" ")),
    }));

    function filterRows() {
        const query = normalize(search.value);
        const state = states.find(button => button.getAttribute("aria-pressed") === "true")?.dataset.homeworkState;
        let visible = 0;
        for (const { row, searchText } of rows) {
            const matches = searchText.includes(query) &&
                (!state || row.dataset.state === state) &&
                (!deadline?.value || row.dataset.deadline === deadline.value);
            row.hidden = !matches;
            visible += Number(matches);
        }
        empty.hidden = visible > 0 || !rows.length;
    }

    search.addEventListener("input", filterRows);
    deadline?.addEventListener("change", filterRows);
    sorter?.addEventListener("change", () => {
        const ordered = [...rows];
        if (sorter.value === "old") ordered.reverse();
        if (sorter.value === "name") {
            ordered.sort((first, second) => first.row.dataset.title.localeCompare(second.row.dataset.title, "ru"));
        }
        ordered.forEach(({ row }, index) => {
            row.classList.toggle("homework-highlight", index === 0);
            body.append(row);
        });
    });
    for (const button of states) button.addEventListener("click", () => {
        for (const state of states) state.setAttribute("aria-pressed", String(state === button));
        filterRows();
    });
    for (const button of views) button.addEventListener("click", () => {
        table.classList.toggle("ref-list-view", button.dataset.recordView === "list");
        for (const view of views) view.setAttribute("aria-pressed", String(view === button));
    });
    filterRows();
}

for (const form of document.querySelectorAll(".homework-server-filters")) {
    form.addEventListener("change", () => form.requestSubmit());
}

const homeworkMenus = [...document.querySelectorAll(".homework-row-menu")];
for (const menu of homeworkMenus) menu.addEventListener("toggle", () => {
    if (!menu.open) return;
    for (const other of homeworkMenus) {
        if (other !== menu) other.open = false;
    }
    const surface = menu.closest(".homework-list-scroll");
    if (surface) {
        const popup = menu.querySelector(".homework-menu-popup");
        const boundary = surface.getBoundingClientRect();
        const trigger = menu.getBoundingClientRect();
        menu.classList.toggle("homework-menu-up", boundary.bottom - trigger.bottom < popup.offsetHeight &&
            trigger.top - boundary.top > boundary.bottom - trigger.bottom);
    }
});
if (homeworkMenus.length) {
    document.addEventListener("click", event => {
        for (const menu of homeworkMenus) {
            if (!menu.contains(event.target) || event.target.closest("[data-open-dialog]")) menu.open = false;
        }
    });
    document.addEventListener("keydown", event => {
        if (event.key !== "Escape") return;
        const open = homeworkMenus.find(menu => menu.open);
        if (open) {
            open.open = false;
            open.querySelector("summary").focus();
        }
    });
}
