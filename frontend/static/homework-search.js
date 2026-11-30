const homeworkSearch = document.querySelector("[data-homework-search]");
const homeworkRows = [...document.querySelectorAll("[data-homework-row]")];
if (homeworkSearch && homeworkRows.length) {
    homeworkSearch.hidden = false;
    const empty = document.querySelector("[data-homework-no-results]");
    const input = homeworkSearch.querySelector("input");
    input.addEventListener("input", () => {
        const query = input.value.trim().toLocaleLowerCase("ru");
        let found = false;
        for (const row of homeworkRows) {
            const matches = [...row.cells].slice(0, 2).some(cell => cell.textContent.toLocaleLowerCase("ru").includes(query));
            row.hidden = !matches;
            found ||= matches;
        }
        empty.hidden = found;
    });
}
