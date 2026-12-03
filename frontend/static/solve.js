const variant = JSON.parse(document.getElementById("variant-data").textContent);
let canAnswer = variant.can_answer;
const answerInput = document.getElementById("solve-answer");
const photoInput = document.getElementById("solve-photo");
const photos = document.getElementById("solve-photos");
const solveStatus = document.getElementById("solve-status");
const previousButton = document.getElementById("solve-previous");
const nextButton = document.getElementById("solve-next");
const saveAnswersButton = document.getElementById("solve-save");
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
let focusedMode = "reader";
const answers = {};
const savedAnswers = new Map();
const revisions = new Map();

for (const task of variant.tasks) {
    answers[task.id] = task.answer_text;
    savedAnswers.set(task.id, task.answer_text);
    revisions.set(task.id, task.answer_revision);
}
solveStatus.textContent = canAnswer ? "Ответы загружены с сервера" : "Ответы доступны для просмотра";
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
    answerPanel.hidden = compact && !answerOnly;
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
boardContainer.addEventListener("solve:focus-board", event => {
    if (compactLayout.matches || event.detail.force) {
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
    if (unsavedAnswers() || busy || boardContainer.dataset.pending === "true") {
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
    position.textContent = "Задание " + (currentIndex + 1) + " из " + variant.tasks.length;
    for (const button of document.querySelectorAll("[data-task-index]")) {
        const index = Number(button.dataset.taskIndex);
        const task = variant.tasks[index];
        const answered = hasAnswer(task);
        button.disabled = false;
        button.classList.toggle("answered", answered);
        button.classList.toggle("current", index === currentIndex);
        const saved = answers[task.id] === savedAnswers.get(task.id);
        button.querySelector(".task-nav-state").textContent =
            answered ? (saved ? "Ответ сохранён" : "Ответ введён") : "Не отвечено";
        if (index === currentIndex) button.setAttribute("aria-current", "step");
        else button.removeAttribute("aria-current");
    }
    progress.value = answeredCount();
    progressText.textContent = progress.value + " из " + variant.tasks.length;
}

async function refreshLessonAnswers() {
    let delay = 2000;
    try {
        const response = await fetch(answerInput.dataset.liveUrl, {
            cache: "no-store",
            signal: AbortSignal.timeout(8000),
        });
        if ([401, 403, 404].includes(response.status)) {
            solveStatus.textContent = "Доступ к ответам утрачен. Откройте занятие заново.";
            return;
        }
        if (!response.ok) throw new Error();
        const data = await response.json();
        const byItem = new Map(data.answers.map(answer => [answer.id, answer]));
        const currentTask = variant.tasks[currentIndex];
        const previousPhotos = currentTask.photo_urls || [];
        for (const task of variant.tasks) {
            const answer = byItem.get(task.id);
            answers[task.id] = answer?.text ?? "";
            savedAnswers.set(task.id, answers[task.id]);
            task.photo_urls = answer?.photo_urls ?? [];
        }
        const currentAnswer = answers[currentTask.id];
        if (answerInput.value !== currentAnswer) answerInput.value = currentAnswer;
        if (previousPhotos.length !== currentTask.photo_urls.length ||
            previousPhotos.some((url, index) => url !== currentTask.photo_urls[index])) {
            showPhotos(currentTask);
        }
        updateNavigator();
        const status = "Ответы ученика обновляются автоматически";
        if (solveStatus.textContent !== status) solveStatus.textContent = status;
    } catch {
        const status = "Не удалось обновить ответы. Повторяем подключение…";
        if (solveStatus.textContent !== status) solveStatus.textContent = status;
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
    taskTitle.textContent = task.title || "Задание " + (index + 1);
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
        const link = document.createElement("a");
        link.className = "solve-condition-image";
        link.href = url;
        link.target = "_blank";
        link.rel = "noopener";
        link.setAttribute("aria-label", img.alt ? "Открыть рисунок: " + img.alt : "Открыть рисунок");
        img.replaceWith(link);
        link.append(img);
    }
    materials.replaceChildren();
    for (const material of task.materials || []) {
        if (material.inline && inlineImages.has(material.url)) continue;
        const item = document.createElement("li");
        const link = document.createElement("a");
        link.href = material.url;
        link.textContent = material.name;
        item.append(link);
        materials.append(item);
    }
    materials.hidden = !materials.childElementCount;
    showPhotos(task);
    answerInput.value = answers[task.id] || "";
    answerInput.disabled = !canAnswer || busy;
    previousButton.disabled = index === 0;
    nextButton.disabled = index === variant.tasks.length - 1;
    updateNavigator();
    updateView();
    boardContainer.dataset.currentIndex = index;
    boardContainer.dispatchEvent(new Event("solve:task-changed"));
    reader.scrollTop = 0;
}

answerInput.addEventListener("input", function () {
    answers[variant.tasks[currentIndex].id] = answerInput.value;
    solveStatus.textContent = unsavedAnswers() ? "Есть несохранённые ответы" : "Нет несохранённых ответов";
    updateNavigator();
});
for (const button of document.querySelectorAll("[data-task-index]")) {
    button.addEventListener("click", function () {
        showTask(Number(button.dataset.taskIndex));
    });
}
previousButton.addEventListener("click", function () {
    if (currentIndex > 0) showTask(currentIndex - 1);
});
nextButton.addEventListener("click", function () {
    if (currentIndex < variant.tasks.length - 1) showTask(currentIndex + 1);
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
            ? "Попытка или ответ изменились. Обновите страницу перед сохранением."
            : [401, 403, 404].includes(response.status)
                ? "Сеанс изменился или доступ потерян. Войдите в нужный аккаунт в другой вкладке и повторите. Введённый текст остался здесь."
                : "Не удалось сохранить данные. Попробуйте ещё раз.";
        throw new Error(message);
    }
    return response.json();
}

async function saveTaskAnswer(task) {
    const text = answers[task.id];
    if (text === savedAnswers.get(task.id)) return;
    const saved = await attemptRequest("/answer/" + task.id, {
        text, expected_revision: revisions.get(task.id),
    });
    revisions.set(task.id, saved.answer_revision);
    savedAnswers.set(task.id, saved.answer_text ?? text);
}

async function saveAttemptAnswers() {
    for (const task of variant.tasks) await saveTaskAnswer(task);
}

function updateControls() {
    answerInput.disabled = !canAnswer || busy;
    if (photoInput) photoInput.disabled = !canAnswer || busy;
    saveAnswersButton.disabled = !canAnswer || busy;
    finishButton.disabled = Boolean(variant.lesson_id) || !canAnswer || busy;
    document.getElementById("solve-confirm").disabled = busy;
    document.getElementById("solve-continue").disabled = busy;
}

photoInput?.addEventListener("change", async function () {
    const file = photoInput.files[0];
    if (!file || busy || !canAnswer) return;
    if (file.size > 8 * 1024 * 1024) {
        solveStatus.textContent = "Фото должно быть не больше 8 МиБ.";
        photoInput.value = "";
        return;
    }
    const task = variant.tasks[currentIndex];
    busy = true;
    updateControls();
    solveStatus.textContent = "Загружаем фото…";
    try {
        await saveTaskAnswer(task);
        const query = "?expected_revision=" + revisions.get(task.id);
        const result = await attemptRequest("/answer/" + task.id + "/photo", file, query);
        revisions.set(task.id, result.answer_revision);
        task.photo_urls.push("/attempts/" + variant.id + "/answers/" + task.id
            + "/photos/" + encodeURIComponent(result.filename) + "/");
        if (task === variant.tasks[currentIndex]) showPhotos(task);
        solveStatus.textContent = "Фото прикреплено";
    } catch (error) {
        solveStatus.textContent = error.message;
    } finally {
        photoInput.value = "";
        busy = false;
        updateNavigator();
        updateControls();
    }
});

saveAnswersButton.addEventListener("click", async function () {
    if (busy || !canAnswer) return;
    busy = true;
    updateControls();
    try {
        await saveAttemptAnswers();
        solveStatus.textContent = unsavedAnswers() ? "Есть несохранённые ответы" : "Ответы сохранены на сервере";
    } catch (error) {
        solveStatus.textContent = error.message;
    } finally {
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
    if (variant.lesson_id || !canAnswer || busy) return;
    document.getElementById("finish-summary").textContent = "Заполнено ответов: " + answeredCount() + " из " + variant.tasks.length + ".";
    finishDialog.showModal();
});
document.getElementById("solve-continue").addEventListener("click", function () {
    finishDialog.close();
});
finishDialog.addEventListener("cancel", function (event) {
    if (busy) event.preventDefault();
});
document.getElementById("solve-confirm").addEventListener("click", async function () {
    if (variant.lesson_id || busy || !canAnswer) return;
    if (boardContainer.dataset.pending === "true") {
        document.getElementById("finish-summary").textContent = "Дождитесь подтверждения сохранения рисунка перед сдачей.";
        return;
    }
    busy = true;
    updateControls();
    try {
        await saveAttemptAnswers();
        await attemptRequest("/submit");
        canAnswer = false;
        finishDialog.close();
        solveStatus.textContent = "Работа сдана";
        window.location.assign("/student/attempts/" + variant.id + "/result/");
    } catch (error) {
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
    if (answerInput.dataset.liveUrl) refreshLessonAnswers();
} else {
    updateView();
}
