// Only independent illustrations are zoomable. Formula images stay in the sentence.
(() => {
    const dialog = document.getElementById("condition-image-preview");
    if (!dialog) return;
    const preview = dialog.querySelector("img");
    const title = dialog.querySelector("h2");
    const add = dialog.querySelector("[data-add-from-preview]");
    let choice;
    for (const img of document.querySelectorAll(".task-condition img.task-figure")) {
        const link = document.createElement("a");
        link.href = img.src; link.className = "condition-figure-link";
        link.setAttribute("aria-label", "Открыть рисунок в полном размере");
        img.replaceWith(link); link.append(img);
        link.addEventListener("click", event => {
            if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey || !dialog.showModal) return;
            event.preventDefault();
            const task = img.closest("article");
            title.textContent = task?.querySelector("[data-task-title]")?.textContent || "Рисунок задания";
            preview.src = img.currentSrc || img.src; preview.alt = img.alt;
            choice = task?.querySelector('input[type="checkbox"][name="task"]');
            if (add) add.hidden = !choice || choice.checked;
            dialog.showModal();
        });
    }
    add?.addEventListener("click", () => { if (choice && !choice.checked) choice.click(); dialog.close(); });
})();
