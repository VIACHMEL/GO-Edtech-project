const builderData = JSON.parse(document.getElementById("builder-data").textContent);
const bankTasks = new Map(builderData.tasks.map(task => [String(task.id), task]));
const replacementMarks = new Set();
const titleInput = document.getElementById("variant-title");
const selectedList = document.getElementById("selected-tasks");
const builderStatus = document.getElementById("builder-status");
const publishForm = document.getElementById("builder-publish");
const maxAttempts = publishForm.elements.max_attempts;
const saveButton = document.getElementById("builder-save");
const resetButton = document.getElementById("builder-reset");
const importButton = document.getElementById("builder-import");
const replacementPanel = document.getElementById("builder-replacement");
const replacementMessage = document.getElementById("builder-replacement-message");
const replacementForm = document.getElementById("builder-replacement-search");
const replacementPreview = document.getElementById("builder-replacement-preview");
const replacementCandidates = document.getElementById("builder-replacement-candidates");
const autoPanel = document.getElementById("builder-auto-panel");
const autoForm = document.getElementById("builder-auto-replace");
const autoOpen = document.getElementById("builder-auto-open");
const autoSummary = document.getElementById("builder-auto-summary");
const autoStatus = document.getElementById("builder-auto-status");
const draftKey = "go-edtech:builder:" + builderData.user_id + ":v2";
let worksheetId = builderData.worksheet_id;
let revision = builderData.revision;
let selected = structuredClone(builderData.selected_tasks);
let busy = false;
let importedLegacy = false;
let replacementIndex = null;
let lookedUpTask = null;
maxAttempts.value = builderData.max_attempts;

function snapshot() {
    return JSON.stringify({title: titleInput.value, attempts: maxAttempts.value, selected});
}
let savedSnapshot = snapshot();
function dirty() { return snapshot() !== savedSnapshot; }
function changed() { builderStatus.textContent = dirty() ? "Есть несохранённые изменения" : "Изменений нет"; }
function titleOf(task) {
    return "№ " + task.task_number + (task.topic_label ? " · " + task.topic_label : "");
}
function syncAutoButton() {
    autoOpen.disabled = busy || replacementMarks.size === 0;
    autoOpen.textContent = "Заменить выбранные" + (replacementMarks.size ? " · " + replacementMarks.size : "");
    autoSummary.textContent = "Подберём задания с теми же номерами. Исходное задание останется в варианте, если совпадение не найдено.";
}
function taskButton(label, action, index, disabled) {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "secondary-button";
    button.textContent = label;
    button.dataset.action = action;
    button.dataset.index = index;
    button.disabled = disabled;
    return button;
}
function renderSelectedTasks() {
    const replacing = replacementIndex !== null;
    if (!replacing && replacementPanel.open) replacementPanel.close();
    replacementPreview.hidden = !replacing || !lookedUpTask;
    replacementMessage.textContent = replacing
        ? "Выберите в банке задание взамен позиции № " + (replacementIndex + 1) + "." : "";
    selectedList.replaceChildren();
    selected.forEach((task, index) => {
        const row = document.createElement("li");
        row.className = "selected-task";
        const content = document.createElement("div");
        const title = document.createElement("h3");
        title.textContent = titleOf(task);
        const prompt = document.createElement("p");
        prompt.textContent = [task.subject_label || task.subject, task.exam_label].filter(Boolean).join(" · ");
        prompt.className = "bank-meta";
        const id = document.createElement("span");
        id.className = "bank-meta builder-row-id";
        id.textContent = task.id;
        const level = document.createElement("span");
        level.className = "grading-status builder-row-level";
        level.textContent = task.difficulty_label || "Не указана";
        if (task.difficulty === "base") level.classList.add("is-correct");
        const controls = document.createElement("div");
        controls.className = "task-controls";
        const extras = document.createElement("details");
        const extraLabel = document.createElement("summary");
        extraLabel.className = "secondary-button";
        extraLabel.textContent = "Ещё";
        const extraButtons = document.createElement("div");
        extraButtons.className = "review-actions";
        extraButtons.append(taskButton("Выше", "up", index, index === 0 || busy),
            taskButton("Ниже", "down", index, index === selected.length - 1 || busy),
            taskButton("Удалить", "remove", index, busy));
        extras.append(extraLabel, extraButtons);
        controls.append(taskButton("Заменить вручную", "replace", index, busy), extras);
        const mark = document.createElement("input");
        mark.type = "checkbox";
        mark.value = String(task.id);
        mark.dataset.replacementMark = "";
        mark.checked = replacementMarks.has(mark.value);
        mark.disabled = busy;
        mark.setAttribute("aria-label", "Выбрать для замены · " + titleOf(task));
        content.append(title, prompt);
        row.append(mark, content, id, level, controls);
        selectedList.append(row);
    });
    document.getElementById("builder-empty").hidden = selected.length !== 0;
    const difficultyScale = ["base", "advanced", "high"];
    const levels = selected.map(task => difficultyScale.indexOf(task.difficulty)).filter(index => index >= 0);
    const average = levels.length ? Math.round(levels.reduce((sum, level) => sum + level, 0) / levels.length) : -1;
    const levelLabel = ["Базовая", "Средняя", "Высокая"][average] || "Не определена";
    document.getElementById("builder-summary").textContent = selected.length + " заданий · Сложность: " + levelLabel;
    syncAutoButton();
    autoForm.querySelector("button").disabled = busy;
    replacementForm.querySelector("button[type='submit']").disabled = busy;
    for (const button of document.querySelectorAll("[data-add-task]")) {
        const added = selected.some(task => String(task.id) === button.dataset.addTask);
        const candidate = bankTasks.get(button.dataset.addTask);
        const unavailable = replacing && candidate?.subject !== selected[replacementIndex].subject;
        button.disabled = busy || added || unavailable;
        button.textContent = added ? "Добавлено" : replacing ? "Выбрать взамен" : "Добавить";
    }
    saveButton.disabled = busy;
    resetButton.disabled = busy;
    importButton.disabled = busy;
    titleInput.disabled = busy;
    maxAttempts.disabled = busy;
    publishForm.querySelector("button").disabled = busy || !selected.length;
}
function replacePosition(index, task) {
    const previous = selected[index];
    replacementMarks.delete(String(previous.id));
    selected[index] = {...task, task_version_id: task.current_version_id, max_score: previous.max_score ?? "1.00", settings: {}};
}

function canReplace(index, task) {
    return task && selected[index]?.subject === task.subject && !selected.some(item => item.id === task.id);
}
function validateSelection() {
    const subject = selected[0]?.subject;
    const title = titleInput.value.trim();
    if (!title || [...title].length > titleInput.maxLength || !subject ||
        selected.length > 100 || selected.some(task => task.subject !== subject ||
            !Number.isSafeInteger(task.task_version_id) || task.task_version_id <= 0) ||
        !maxAttempts.checkValidity()) {
        throw new Error("Укажите название, лимит попыток и от 1 до 100 заданий одного предмета.");
    }
    return subject;
}
async function saveDraft(publish) {
    if (busy) return;
    try {
        const subject = validateSelection();
        const payload = { worksheet_id: worksheetId, expected_revision: revision,
            title: titleInput.value.trim(), subject, max_attempts: Number(maxAttempts.value), publish,
            items: selected.map(task => ({task_version_id: task.task_version_id,
                max_score: task.max_score ?? "1.00", settings: task.settings ?? {}})) };
        replacementIndex = null;
        lookedUpTask = null;
        busy = true;
        renderSelectedTasks();
        builderStatus.textContent = "Сохраняем вариант…";
        const response = await fetch("/teacher/builder/save/", {
            method: "POST", headers: {"Content-Type": "application/json",
                "X-CSRFToken": publishForm.querySelector("[name=csrfmiddlewaretoken]").value},
            body: JSON.stringify(payload),
        });
        if (!response.ok) {
            if (response.status === 409) throw new Error("Черновик изменён в другой вкладке или уже опубликован. Ваши изменения остались на странице; откройте сохранённый вариант отдельно.");
            throw new Error("Не удалось сохранить вариант. Изменения остались на странице; попробуйте ещё раз.");
        }
        const saved = await response.json();
        worksheetId = saved.id;
        revision = saved.revision;
        titleInput.value = saved.title;
        savedSnapshot = snapshot();
        if (importedLegacy) {
            try { localStorage.removeItem(draftKey); } catch { /* The database save succeeded. */ }
            importedLegacy = false;
            importButton.hidden = true;
        }
        if (publish) {
            busy = false;
            window.location.assign("/teacher/builder/?worksheet=" + worksheetId);
            return;
        }
        const url = new URL(window.location.href);
        url.searchParams.set("draft", worksheetId);
        url.searchParams.delete("worksheet");
        window.history.replaceState(null, "", url);
        document.getElementById("builder-filter-draft").value = worksheetId;
        builderStatus.textContent = "Черновик сохранён на сервере";
    } catch (error) {
        builderStatus.textContent = error.message;
    } finally {
        busy = false;
        renderSelectedTasks();
    }
}
saveButton.addEventListener("click", () => saveDraft(false));
publishForm.addEventListener("submit", event => { event.preventDefault(); saveDraft(true); });
for (const button of document.querySelectorAll("[data-add-task]")) {
    button.addEventListener("click", () => {
        if (busy) return;
        const task = bankTasks.get(button.dataset.addTask);
        if (!task || selected.some(item => item.id === task.id)) return;
        const item = {...task, task_version_id: task.current_version_id, max_score: "1.00", settings: {}};
        if (replacementIndex === null) selected.push(item);
        else {
            if (!canReplace(replacementIndex, task)) return;
            replacePosition(replacementIndex, task);
            replacementIndex = null;
            lookedUpTask = null;
        }
        renderSelectedTasks(); changed();
    });
}
selectedList.addEventListener("click", event => {
    const button = event.target.closest("button[data-action]");
    if (!button || busy) return;
    const index = Number(button.dataset.index);
    if (button.dataset.action === "replace") {
        replacementIndex = index;
        lookedUpTask = null;
        replacementForm.reset();
        replacementCandidates.replaceChildren();
        renderSelectedTasks();
        replacementPanel.showModal();
        replacementForm.elements.id.focus();
        return;
    }
    replacementIndex = null;
    lookedUpTask = null;
    if (button.dataset.action === "remove") {
        replacementMarks.delete(String(selected[index].id));
        selected.splice(index, 1);
    }
    else {
        const next = index + (button.dataset.action === "up" ? -1 : 1);
        if (next < 0 || next >= selected.length) return;
        [selected[index], selected[next]] = [selected[next], selected[index]];
    }
    renderSelectedTasks(); changed();
});
document.getElementById("builder-cancel-replacement").addEventListener("click", () => {
    const index = replacementIndex;
    replacementIndex = null;
    lookedUpTask = null;
    renderSelectedTasks();
    selectedList.querySelector(`[data-action="replace"][data-index="${index}"]`)?.focus();
});
replacementPanel.addEventListener("cancel", event => {
    event.preventDefault();
    document.getElementById("builder-cancel-replacement").click();
});
selectedList.addEventListener("change", event => {
    const mark = event.target.closest("[data-replacement-mark]");
    if (!mark) return;
    if (mark.checked) replacementMarks.add(mark.value);
    else replacementMarks.delete(mark.value);
    syncAutoButton();
});
function showReplacement(task) {
    lookedUpTask = task;
    const condition = document.getElementById("builder-replacement-condition");
    // Go already sanitizes condition_html and rewrites image URLs to private routes.
    if (task.condition_html) condition.innerHTML = task.condition_html;
    else condition.textContent = task.content_text;
    const materials = document.getElementById("builder-replacement-materials");
    materials.replaceChildren();
    for (const material of task.materials || []) {
        if (material.inline && task.condition_html?.includes(material.url)) continue;
        const row = document.createElement("li");
        const link = document.createElement("a");
        link.href = material.url;
        link.textContent = material.name;
        row.append(link);
        materials.append(row);
    }
    materials.hidden = materials.childElementCount === 0;
    renderSelectedTasks();
    replacementMessage.textContent = "Выбрано задание ID " + task.id + ".";
}
replacementForm.addEventListener("submit", async event => {
    event.preventDefault();
    if (busy || replacementIndex === null) return;
    const index = replacementIndex;
    lookedUpTask = null;
    replacementCandidates.replaceChildren();
    replacementPreview.hidden = true;
    busy = true;
    renderSelectedTasks();
    let message = "";
    try {
        const search = replacementForm.elements.id.value.trim().toLocaleLowerCase("ru");
        if (/^[0-9]{1,19}$/.test(search)) {
            const params = new URLSearchParams({id: search, subject: selected[index].subject});
            const response = await fetch("/teacher/bank/?" + params, {headers: {Accept: "application/json"}});
            const result = await response.json();
            if (!response.ok) throw new Error(result.error);
            const task = result.tasks[0];
            if (!canReplace(index, task)) throw new Error("Задание недоступно для этой позиции или уже добавлено.");
            showReplacement(task);
            message = replacementMessage.textContent;
        } else {
            const matches = [...bankTasks.values()].filter(task => canReplace(index, task)
                && (titleOf(task) + " " + task.content_text).toLocaleLowerCase("ru").includes(search));
            for (const task of matches) {
                const row = document.createElement("li");
                const button = document.createElement("button");
                button.className = "secondary-button";
                button.type = "button";
                button.textContent = titleOf(task) + " · ID " + task.id;
                button.addEventListener("click", () => showReplacement(task));
                row.append(button);
                replacementCandidates.append(row);
            }
            message = matches.length ? "Задания из загруженной выборки" : "Среди загруженных заданий совпадений нет. Попробуйте поиск по ID.";
        }
    } catch (error) {
        message = error.message || "Не удалось найти задачу.";
    } finally {
        busy = false;
        replacementForm.querySelector("button[type='submit']").disabled = false;
        renderSelectedTasks();
        replacementMessage.textContent = message;
    }
});
document.getElementById("builder-apply-replacement").addEventListener("click", () => {
    if (busy || !canReplace(replacementIndex, lookedUpTask)) return;
    replacePosition(replacementIndex, lookedUpTask);
    replacementIndex = lookedUpTask = null;
    renderSelectedTasks(); changed();
});
autoForm.addEventListener("submit", async event => {
    event.preventDefault();
    if (busy || !replacementMarks.size) return;
    const positions = selected.map((task, index) => ({task, index}))
        .filter(({task}) => replacementMarks.has(String(task.id)));
    const subject = positions[0]?.task.subject;
    if (!subject || selected.some(task => task.subject !== subject)) {
        builderStatus.textContent = "Выберите задачи одного предмета.";
        return;
    }
    busy = true;
    renderSelectedTasks();
    autoStatus.textContent = "Подбираем замену…";
    try {
        const requests = new Map();
        for (const position of positions) {
            const exam = autoForm.elements.exam_type.value || position.task.exam_type;
            if (!exam) throw new Error("Укажите экзамен для выбранных заданий.");
            if (!requests.has(exam)) requests.set(exam, []);
            requests.get(exam).push(position);
        }
        const replacements = [];
        const missing = [];
        const excluded = selected.map(task => task.id);
        for (const [exam, group] of requests) {
            const response = await fetch("/teacher/bank/pick/", {
                method: "POST",
                headers: {"Content-Type": "application/json",
                    "X-CSRFToken": publishForm.querySelector("[name=csrfmiddlewaretoken]").value},
                body: JSON.stringify({
                    subject, exam_type: exam, exclude_task_ids: excluded,
                    requirements: group.map(({task}) => ({
                        task_number: task.task_number,
                        difficulty: autoForm.elements.difficulty.value === "any" ? "" : autoForm.elements.difficulty.value || task.difficulty || "",
                        count: 1,
                    })),
                }),
            });
            const result = await response.json();
            if (!response.ok) throw new Error(result.error);
            group.forEach(({index, task}, i) => {
                const candidate = result.groups[i]?.tasks[0];
                if (candidate) {
                    excluded.push(candidate.id);
                    replacements.push({index, candidate});
                } else missing.push(task.task_number);
            });
        }
        if (!replacements.length) throw new Error("Не найдено подходящих заданий для замены.");
        for (const {index, candidate} of replacements) replacePosition(index, candidate);
        replacementIndex = lookedUpTask = null;
        autoPanel.close();
        autoStatus.textContent = "";
        builderStatus.textContent = missing.length
            ? "Замены готовы. Без замены остались номера " + [...new Set(missing)].join(", ") + "."
            : "Замены готовы. Сохраните черновик.";
    } catch (error) {
        autoStatus.textContent = error.message || "Не удалось подобрать замены.";
    } finally {
        busy = false;
        renderSelectedTasks();
    }
});
titleInput.addEventListener("input", changed);
maxAttempts.addEventListener("input", changed);
resetButton.addEventListener("click", () => {
    const saved = JSON.parse(savedSnapshot);
    titleInput.value = saved.title;
    maxAttempts.value = saved.attempts;
    selected = saved.selected;
    replacementMarks.clear();
    replacementIndex = null;
    importedLegacy = false;
    renderSelectedTasks(); changed();
});
// Old browser drafts are offered explicitly and removed only after a successful server save.
try { importButton.hidden = !localStorage.getItem(draftKey); } catch { importButton.hidden = true; }
importButton.addEventListener("click", () => {
    if (busy || (dirty() && !window.confirm("Заменить несохранённые изменения старым черновиком из браузера?"))) return;
    try {
        const saved = JSON.parse(localStorage.getItem(draftKey));
        if (!saved || typeof saved.title !== "string" || !Array.isArray(saved.task_ids)) throw new Error();
        const candidates = [...(Array.isArray(saved.tasks) ? saved.tasks : []), ...builderData.tasks];
        const restored = saved.task_ids.map(id => candidates.find(task => String(task?.id) === String(id)));
        if (!restored.length || restored.some(task => !task || !Number.isSafeInteger(task.current_version_id))) throw new Error();
        selected = restored.map(task => ({...task, task_version_id: task.current_version_id, max_score: "1.00", settings: {}}));
        replacementMarks.clear();
        replacementIndex = null;
        titleInput.value = [...saved.title].slice(0, titleInput.maxLength).join("");
        importedLegacy = true;
        renderSelectedTasks();
        builderStatus.textContent = "Старый черновик открыт. Нажмите «Сохранить черновик» для записи на сервер.";
    } catch { builderStatus.textContent = "Старый черновик не удалось прочитать. Он не удалён."; }
});
window.addEventListener("beforeunload", event => {
    if (dirty() || busy) { event.preventDefault(); event.returnValue = ""; }
});
document.getElementById("bank-search").addEventListener("input", event => {
    const query = event.target.value.trim().toLocaleLowerCase("ru");
    let count = 0;
    for (const item of document.querySelectorAll(".bank-item")) {
        item.hidden = !item.dataset.search.toLocaleLowerCase("ru").includes(query);
        if (!item.hidden) count++;
    }
    document.getElementById("bank-empty").hidden = count !== 0;
});
builderStatus.textContent = worksheetId ? "Черновик загружен с сервера" : "Черновик ещё не сохранён";
renderSelectedTasks();
