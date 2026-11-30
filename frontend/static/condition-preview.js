(() => {
    const dialog = document.getElementById("condition-image-preview");
    if (!dialog) return;
    const preview = dialog.querySelector("img");
    const title = dialog.querySelector("h2");
    const add = dialog.querySelector("[data-add-from-preview]");
    let choice;
    for (const condition of document.querySelectorAll(".task-condition")) {
        for (const image of condition.querySelectorAll("img")) {
            const open = document.createElement("button");
            open.type = "button";
            open.className = "secondary-button condition-enlarge";
            open.textContent = "Увеличить рисунок";
            image.after(open);
            open.addEventListener("click", () => {
                const task = image.closest("article");
                title.textContent = task?.querySelector("[data-task-title]")?.textContent || "Рисунок задания";
                preview.src = image.currentSrc || image.src;
                preview.alt = image.alt;
                choice = task?.querySelector('input[type="checkbox"][name="task"]');
                add.hidden = !choice || choice.checked;
                dialog.showModal();
            });
        }
    }
    add.addEventListener("click", () => {
        if (choice && !choice.checked) choice.click();
        dialog.close();
    });
})();
