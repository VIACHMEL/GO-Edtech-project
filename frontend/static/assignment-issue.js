(() => {
    const form = document.getElementById("assignment-issue");
    if (!form) return;
    const dialog = document.getElementById("assignment-confirmation");
    const recap = document.getElementById("assignment-issue-summary");
    const preview = document.getElementById("assignment-confirmation-summary");
    const submit = document.getElementById("assignment-review-submit");
    let confirmed = false;

    for (const element of form.querySelectorAll("[data-picker-enhance]")) element.hidden = false;
    const recipient = form.elements.recipient;
    const radios = [...form.querySelectorAll('[name="recipient_kind"]')];
    const groups = [...recipient.querySelectorAll("optgroup")];
    const applyKind = kind => {
        for (const group of groups) {
            group.disabled = group.hidden = !group.querySelector(`option[value^="${kind}:"]`);
        }
        if (!recipient.value.startsWith(kind + ":")) recipient.value = "";
        form.querySelector("[data-recipient-label]").textContent = kind === "student" ? "Ученик" : "Группа";
    };
    const initialKind = recipient.value.split(":")[0] || (recipient.querySelector('option[value^="student:"]') ? "student" : "group");
    for (const radio of radios) {
        radio.checked = radio.value === initialKind;
        radio.disabled = !recipient.querySelector(`option[value^="${radio.value}:"]:not(:disabled)`);
        radio.addEventListener("change", () => {applyKind(radio.value); update();});
    }
    applyKind(initialKind);
    const search = form.querySelector("[data-variant-search]");
    const variants = form.elements.worksheet_id;
    let timer, controller, revision = 0;
    search?.addEventListener("input", () => {
        clearTimeout(timer);
        controller?.abort();
        const generation = ++revision;
        variants.value = "";
        update();
        const status = form.querySelector("[data-picker-status]");
        status.textContent = "Ищем варианты…";
        timer = setTimeout(async () => {
            controller = new AbortController();
            try {
                const url = new URL("/teacher/assignments/", location.origin);
                url.search = new URLSearchParams({new:"1",picker:"variants",q:search.value});
                const response = await fetch(url,{signal:controller.signal});
                if (!response.ok) throw new Error();
                const page = await response.json();
                if (generation !== revision) return;
                const current = variants.value;
                variants.replaceChildren(new Option("Выберите готовый вариант",""));
                for (const item of page.worksheets) {
                    const option = new Option(item.caption, item.id);
                    option.dataset.taskCount = item.task_count ?? "";
                    option.dataset.title = item.title;
                    variants.add(option);
                }
                variants.value = [...variants.options].some(o => o.value === current) ? current : "";
                status.textContent = page.total > page.worksheets.length ? `Первые ${page.worksheets.length} из ${page.total}. Уточните название.` : `Найдено: ${page.total}`;
                update();
            } catch(error) {
                if (generation === revision && error.name !== "AbortError") status.textContent = "Не удалось обновить список. Повторите поиск.";
            }
        }, 200);
    });
    function update() {
        const selected = form.elements.worksheet_id;
        const option = selected?.selectedOptions?.[0];
        const count = option?.dataset.taskCount || selected?.dataset.taskCount;
        const deadline = form.elements.due_at.value;
        const [year, month, day] = deadline.slice(0, 10).split("-");
        form.querySelector("[data-issue-variant]").textContent = option?.dataset.title || selected?.dataset.variantTitle || "Выберите вариант";
        form.querySelector("[data-issue-count]").textContent = count || "—";
        form.querySelector("[data-issue-deadline]").textContent = deadline ? `${day}.${month}.${year}, ${deadline.slice(11)}` : "Без срока";
        form.querySelector("[data-issue-recipient]").textContent = form.elements.recipient.selectedOptions[0].textContent;
        for (const roster of form.querySelectorAll("[data-group-roster]")) roster.hidden = roster.dataset.groupRoster !== recipient.value;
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
        const roster = [...form.querySelectorAll("[data-group-roster]")].find(node => !node.hidden);
        if (roster) preview.append(roster.cloneNode(true));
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
