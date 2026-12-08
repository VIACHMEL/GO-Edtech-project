import { boardSocketURL } from "./board-session.js";

const container = document.getElementById("solve-board");
const navigationStatus = document.getElementById("solve-board-navigation-status");
const variant = JSON.parse(document.getElementById("variant-data").textContent);
const pageURL = new URL(location.href);
const selectionKey = `edtech:board-task:v1:${variant.id}`;
let editor;
let selection = 0;

function setPending(pending) {
    container.dataset.pending = String(pending);
    if (!pending) navigationStatus.hidden = true;
}

function showStatus(text) {
    editor?.close();
    editor = null;
    const label = document.createElement("p");
    label.className = "field-hint";
    label.setAttribute("role", "status");
    label.textContent = text;
    container.replaceChildren(label);
}

async function showBoard() {
    const currentSelection = ++selection;
    const index = Number(container.dataset.currentIndex);
    try {
        sessionStorage.setItem(selectionKey, String(index));
    } catch {
        // Browser storage can be unavailable. The task navigator still works.
    }
    const task = variant.tasks[index];
    const board = task?.board;
    const validID = Number.isSafeInteger(board?.id) && board.id > 0;
    const url = validID ? boardSocketURL(board.ws_path, pageURL) : null;
    if (!url) {
        showStatus("Для этого задания доска пока недоступна.");
        return;
    }

    if (!editor) {
        showStatus("Загружаем редактор доски…");
        try {
            const { mountEditor } = await import("./editor.jsx");
            if (currentSelection !== selection) return;
            editor = mountEditor(container, setPending);
        } catch {
            if (currentSelection === selection) {
                showStatus("Не удалось загрузить редактор доски.");
                const retry = document.createElement("button");
                retry.type = "button";
                retry.className = "secondary-button";
                retry.textContent = "Обновить страницу";
                retry.addEventListener("click", () => location.reload());
                container.append(retry);
            }
            return;
        }
    }
    editor.show(board, url, variant.id, task.id);
}

container.addEventListener("solve:task-changed", showBoard);
let savedIndex;
const requestedBoard = pageURL.searchParams.get("board");
const boardIndex = variant.tasks.findIndex(task => String(task.board?.id) === requestedBoard);
try {
    savedIndex = boardIndex >= 0 ? boardIndex : Number(sessionStorage.getItem(selectionKey));
} catch {
    savedIndex = Math.max(boardIndex, 0);
}
const previousTask = Number.isInteger(savedIndex) && savedIndex > 0 && savedIndex < variant.tasks.length
    ? document.querySelector(`[data-task-index="${savedIndex}"]`) : null;
if (previousTask && !previousTask.disabled) previousTask.click();
else showBoard();
