for (const toolbar of document.querySelectorAll("[data-row-filter]")) {
    const key = toolbar.dataset.rowFilter;
    const table = document.querySelector(`[data-row-table="${key}"]`);
    if (!table) continue;

    const rows = [...table.querySelectorAll("[data-filter-row]")];
    const search = toolbar.querySelector("[data-row-search]");
    const fields = [...toolbar.querySelectorAll("[data-row-field]")];
    const empty = document.querySelector(`[data-row-empty="${key}"]`);
    const views = [...toolbar.querySelectorAll("[data-record-view]")];
    const normalize = value => value.trim().toLocaleLowerCase("ru");
    const names = rows.map(row => normalize(row.textContent));

    function filterRows() {
        const query = normalize(search?.value ?? "");
        let visible = 0;
        rows.forEach((row, index) => {
            const matches = names[index].includes(query) &&
                fields.every(field => !field.value || field.value === row.dataset[field.dataset.rowField]);
            row.hidden = !matches;
            visible += Number(matches);
        });
        if (empty) empty.hidden = visible > 0 || !rows.length;
    }

    search?.addEventListener("input", filterRows);
    for (const field of fields) field.addEventListener("change", filterRows);
    for (const button of views) {
        button.addEventListener("click", () => {
            table.classList.toggle("ref-list-view", button.dataset.recordView === "list");
            for (const view of views) view.setAttribute("aria-pressed", String(view === button));
        });
    }
}

const review = document.querySelector("[data-review-selection]");
if (review) {
    const choice = document.querySelector("[data-review-all]");
    const count = document.querySelector("[data-review-count]");
    const submit = document.querySelector('button[form="review-selection"]');
    const items = [...review.elements].filter(element => element.name === "item" && !element.disabled);

    function updateReviewSelection() {
        const selected = items.filter(item => item.checked).length;
        count.textContent = items.length ? `Выбрано: ${selected}` : "Для остальных заданий нужна ручная оценка";
        submit.disabled = selected === 0;
        choice.checked = selected === items.length && selected > 0;
        choice.indeterminate = selected > 0 && !choice.checked;
    }

    choice.disabled = items.length === 0;
    choice.addEventListener("change", () => {
        for (const item of items) item.checked = choice.checked;
        updateReviewSelection();
    });
    for (const item of items) item.addEventListener("change", updateReviewSelection);
    updateReviewSelection();
}
