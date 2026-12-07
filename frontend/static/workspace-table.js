(() => {
    const editor = document.querySelector("[data-workspace-table]");
    if (!editor) return;

    const table = editor.querySelector("table");
    const body = table.tBodies[0];
    const headings = table.tHead.rows[0];
    const columns = editor.querySelector('[name="columns"]');
    const controls = editor.querySelector("[data-table-controls]");
    const buttons = Object.fromEntries(
        Array.from(controls.querySelectorAll("[data-table-action]"), button => [button.dataset.tableAction, button])
    );
    const size = editor.querySelector("[data-table-size]");

    function syncControls() {
        const rows = body.rows.length;
        const width = headings.cells.length - 1;
        columns.value = width;
        buttons["add-row"].disabled = rows >= Number(editor.dataset.maxRows);
        buttons["remove-row"].disabled = rows <= 1;
        buttons["add-column"].disabled = width >= Number(editor.dataset.maxColumns);
        buttons["remove-column"].disabled = width <= 1;
        size.textContent = `Размер таблицы: ${rows} × ${width}`;
    }

    function addHeading(row, scope, label) {
        const heading = document.createElement("th");
        heading.scope = scope;
        heading.textContent = label;
        row.append(heading);
    }

    function addCell(row, rowNumber, columnNumber) {
        const input = document.createElement("input");
        input.className = "text-input";
        input.name = "cell";
        input.size = 14;
        input.maxLength = Number(editor.dataset.maxCell);
        input.setAttribute("aria-label", `Строка ${rowNumber}, столбец ${columnNumber}`);
        row.insertCell().append(input);
    }

    buttons["add-row"].addEventListener("click", () => {
        const row = body.insertRow();
        const rowNumber = body.rows.length;
        addHeading(row, "row", rowNumber);
        for (let column = 1; column < headings.cells.length; column++) {
            addCell(row, rowNumber, column);
        }
        syncControls();
        row.querySelector("input").focus();
    });
    buttons["remove-row"].addEventListener("click", () => {
        body.deleteRow(-1);
        syncControls();
        body.rows[body.rows.length - 1].querySelector("input").focus();
    });
    buttons["add-column"].addEventListener("click", () => {
        const column = headings.cells.length;
        addHeading(headings, "col", column);
        Array.from(body.rows).forEach((row, index) => addCell(row, index + 1, column));
        syncControls();
        body.rows[0].cells[column].querySelector("input").focus();
    });
    buttons["remove-column"].addEventListener("click", () => {
        headings.deleteCell(-1);
        for (const row of body.rows) row.deleteCell(-1);
        syncControls();
        body.rows[0].cells[headings.cells.length - 1].querySelector("input").focus();
    });
    syncControls();
    controls.hidden = false;
})();
