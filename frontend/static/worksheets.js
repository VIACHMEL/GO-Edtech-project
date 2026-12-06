const worksheetFilters = document.querySelector("[data-worksheet-filters]");
worksheetFilters?.addEventListener("change", event => {
    if (event.target instanceof HTMLSelectElement) worksheetFilters.requestSubmit();
});

const worksheetTable = document.querySelector('[data-row-table="variants"]');
const chooseWorksheets = worksheetTable?.querySelector("[data-worksheet-select-all]");
const worksheetArchive = document.getElementById("worksheet-archive-selection");
if (worksheetArchive && chooseWorksheets) {
    const choices = [...worksheetArchive.elements].filter(field => field.name === "worksheet" && !field.disabled);
    const bar = document.querySelector("[data-worksheet-selection-bar]");
    const summary = bar.querySelector("[data-worksheet-selection-count]");

    function updateWorksheetSelection() {
        let selected = 0;
        for (const choice of choices) {
            choice.closest("tr").classList.toggle("ref-selected-row", choice.checked);
            selected += Number(choice.checked);
        }
        bar.hidden = selected === 0;
        summary.textContent = `Выбрано: ${selected}`;
        chooseWorksheets.checked = selected === choices.length && selected > 0;
        chooseWorksheets.indeterminate = selected > 0 && !chooseWorksheets.checked;
    }

    chooseWorksheets.disabled = choices.length === 0;
    chooseWorksheets.addEventListener("change", () => {
        for (const choice of choices) choice.checked = chooseWorksheets.checked;
        updateWorksheetSelection();
    });
    for (const choice of choices) choice.addEventListener("change", updateWorksheetSelection);
    updateWorksheetSelection();
}

const worksheetSort = worksheetTable?.querySelector("[data-worksheet-sort]");
if (worksheetSort) {
    const list = worksheetTable.tBodies[0];
    const rows = [...list.querySelectorAll("tr[data-updated]")];
    const column = worksheetSort.closest("th");
    const arrow = worksheetSort.querySelector("span");
    worksheetSort.disabled = rows.length < 2;
    worksheetSort.addEventListener("click", () => {
        const ascending = column.getAttribute("aria-sort") === "descending";
        const direction = ascending ? 1 : -1;
        const sorted = rows.slice().sort((first, second) => {
            const firstDate = Date.parse(first.dataset.updated) || 0;
            const secondDate = Date.parse(second.dataset.updated) || 0;
            return direction * (firstDate - secondDate);
        });
        column.setAttribute("aria-sort", ascending ? "ascending" : "descending");
        arrow.textContent = ascending ? "↑" : "↓";
        list.append(...sorted);
    });
}
