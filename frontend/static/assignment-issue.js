(() => {
    const form = document.getElementById("assignment-issue");
    if (!form) return;
    const dialog = document.getElementById("assignment-confirmation");
    const recap = document.getElementById("assignment-issue-summary");
    const preview = document.getElementById("assignment-confirmation-summary");
    const submit = document.getElementById("assignment-review-submit");
    let confirmed = false;

    function update() {
        const selected = form.elements.worksheet_id;
        const option = selected?.selectedOptions?.[0];
        const count = option?.dataset.taskCount || selected?.dataset.taskCount;
        const deadline = form.elements.due_at.value;
        const [year, month, day] = deadline.slice(0, 10).split("-");
        form.querySelector("[data-issue-variant]").textContent = option?.textContent || selected?.dataset.variantTitle || "Выберите вариант";
        form.querySelector("[data-issue-count]").textContent = count || (selected?.value ? "—" : "Выберите вариант");
        form.querySelector("[data-issue-deadline]").textContent = deadline ? `${day}.${month}.${year}, ${deadline.slice(11)}` : "Без срока";
        form.querySelector("[data-issue-recipient]").textContent = form.elements.recipient.selectedOptions[0].textContent;
        form.querySelector("[data-issue-mode]").textContent = form.elements.feedback_mode.selectedOptions[0].textContent;
    }
    form.addEventListener("change", update);
    update();
    if (typeof dialog?.showModal !== "function") return;
    submit.textContent = "Проверить назначение";
    form.addEventListener("submit", event => {
        if (confirmed) return;
        event.preventDefault();
        update();
        const summary = recap.cloneNode(true);
        summary.removeAttribute("id");
        preview.replaceChildren(summary);
        dialog.returnValue = "cancel";
        dialog.showModal();
    });
    dialog.addEventListener("close", () => {
        if (dialog.returnValue !== "confirm") return;
        confirmed = true;
        submit.disabled = true;
        form.requestSubmit();
    });
})();
