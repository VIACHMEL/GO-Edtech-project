(() => {
    const form = document.getElementById("assignment-issue");
    if (!form) return;
    function update() {
        const selected = form.elements.worksheet_id;
        const count = selected?.selectedOptions?.[0]?.dataset.taskCount || selected?.dataset.taskCount;
        form.querySelector("[data-issue-count]").textContent = count || "Выберите вариант";
        form.querySelector("[data-issue-recipient]").textContent = form.elements.recipient.selectedOptions[0].textContent;
        form.querySelector("[data-issue-mode]").textContent = form.elements.feedback_mode.selectedOptions[0].textContent;
    }
    form.addEventListener("change", update);
    update();
})();
