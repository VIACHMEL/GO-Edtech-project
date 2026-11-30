const generated = document.getElementById("generated-tasks");

generated?.addEventListener("click", async event => {
    const button = event.target.closest("[data-replace-generated]");
    if (!button || generated.dataset.busy) return;
    const card = button.closest(".pick-task");
    const status = card.querySelector("[role=status]");
    const controls = [...generated.querySelectorAll("button")];
    const enabled = controls.filter(control => !control.disabled);
    generated.dataset.busy = "true";
    enabled.forEach(control => { control.disabled = true; });
    status.textContent = "Подбираем замену…";
    try {
        const excluded = [...generated.querySelectorAll("[data-task-id]")].map(item => Number(item.dataset.taskId));
        const response = await fetch(generated.dataset.pickUrl, {
            method: "POST",
            headers: {
                "Content-Type": "application/json",
                "X-CSRFToken": generated.elements.csrfmiddlewaretoken.value,
            },
            body: JSON.stringify({
                subject: card.dataset.subject,
                exam_type: generated.dataset.exam,
                exclude_task_ids: excluded,
                requirements: [{task_number: Number(card.dataset.number), difficulty: card.dataset.level, count: 1}],
            }),
        });
        const result = await response.json();
        if (!response.ok) throw new Error(result.error);
        const replacement = result.groups[0]?.tasks[0];
        if (!replacement) throw new Error("Подходящей замены нет. Текущее задание сохранено.");
        card.dataset.taskId = replacement.id;
        card.querySelector("input[name=task]").value = replacement.current_version_id + ":" + replacement.subject;
        card.querySelector("h3").textContent = "Задание ID " + replacement.id;
        card.querySelector(".pick-task-level").textContent = replacement.difficulty_label;
        // This fragment is rendered by Django from the Go allowlisted condition.
        card.querySelector("[data-task-preview]").innerHTML = replacement.preview;
        status.textContent = "Задание заменено.";
    } catch (error) {
        status.textContent = error.message || "Не удалось подобрать замену.";
    } finally {
        delete generated.dataset.busy;
        enabled.forEach(control => { control.disabled = false; });
        button.focus();
    }
});
