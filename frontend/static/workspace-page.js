const materialFilters = document.querySelector("[data-material-filters]");
if (materialFilters) {
    const search = materialFilters.querySelector("[data-material-search]");
    const kind = materialFilters.querySelector("[data-material-kind]");
    const empty = document.querySelector("[data-material-empty]");
    const items = [...document.querySelectorAll("[data-material-item]")];

    function filterMaterials() {
        const query = search.value.trim().toLocaleLowerCase("ru");
        for (const item of items) {
            const title = item.querySelector("[data-material-title]").textContent.toLocaleLowerCase("ru");
            item.hidden = !title.includes(query) || Boolean(kind.value && item.dataset.materialItem !== kind.value);
        }
        empty.hidden = items.some(item => !item.hidden);
    }

    materialFilters.hidden = false;
    search.addEventListener("input", filterMaterials);
    kind.addEventListener("change", filterMaterials);
    filterMaterials();
}

const tableFilters = document.querySelector("[data-material-table-filters]");
if (tableFilters) {
    const search = tableFilters.querySelector("[data-workspace-row-search]");
    const sort = tableFilters.querySelector("[data-workspace-row-sort]");
    const empty = document.querySelector("[data-material-row-empty]");
    const body = document.querySelector(".material-content .workspace-grid tbody");
    const originalRows = [...body.rows];
    const compare = new Intl.Collator("ru", {numeric: true});

    tableFilters.hidden = false;
    search.addEventListener("input", () => {
        const query = search.value.trim().toLocaleLowerCase("ru");
        for (const row of originalRows) {
            row.hidden = !row.textContent.toLocaleLowerCase("ru").includes(query);
        }
        empty.hidden = originalRows.some(row => !row.hidden);
    });
    sort.addEventListener("change", () => {
        const rows = [...originalRows];
        if (sort.value) {
            const direction = sort.value === "asc" ? 1 : -1;
            rows.sort((a, b) => direction * compare.compare(a.cells[1].textContent, b.cells[1].textContent));
        }
        body.append(...rows);
    });
}
