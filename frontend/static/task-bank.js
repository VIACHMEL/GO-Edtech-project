(() => {
    const form = document.getElementById("bank-draft");
    const submit = document.getElementById("bank-build");
    const details = document.getElementById("bank-selection");
    const heading = document.getElementById("bank-selection-summary");
    const list = document.getElementById("bank-selection-items");
    const clear = document.getElementById("bank-clear-selection");
    const status = document.getElementById("bank-choice-status");
    const subtypeQuery = document.getElementById("subtype-query");
    const basket = document.getElementById("bank-basket");
    const hint = document.getElementById("bank-filter-hint");
    let availability = null;
    const available = (s,e) => availability?.filter(row => row.subject === s && row.exam_type === e);
    const sum = rows => rows.reduce((a,r) => a+r.count,0);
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
        const term = subtypeQuery.value.trim().toLocaleLowerCase("ru");
        const options = subtypeOptions.filter(option => (!number.value || option.numbers.includes(Number(number.value)) || !option.numbers.length)
            && (!term || option.name.toLocaleLowerCase("ru").includes(term) || option.name === selected));
        subtypeQuery.closest("label").hidden = !show;
        subtypeQuery.closest("[data-subtype-box]").hidden = !show;
        subtype.closest("[data-bank-subtype]").hidden = !show;
        subtype.disabled = !show;
        subtypeSort.hidden = !show || !options.length;
        subtypeSort.disabled = subtypeSort.hidden;
        if (subtypeSort.disabled && sort.value === "subtype") sort.value = "number";
        const placeholder = options.length || !show ? "Все подтипы"
            : facetsLoaded ? (term ? "Подтип не найден" : "Нет заданий с указанным подтипом") : "Загрузка подтипов…";
        subtype.replaceChildren(new Option(placeholder,""));
        if (!number.value && options.length) {
            const groups=new Map();
            for(const item of options){
                const label=item.numbers.length===1?"Задание "+item.numbers[0]:item.numbers.length?"Номера "+item.numbers.join(", "):"Другие подтипы";
                if(!groups.has(label))groups.set(label,[]);
                groups.get(label).push(item);
            }
            for(const [label,items] of [...groups].sort((a,b)=>a[1][0].numbers[0]-b[1][0].numbers[0])){
                const group=document.createElement("optgroup");group.label=label;
                group.append(...items.map(item=>new Option(item.name,item.name)));subtype.append(group);
            }
        } else subtype.append(...options.map(item=>new Option(item.name,item.name)));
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
        searchButton.disabled = false;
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
        const availableRows = available(subject.value,exam.value);
        const numbers = availableRows ? [...new Set(availableRows.map(r=>r.number))] : names.map((_,i)=>i+1);
        for (const n of numbers) {
            const count = availableRows ? " (" + sum(availableRows.filter(r=>r.number===n)) + ")" : "";
            number.append(new Option(["№ " + n, names[n-1]].filter(Boolean).join(" · ") + count, n));
        }
        if (current && ![...number.options].some(option => option.value === current)) {
            number.append(new Option("№ " + current, current));
        }
        number.value = current;
        renderSubtypes();
        loadSubtypes();
    }
    subtypeQuery.addEventListener("input", renderSubtypes);
    renderFilters(number.dataset.number);
    fetch(filters.action + "?facets=availability", {headers:{Accept:"application/json"}}).then(r=>r.ok?r.json():null).then(data=>{
        if (!Array.isArray(data?.numbers)) return;
        availability=data.numbers;
        for(const [select,other,axis,otherAxis] of [[subject,exam,"subject","exam_type"],[exam,subject,"exam_type","subject"]]){
            for(const opt of select.options)if(opt.value){
                const rows=availability.filter(r=>r[axis]===opt.value&&(!other.value||r[otherAxis]===other.value));
                opt.text += " · " + (rows.length?sum(rows):"пока нет задач");
            }
        }
        const empty=document.querySelector("[data-catalog-empty]");
        if(empty && subject.value && exam.value && !filters.elements.q.value && !new URLSearchParams(location.search).has("id") && !available(subject.value,exam.value).length)
            empty.textContent="В этом разделе пока нет заданий.";
        for (const tag of document.querySelectorAll("[data-count-pair]")) {
            const [s,e]=tag.dataset.countPair.split(":");
            const count=sum(available(s,e));
            tag.textContent += count ? " · Заданий: " + count : " · Пока нет заданий";
        }
        renderFilters(number.value);
    }).catch(()=>{hint.textContent="Не удалось загрузить количество заданий. Поиск по банку по-прежнему доступен.";});
    filters.addEventListener("change", event=>{
        if (event.target === subtypeQuery || !(event.target instanceof HTMLSelectElement)) return;
        if (subject.value && exam.value) filters.requestSubmit();
        else {
            form.hidden=true; document.querySelectorAll('nav[aria-label="Страницы банка заданий"]').forEach(nav=>nav.hidden=true);
            hint.textContent = "Для раздела выберите экзамен и предмет. Для поиска по всему банку введите текст.";
        }
    });
    filters.addEventListener("submit", event=>{
        if (!(subject.value && exam.value) && !filters.elements.q.value.trim()) {
            event.preventDefault(); hint.textContent="Выберите экзамен и предмет или введите текст для поиска.";
        }
    });
    for (const field of [subject, exam]) {
        field.addEventListener("change", () => {
            if (subtype) subtype.value = "";
            subtypeQuery.value = ""; renderFilters("");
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
        id: card.dataset.bankTask,
        label: [...new Set([card.querySelector("[data-bank-label]").textContent.trim().replace(/\s+/g," "),card.querySelector("[data-task-title]").dataset.topic,card.querySelector("[data-task-title]").textContent].filter(Boolean))].join(" · "),
    }));
    const reading=document.getElementById("bank-reading");
    if (reading) {
        reading.hidden=false;
        const conditions=[...form.querySelectorAll(".catalog-condition")];
        function syncReading() {
            const all=conditions.every(d=>d.open);
            reading.textContent=all?"Свернуть все условия":"Развернуть все условия";reading.setAttribute("aria-pressed",String(all));
        }
        reading.addEventListener("click",()=>{const open=!conditions.every(d=>d.open);for(const d of conditions)d.open=open;syncReading();});
        for(const d of conditions)d.addEventListener("toggle",syncReading);syncReading();
    }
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
        basket.hidden = details.hidden = selected.size === 0;
        basket.textContent = "Выбрано: " + selected.size;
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

    basket.addEventListener("click",()=>{ details.open=true; heading.focus(); details.scrollIntoView({block:"start"}); });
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
