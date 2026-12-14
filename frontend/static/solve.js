const variant = JSON.parse(document.getElementById("variant-data").textContent);
let canAnswer = variant.can_answer;
const answerInput = document.getElementById("solve-answer");
const photoInput = document.getElementById("solve-photo");
const photos = document.getElementById("solve-photos");
const solveStatus = document.getElementById("solve-status");
const previousButton = document.getElementById("solve-previous");
const nextButton = document.getElementById("solve-next");
let saveTimer;
let pendingAnswer = null;
const finishButton = document.getElementById("solve-finish");
const finishDialog = document.getElementById("finish-dialog");
const boardContainer = document.getElementById("solve-board");
const boardNavigationStatus = document.getElementById("solve-board-navigation-status");
const prompt = document.getElementById("solve-task-prompt");
const materials = document.getElementById("solve-materials");
const workspace = document.getElementById("solve-workspace");
const reader = document.getElementById("solve-reader");
const boardPanel = document.getElementById("solve-board-panel");
const answerPanel = document.getElementById("solve-dock");
const position = document.getElementById("solve-position");
const modes = document.getElementById("solve-modes");
const modeButtons = [...modes.querySelectorAll("[data-solve-mode]")];
const divider = document.getElementById("solve-divider");
const compactLayout = matchMedia("(max-width: 860px)");
const progress = document.getElementById("solve-progress");
const progressText = document.getElementById("solve-progress-text");
const taskTitle = document.getElementById("solve-task-title");
const taskKind = document.getElementById("solve-task-kind");
let currentIndex = 0;
let busy = false;
let submitted = false;
let focusedMode = "reader";
const answers = {};
const savedAnswers = new Map();
const revisions = new Map();
const lessonSummary = document.getElementById("lesson-summary");
let teacherAnswers = new Map();

for (const task of variant.tasks) {
    answers[task.id] = task.answer_text;
    savedAnswers.set(task.id, task.answer_text);
    revisions.set(task.id, task.answer_revision);
}
function answerStatus(message, tone = "quiet") {
    solveStatus.textContent = message;
    solveStatus.dataset.tone = tone;
}
if (lessonSummary) answerStatus("Загружаем ответы…");
else answerStatus(canAnswer && variant.lesson_id ? "При переходе ответ сохранится" : canAnswer ? "Изменений нет" : "Только просмотр");
function unsavedAnswers() {
    return variant.tasks.some(task => answers[task.id] !== savedAnswers.get(task.id));
}

function updateView() {
    const task = variant.tasks[currentIndex];
    const hasBoard = workspace.dataset.boardReady === "true" && Boolean(task?.board?.ws_path);
    const compact = compactLayout.matches;
    modes.hidden = !hasBoard && !compact;
    if ((!hasBoard && focusedMode === "board") || (!compact && focusedMode === "answer")) focusedMode = "reader";
    const boardOnly = focusedMode === "board";
    const answerOnly = compact && focusedMode === "answer";
    const split = hasBoard && !boardOnly && !compact;
    workspace.dataset.view = split ? "split" : focusedMode;
    workspace.hidden = answerOnly;
    reader.hidden = boardOnly || answerOnly;
    boardPanel.hidden = !hasBoard || (!split && !boardOnly);
    answerPanel.hidden = boardOnly || (compact && !answerOnly);
    divider.hidden = !split;
    for (const button of modeButtons) {
        const mode = button.dataset.solveMode;
        button.hidden = mode === "board" && !hasBoard;
        button.setAttribute("aria-pressed", String(mode === focusedMode));
    }
}

for (const button of modeButtons) {
    button.addEventListener("click", () => {
        focusedMode = button.dataset.solveMode;
        updateView();
    });
}
compactLayout.addEventListener("change", updateView);
boardContainer.addEventListener("solve:focus-board", () => {
    if (compactLayout.matches) {
        focusedMode = "board";
        updateView();
        boardPanel.focus();
    }
});

function resizeReader(value) {
    const min = Number(divider.getAttribute("aria-valuemin"));
    const max = Number(divider.getAttribute("aria-valuemax"));
    const width = Math.round(Math.max(min, Math.min(max, value)));
    workspace.style.setProperty("--solve-reader-width", width + "%");
    divider.setAttribute("aria-valuenow", String(width));
}

divider.addEventListener("pointerdown", event => {
    if (event.button === 0) divider.setPointerCapture(event.pointerId);
});
divider.addEventListener("pointermove", event => {
    if (!divider.hasPointerCapture(event.pointerId)) return;
    const bounds = workspace.getBoundingClientRect();
    resizeReader((event.clientX - bounds.left) / bounds.width * 100);
});
divider.addEventListener("keydown", event => {
    const width = Number(divider.getAttribute("aria-valuenow"));
    const widths = { ArrowLeft: width - 2, ArrowRight: width + 2, Home: 0, End: 100 };
    if (!Object.hasOwn(widths, event.key)) return;
    event.preventDefault();
    resizeReader(widths[event.key]);
});
window.addEventListener("beforeunload", event => {
    if (!submitted && (unsavedAnswers() || pendingAnswer || busy || boardContainer.dataset.pending === "true")) {
        event.preventDefault(); event.returnValue = "";
    }
});

function hasAnswer(task) {
    return Boolean((answers[task.id] || "").trim() || task.photo_urls?.length);
}

function showPhotos(task) {
    photos.replaceChildren();
    for (const [index, url] of (task.photo_urls || []).entries()) {
        const item = document.createElement("li");
        const link = document.createElement("a");
        link.href = url;
        link.target = "_blank";
        link.rel = "noopener";
        link.textContent = "Фото решения " + (index + 1);
        item.append(link);
        photos.append(item);
    }
    photos.hidden = !photos.childElementCount;
}

function updateNavigator() {
    position.textContent = "В варианте: " + (currentIndex + 1) + " из " + variant.tasks.length +
        (variant.tasks[currentIndex]?.exam_number ? " · В экзамене: № " + variant.tasks[currentIndex].exam_number : "");
    for (const button of document.querySelectorAll("[data-task-index]")) {
        const index = Number(button.dataset.taskIndex);
        const task = variant.tasks[index];
        const answered = hasAnswer(task);
        button.classList.toggle("answered", answered);
        button.classList.toggle("current", index === currentIndex);
        const saved = answers[task.id] === savedAnswers.get(task.id);
        const verdict = teacherAnswers.get(task.id)?.verdict;
        const label = verdict === "correct" ? "Верный ответ" : verdict === "incorrect" ? "Неверный ответ"
            : answered ? (saved ? "Ответ сохранён" : "Ответ введён") : "Не отвечено";
        button.querySelector(".task-nav-state").textContent = label;
        button.title = label;
        if (verdict) button.dataset.verdict = verdict;
        else delete button.dataset.verdict;
        if (index === currentIndex) button.setAttribute("aria-current", "step");
        else button.removeAttribute("aria-current");
    }
    progress.value = answeredCount();
    progressText.textContent = "Ответы: " + progress.value + " из " + variant.tasks.length;
}

function renderLessonSummary(task) {
    const answer = teacherAnswers.get(task.id);
    // Do not replace identical text on every poll: keep selections, scroll and screen readers stable.
    function setValue(id, text) {
        const node = document.getElementById(id);
        if (node.textContent !== text) {
            node.textContent = text;
            node.scrollTop = 0;
        }
    }
    const value = answers[task.id]?.trim();
    setValue("lesson-response", value || (task.photo_urls?.length ? "" : answer ? "Нет ответа" : "—"));
    setValue("lesson-expected", answer ? answer.expected || "Не задан" : "—");
    // Only Go decides correctness. A draft preview is never written back as a grade.
    const preview = answer?.score == null && answer?.verdict && answer.maximum;
    const points = preview ? (answer.verdict === "correct" ? answer.maximum : "0") : answer?.score;
    const label = preview ? "Предварительно" : points == null && answer && hasAnswer(task) ? "Нужна проверка" : "Балл";
    setValue("lesson-score-label", label);
    setValue("lesson-score", (points ?? "—") + (answer?.maximum ? " из " + answer.maximum : ""));
    const score = document.getElementById("lesson-score");
    score.dataset.mark = points == null ? "pending" : points === "0" ? "incorrect"
        : points === answer.maximum ? "correct" : "partial";
}

function applyTeacherAnswers(saved) {
    teacherAnswers = new Map(saved.map(answer => [answer.id, answer]));
    const currentTask = variant.tasks[currentIndex];
    const previousPhotos = currentTask.photo_urls || [];
    for (const task of variant.tasks) {
        const answer = teacherAnswers.get(task.id);
        answers[task.id] = answer?.text ?? "";
        savedAnswers.set(task.id, answers[task.id]);
        task.photo_urls = answer?.photo_urls ?? [];
    }
    if (previousPhotos.length !== currentTask.photo_urls.length ||
        previousPhotos.some((url, index) => url !== currentTask.photo_urls[index])) {
        showPhotos(currentTask);
    }
    renderLessonSummary(currentTask);
    updateNavigator();
}

async function refreshLessonAnswers() {
    let delay = 2000;
    try {
        const response = await fetch(lessonSummary.dataset.liveUrl, {
            cache: "no-store",
            signal: AbortSignal.timeout(8000),
        });
        if ([401, 403, 404].includes(response.status)) {
            applyTeacherAnswers([]);
            answerStatus("Доступ к ответам утрачен. Откройте занятие заново.", "error");
            return;
        }
        if (!response.ok) throw new Error();
        const data = await response.json();
        applyTeacherAnswers(data.answers);
        if (solveStatus.textContent) answerStatus("");
    } catch {
        const status = "Не удалось обновить ответы. Повторяем подключение…";
        if (solveStatus.textContent !== status) answerStatus(status, "error");
        delay = 4000;
    }
    window.setTimeout(refreshLessonAnswers, delay);
}

function showTask(index) {
    const previousBoard = variant.tasks[currentIndex].board;
    const nextBoard = variant.tasks[index].board;
    if (previousBoard?.id !== nextBoard?.id && boardContainer.dataset.pending === "true") {
        boardNavigationStatus.textContent = "Перед сменой доски дождитесь сохранения рисунка.";
        boardNavigationStatus.hidden = false;
        return;
    }
    boardNavigationStatus.hidden = true;
    currentIndex = index;
    const task = variant.tasks[currentIndex];
    taskKind.textContent = [task.topic, task.kind].filter(Boolean).join(" · ");
    taskKind.hidden = !taskKind.textContent;
    taskTitle.textContent = !task.title || /^Позиция\s+\d+$/i.test(task.title)
        ? task.exam_number ? "Экзаменационное задание № " + task.exam_number : "Условие задания" : task.title;
    // condition_html генерирует Go из разрешённых тегов и локальных ссылок.
    if (task.condition_html) {
        prompt.innerHTML = task.condition_html;
        prompt.dataset.format = "html";
    } else {
        prompt.textContent = task.prompt ?? "";
        prompt.dataset.format = "text";
    }
    const inlineImages = new Set();
    for (const img of prompt.querySelectorAll("img[src]")) {
        const url = img.getAttribute("src");
        inlineImages.add(url);
    }
    materials.replaceChildren();
    for (const material of task.materials || []) {
        if (material.inline) {
            if (!inlineImages.has(material.url)) { const img = document.createElement("img"); img.className="task-figure"; img.src=material.url; img.alt=material.name; prompt.append(img); inlineImages.add(material.url); }
            continue;
        }
        if (material.image_file) continue;
        const item = document.createElement("li");
        const link = document.createElement("a");
        link.href = material.url;
        link.textContent = material.name;
        item.append(link);
        materials.append(item);
    }
    const documentsPanel = document.getElementById("solve-documents") || materials;
    documentsPanel.hidden = !materials.childElementCount;
    showPhotos(task);
    if (lessonSummary) renderLessonSummary(task);
    else answerInput.value = answers[task.id] || "";
    nextButton.textContent = index === variant.tasks.length - 1 && canAnswer ? "Сдать вариант" : "Следующее задание";
    updateNavigator();
    updateControls();
    updateView();
    boardContainer.dataset.currentIndex = index;
    boardContainer.dispatchEvent(new Event("solve:task-changed"));
    reader.scrollTop = 0;
}

async function navigateToTask(index) {
    if (busy) return;
    const fromAnswer = compactLayout.matches && focusedMode === "answer" && index !== currentIndex;
    const task = variant.tasks[currentIndex];
    if (index !== currentIndex && canAnswer && (pendingAnswer || answers[task.id] !== savedAnswers.get(task.id))) {
        const trigger = document.activeElement;
        let failed = false;
        busy = true;
        updateControls();
        answerStatus("Сохраняем ответ…", "pending");
        try {
            await saveTaskAnswer(task);
            answerStatus("Ответ сохранён", "saved");
        } catch (error) {
            failed = true;
            // Return to the draft even if the answer dock was hidden on a phone.
            focusedMode = compactLayout.matches ? "answer" : "reader";
            updateView();
            answerStatus(error instanceof TypeError ? "Нет связи. Ответ остался здесь. Повторите переход." : error.message, "error");
            return;
        } finally {
            busy = false;
            updateControls();
            if (failed) answerInput.focus();
            else if (!fromAnswer && trigger?.matches("[data-task-index], #solve-next, #solve-previous")) trigger.focus({preventScroll: true});
        }
    }
    showTask(index);
    if (fromAnswer && index === currentIndex) {
        focusedMode = "reader";
        updateView();
        reader.setAttribute("tabindex", "-1");
        reader.focus({preventScroll: true});
        reader.scrollIntoView({block: "nearest"});
    }
}

answerInput?.addEventListener("input", function () {
    answers[variant.tasks[currentIndex].id] = answerInput.value;
    const dirty = unsavedAnswers() || pendingAnswer;
    answerStatus(dirty ? (variant.lesson_id ? "Сохранится при переходе" : "Сохраняем…") : "Изменений нет", dirty ? "pending" : "quiet");
    clearTimeout(saveTimer);
    if (dirty && !variant.lesson_id && canAnswer) saveTimer = setTimeout(autosave, 550);
    updateNavigator();
});
for (const button of document.querySelectorAll("[data-task-index]")) {
    button.addEventListener("click", function () {
        navigateToTask(Number(button.dataset.taskIndex));
    });
}
previousButton.addEventListener("click", function () {
    if (currentIndex > 0) navigateToTask(currentIndex - 1);
});
nextButton.addEventListener("click", function () {
    if (currentIndex < variant.tasks.length - 1) navigateToTask(currentIndex + 1);
    else if (canAnswer && !busy) finishButton.click();
});
async function attemptRequest(path, body, query = "") {
    const cookie = document.cookie.split(";").map(value => value.trim())
        .find(value => value.startsWith("csrftoken="));
    const token = cookie ? cookie.slice("csrftoken=".length)
        : document.querySelector("[name=csrfmiddlewaretoken]").value;
    const headers = { "X-CSRFToken": token };
    const options = { method: "POST", headers };
    if (body !== undefined) {
        const isFile = body instanceof Blob;
        headers["Content-Type"] = isFile ? "application/octet-stream" : "application/json";
        options.body = isFile ? body : JSON.stringify(body);
    }
    const response = await fetch("/solve/attempt/" + variant.id + path + "/" + query, options);
    if (!response.ok) {
        if ([413, 415].includes(response.status)) {
            const data = await response.json();
            throw new Error(data.error);
        }
        const message = response.status === 409
            ? "Попытка или ответ изменились. Скопируйте свой текст, затем обновите страницу."
            : [401, 403, 404].includes(response.status)
                ? "Сеанс изменился или доступ потерян. Войдите в нужный аккаунт в другой вкладке и повторите. Введённый текст остался здесь."
                : "Не удалось сохранить данные. Попробуйте ещё раз.";
        throw new Error(message);
    }
    return response.json();
}

async function writeAnswer(task) {
    const text = answers[task.id];
    if (text === savedAnswers.get(task.id)) return;
    const saved = await attemptRequest("/answer/" + task.id, {
        text, expected_revision: revisions.get(task.id),
    });
    revisions.set(task.id, saved.answer_revision);
    savedAnswers.set(task.id, saved.answer_text ?? text);
}

// A photo, navigation or submission must wait for the previous revision.
async function saveTaskAnswer(task) {
    clearTimeout(saveTimer);
    while (pendingAnswer) await pendingAnswer;
    if (answers[task.id] === savedAnswers.get(task.id)) return;
    pendingAnswer = writeAnswer(task);
    try {
        await pendingAnswer;
    } finally {
        pendingAnswer = null;
    }
}

async function autosave() {
    if (busy || !canAnswer) return;
    const task = variant.tasks[currentIndex];
    try {
        await saveTaskAnswer(task);
        if (!busy && !unsavedAnswers()) answerStatus("Ответ сохранён", "saved");
    } catch (error) {
        if (!busy) answerStatus(error instanceof TypeError ? "Нет связи. Ответ не сохранён." : error.message, "error");
    }
    updateNavigator();
}

async function saveAttemptAnswers() {
    for (const task of variant.tasks) await saveTaskAnswer(task);
}

function updateControls() {
    if (answerInput) {
        answerInput.readOnly = !canAnswer;
        answerInput.disabled = busy;
    }
    if (photoInput) photoInput.disabled = !canAnswer || busy;
    previousButton.disabled = busy || currentIndex === 0;
    nextButton.disabled = busy || (currentIndex === variant.tasks.length - 1 && !canAnswer);
    for (const button of document.querySelectorAll("[data-task-index]")) button.disabled = busy;
    finishButton.disabled = !canAnswer || busy;
    document.getElementById("solve-confirm").disabled = busy;
    document.getElementById("solve-continue").disabled = busy;
}

photoInput?.addEventListener("change", async function () {
    const file = photoInput.files[0];
    if (!file || busy || !canAnswer) return;
    if (file.size > 8 * 1024 * 1024) {
        answerStatus("Фото должно быть не больше 8 МиБ.", "error");
        photoInput.value = "";
        return;
    }
    const task = variant.tasks[currentIndex];
    busy = true;
    updateControls();
    answerStatus("Загружаем фото…", "pending");
    try {
        await saveTaskAnswer(task);
        const query = "?expected_revision=" + revisions.get(task.id);
        const result = await attemptRequest("/answer/" + task.id + "/photo", file, query);
        revisions.set(task.id, result.answer_revision);
        task.photo_urls.push("/attempts/" + variant.id + "/answers/" + task.id
            + "/photos/" + encodeURIComponent(result.filename) + "/");
        if (task === variant.tasks[currentIndex]) showPhotos(task);
        answerStatus("Фото прикреплено", "saved");
    } catch (error) {
        answerStatus(error.message, "error");
    } finally {
        photoInput.value = "";
        busy = false;
        updateNavigator();
        updateControls();
    }
});

function answeredCount() {
    let count = 0;
    for (const task of variant.tasks) {
        if (hasAnswer(task)) count += 1;
    }
    return count;
}
finishButton.addEventListener("click", function () {
    if (!canAnswer || busy) return;
    const count = answeredCount();
    const meter = document.getElementById("finish-meter");
    if (meter) {
        meter.hidden = false;
        meter.value = count;
    }
    document.getElementById("finish-summary").textContent = "Заполнено ответов: " + count + " из " + variant.tasks.length + ".";
    finishDialog.showModal();
});
document.getElementById("solve-continue").addEventListener("click", function () {
    finishDialog.close();
});
finishDialog.addEventListener("cancel", function (event) {
    if (busy) event.preventDefault();
});
document.getElementById("solve-confirm").addEventListener("click", async function () {
    if (busy || !canAnswer) return;
    if (boardContainer.dataset.pending === "true") {
        const meter = document.getElementById("finish-meter");
        if (meter) meter.hidden = true;
        document.getElementById("finish-summary").textContent = "Дождитесь подтверждения сохранения рисунка перед сдачей.";
        return;
    }
    busy = true;
    updateControls();
    try {
        await saveAttemptAnswers();
        await attemptRequest("/submit");
        submitted = true;
        canAnswer = false;
        finishDialog.close();
        solveStatus.textContent = "Работа сдана";
        window.location.assign(variant.lesson_id ? "/student/lessons/" + variant.lesson_id + "/" : "/student/attempts/" + variant.id + "/result/");
    } catch (error) {
        const meter = document.getElementById("finish-meter");
        if (meter) meter.hidden = true;
        document.getElementById("finish-summary").textContent = error.message;
    } finally {
        busy = false;
        updateNavigator();
        updateControls();
    }
});
if (variant.tasks.length) {
    const board = new URLSearchParams(window.location.search).get("board");
    const boardIndex = board === null ? -1 : variant.tasks.findIndex(task => String(task.board?.id) === board);
    if (boardIndex >= 0) focusedMode = "board";
    showTask(boardIndex >= 0 ? boardIndex : currentIndex);
    updateControls();
    if (lessonSummary) refreshLessonAnswers();
} else {
    updateView();
    answerPanel.hidden = true;
    modes.hidden = true;
    progress.parentElement.hidden = true;
    position.hidden = true;
    finishButton.hidden = true;
    answerStatus("");
}
