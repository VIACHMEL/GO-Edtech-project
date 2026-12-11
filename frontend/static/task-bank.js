(() => {
    const form = document.getElementById("bank-draft");
    const submit = document.getElementById("bank-build");
    const details = document.getElementById("bank-selection");
    const heading = document.getElementById("bank-selection-summary");
    const list = document.getElementById("bank-selection-items");
    const clear = document.getElementById("bank-clear-selection");
    const status = document.getElementById("bank-choice-status");
    const query = document.getElementById("bank-query");
    const filters = document.getElementById("bank-filters");
    const number = document.getElementById("bank-exam-number");
    const subject = filters.elements.subject;
    const exam = filters.elements.exam_type;
    const difficulty = filters.elements.difficulty;
    const difficultyField = difficulty.closest("[data-bank-difficulty]");
    const sort = filters.elements.sort;
    const levelSortOptions = [...sort.querySelectorAll("[data-level-sort]")];
    const subtype = filters.elements.subtype;
    const subtypeSort = sort.querySelector("[data-subtype-sort]");
    const searchButton = filters.querySelector('button[type="submit"]');
    const topics = JSON.parse(document.getElementById("bank-topic-data").textContent);
    let subtypeOptions = JSON.parse(document.getElementById("bank-subtype-data").textContent);
    let facetsLoaded = subtypeOptions.length > 0;
    if (!facetsLoaded) {
        subtypeOptions = [...subtype.options].filter(option => option.value).map(option => ({name: option.value, numbers: number.dataset.number ? [Number(number.dataset.number)] : []}));
    }
    let subtypeRequest = null;
    const isOGEMath = () => subject.value === "math" && exam.value === "oge";
    function renderSubtypes() {
        const selected = subtype.value;
        const show = isOGEMath();
        const options = subtypeOptions.filter(option => !number.value || option.numbers.includes(Number(number.value)) || !option.numbers.length);
        subtype.closest("[data-bank-subtype]").hidden = !show;
        subtype.disabled = !show;
        subtypeSort.hidden = !show || !options.length;
        subtypeSort.disabled = subtypeSort.hidden;
        if (subtypeSort.disabled && sort.value === "subtype") sort.value = "number";
        const placeholder = options.length || !show ? "Все подтипы"
            : facetsLoaded ? "Нет заданий с указанным подтипом" : "Загрузка подтипов…";
        subtype.replaceChildren(new Option(placeholder, ""), ...options.map(option => new Option(option.name, option.name)));
        subtype.value = options.some(option => option.name === selected) ? selected : "";
    }
    function loadSubtypes() {
        if (!isOGEMath() || facetsLoaded || subtypeRequest) return;
        const url = new URL(filters.action);
        url.searchParams.set("facets", "oge-subtypes");
        subtypeRequest = fetch(url, {headers: {Accept: "application/json"}})
            .then(response => { if (!response.ok) throw new Error("Не удалось загрузить подтипы"); return response.json(); })
            .then(data => { subtypeOptions = data.subtype_options; facetsLoaded = true; renderSubtypes(); })
            .catch(error => {
                if (isOGEMath()) {
                    if (!subtype.value) subtype.options[0].text = "Все подтипы";
                    status.textContent = error.message;
                }
            })
            .finally(() => { subtypeRequest = null; });
    }
    function renderFilters(current) {
        const names = topics[subject.value + ":" + exam.value] || [];
        searchButton.disabled = names.length === 0;
        const showDifficulty = names.length > 0 && !(subject.value === "math" && exam.value === "oge");
        difficultyField.hidden = !showDifficulty;
        difficulty.disabled = !showDifficulty;
        if (!showDifficulty) {
            difficulty.value = "";
            if (levelSortOptions.some(option => option.value === sort.value)) sort.value = "number";
        }
        for (const option of levelSortOptions) {
            option.hidden = !showDifficulty;
            option.disabled = !showDifficulty;
        }

        number.disabled = names.length === 0;
        number.replaceChildren(new Option("Все номера", ""));
        for (const [index, title] of names.entries()) {
            number.append(new Option("№ " + (index + 1) + " · " + title, index + 1));
        }
        if (current && ![...number.options].some(option => option.value === current)) {
            number.append(new Option("№ " + current, current));
        }
        number.value = current;
        renderSubtypes();
        loadSubtypes();
    }
    renderFilters(number.dataset.number);
    for (const field of [subject, exam]) {
        field.addEventListener("change", () => {
            if (subtype) subtype.value = "";
            renderFilters("");
        });
    }
    number.addEventListener("change", () => {
        renderSubtypes();
    });
    subtype.addEventListener("change", () => {
        const choice = subtypeOptions.find(option => option.name === subtype.value);
        if (choice?.numbers.length === 1 && !choice.numbers.includes(Number(number.value))) {
            number.value = String(choice.numbers[0]);
            renderSubtypes();
        }
    });
    const entries = [...form.querySelectorAll("[data-bank-task]")].map(card => ({
        card,
        checkbox: card.querySelector('input[name="task"]'),
        text: card.textContent.toLocaleLowerCase("ru"),
        id: card.dataset.bankTask,
        label: card.querySelector("[data-bank-label]").textContent.trim(),
    }));
    const selectionLimit = 100;
    const storageKey = "go-edtech:bank-selection:" + form.dataset.teacherId + ":v1";
    let selected = loadSelection();
    let saving = false;

    function subjectOf(value) {
        return value.slice(value.indexOf(":") + 1);
    }

    function loadSelection() {
        const items = new Map();
        try {
            const stored = JSON.parse(sessionStorage.getItem(storageKey) || "[]");
            if (!Array.isArray(stored)) return items;
            for (const entry of stored.slice(0, selectionLimit)) {
                if (!entry || typeof entry.id !== "string" || !/^[1-9][0-9]{0,18}$/.test(entry.id) ||
                    typeof entry.value !== "string" || !/^[1-9][0-9]{0,18}:[^:]+$/.test(entry.value) ||
                    typeof entry.label !== "string") continue;
                const first = items.values().next().value;
                if (!first || subjectOf(first.value) === subjectOf(entry.value)) items.set(entry.id, entry);
            }
        } catch { /* A blocked or corrupt storage entry starts with an empty selection. */ }
        return items;
    }

    function writeSelection() {
        try {
            if (selected.size) sessionStorage.setItem(storageKey, JSON.stringify([...selected.values()]));
            else sessionStorage.removeItem(storageKey);
            return true;
        } catch {
            return false;
        }
    }

    function renderSelection() {
        details.hidden = selected.size === 0;
        heading.textContent = "Выбранные задания · " + selected.size;
        list.replaceChildren();
        for (const task of selected.values()) {
            const row = document.createElement("li");
            const label = document.createElement("span");
            label.textContent = task.label;
            const remove = document.createElement("button");
            remove.type = "button";
            remove.className = "secondary-button";
            remove.textContent = "Убрать";
            remove.setAttribute("aria-label", "Убрать " + task.label);
            remove.disabled = saving;
            remove.addEventListener("click", () => {
                selected.delete(task.id);
                selectionChanged();
                (selected.size ? heading : searchButton).focus();
            });
            row.append(label, remove);
            list.append(row);
        }
        for (const entry of entries) {
            entry.checkbox.checked = selected.has(entry.id);
            entry.checkbox.disabled = saving;
        }
        clear.disabled = saving;
        submit.disabled = saving || selected.size === 0;
        submit.textContent = saving ? "Сохраняем…" : selected.size
            ? "Собрать вариант · " + selected.size : "Собрать вариант";
        form.setAttribute("aria-busy", String(saving));
    }

    function selectionChanged() {
        status.textContent = writeSelection()
            ? "Выбрано заданий: " + selected.size
            : "Браузер ограничил хранилище. Выбор доступен на этой странице.";
        renderSelection();
    }

    for (const entry of entries) {
        entry.checkbox.addEventListener("change", () => {
            if (!entry.checkbox.checked) {
                selected.delete(entry.id);
            } else {
                const first = selected.values().next().value;
                if (first && subjectOf(first.value) !== subjectOf(entry.checkbox.value)) {
                    entry.checkbox.checked = false;
                    status.textContent = "Для одного варианта выберите задания одного предмета.";
                    return;
                }
                if (selected.size >= selectionLimit) {
                    entry.checkbox.checked = false;
                    status.textContent = "В вариант можно добавить до 100 заданий.";
                    return;
                }
                selected.set(entry.id, {id: entry.id, value: entry.checkbox.value, label: entry.label});
            }
            selectionChanged();
        });
    }
    clear.addEventListener("click", () => {
        selected.clear();
        selectionChanged();
        searchButton.focus();
    });
    form.addEventListener("submit", async event => {
        event.preventDefault();
        if (saving || !selected.size) return;
        const body = new FormData(form);
        body.delete("task");
        for (const task of selected.values()) body.append("task", task.value);
        saving = true;
        status.textContent = "";
        renderSelection();
        try {
            const response = await fetch(form.action, {method: "POST", headers: {Accept: "application/json"}, body});
            const result = await response.json();
            if (!response.ok) {
                status.textContent = response.status === 401
                    ? "Сессия закончилась. Войдите снова и откройте банк в этой вкладке."
                    : result.error;
                return;
            }
            selected.clear();
            writeSelection();
            saving = false;
            window.location.assign(result.draft_url);
        } catch {
            status.textContent = "Не удалось подтвердить сохранение. Выбор остался доступен.";
        } finally {
            saving = false;
            renderSelection();
        }
    });

    if (query && entries.length) {
        const summary = document.getElementById("bank-summary");
        const empty = document.getElementById("bank-no-matches");
        const filterPage = () => {
            const term = query.value.trim().toLocaleLowerCase("ru");
            let visible = 0;
            for (const {card, text} of entries) {
                card.hidden = !text.includes(term);
                if (!card.hidden) visible += 1;
            }
            summary.textContent = term ? `Найдено на странице ${visible} из ${entries.length}` : `Заданий на странице: ${entries.length}`;
            empty.hidden = visible > 0;
        };
        query.addEventListener("input", filterPage);
        filterPage();
    }
    window.addEventListener("pageshow", event => {
        if (event.persisted) {
            selected = loadSelection();
            renderSelection();
        }
    });
    window.addEventListener("beforeunload", event => {
        if (saving) event.preventDefault();
    });
    renderSelection();
})();
