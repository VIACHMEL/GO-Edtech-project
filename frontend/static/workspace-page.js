const pageSearch = document.querySelector("[data-workspace-search]");
pageSearch?.addEventListener("input", () => {
    const query = pageSearch.value.trim().toLocaleLowerCase("ru");
    for (const entry of document.querySelectorAll("[data-workspace-page]")) {
        entry.hidden = !entry.textContent.toLocaleLowerCase("ru").includes(query);
    }
});

const workspaceTabs = document.querySelector(".workspace-document-tabs");
workspaceTabs?.addEventListener("click", event => {
    const selected = event.target.closest("[data-workspace-tab]");
    if (!selected) return;
    for (const tab of workspaceTabs.querySelectorAll("button")) {
        tab.classList.toggle("active", tab === selected);
        tab.setAttribute("aria-pressed", String(tab === selected));
    }
    for (const panel of document.querySelectorAll("[data-workspace-panel]")) {
        panel.hidden = panel.dataset.workspacePanel !== selected.dataset.workspaceTab;
    }
});

const rowSearch = document.querySelector("[data-workspace-row-search]");
const rowSort = document.querySelector("[data-workspace-row-sort]");
const workspaceRows = document.querySelector(".workspace-grid tbody");
if (rowSearch && rowSort && workspaceRows) {
    const originalRows = [...workspaceRows.rows];
    const compare = new Intl.Collator("ru", {numeric: true});
    rowSearch.addEventListener("input", () => {
        const query = rowSearch.value.trim().toLocaleLowerCase("ru");
        for (const row of originalRows) row.hidden = !row.textContent.toLocaleLowerCase("ru").includes(query);
    });
    rowSort.addEventListener("change", () => {
        const rows = [...originalRows];
        if (rowSort.value) {
            const direction = rowSort.value === "asc" ? 1 : -1;
            rows.sort((a, b) => direction * compare.compare(a.cells[1]?.textContent || "", b.cells[1]?.textContent || ""));
        }
        workspaceRows.append(...rows);
    });
}
