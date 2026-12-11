"use strict";

document.querySelectorAll("[data-people-filters]").forEach((form) => {
    form.querySelectorAll("select").forEach((control) => {
        control.addEventListener("change", () => form.requestSubmit());
    });
});

document.querySelectorAll("[data-people-row]").forEach((row) => {
    row.addEventListener("click", (event) => {
        if (event.target.closest("a, button, input, select") || window.getSelection()?.toString()) {
            return;
        }
        if (!event.defaultPrevented && !event.ctrlKey && !event.metaKey && !event.shiftKey) {
            row.querySelector("a").click();
        }
    });
});

document.querySelectorAll("[data-board-preview]").forEach((canvas) => {
    const context = canvas.getContext("2d");
    const elements = JSON.parse(canvas.nextElementSibling.textContent).filter((element) =>
        [element.x, element.y, element.width, element.height].every(Number.isFinite) &&
        element.width >= 0 && element.height >= 0);
    if (!context || !elements.length) return;

    const left = Math.min(...elements.map((element) => element.x));
    const top = Math.min(...elements.map((element) => element.y));
    const right = Math.max(...elements.map((element) => element.x + element.width));
    const bottom = Math.max(...elements.map((element) => element.y + element.height));
    const scale = Math.min((canvas.width - 32) / Math.max(1, right - left),
                           (canvas.height - 30) / Math.max(1, bottom - top), 4);
    const offsetX = (canvas.width - (right - left) * scale) / 2;
    const offsetY = (canvas.height - (bottom - top) * scale) / 2;
    const color = getComputedStyle(canvas).getPropertyValue("--focus").trim();
    context.strokeStyle = color;
    context.fillStyle = color;
    context.lineWidth = 2;
    context.lineJoin = "round";
    context.textBaseline = "top";

    elements.forEach((element) => {
        const x = offsetX + (element.x - left) * scale;
        const y = offsetY + (element.y - top) * scale;
        const width = element.width * scale;
        const height = element.height * scale;
        context.save();
        context.translate(x + width / 2, y + height / 2);
        context.rotate(Number.isFinite(element.angle) ? element.angle : 0);
        context.translate(-width / 2, -height / 2);
        context.beginPath();
        if (element.type === "text" && typeof element.text === "string") {
            const fontSize = Math.min(24, Math.max(8, height / 1.35));
            context.font = fontSize + 'px "Segoe UI", sans-serif';
            context.fillText(element.text.split("\n", 1)[0], 0, 0, Math.max(1, width));
        } else if (element.type === "rectangle") {
            context.strokeRect(0, 0, width, height);
        } else if (element.type === "ellipse") {
            context.ellipse(width / 2, height / 2, width / 2, height / 2, 0, 0, 2 * Math.PI);
            context.stroke();
        } else if (element.type === "diamond") {
            context.moveTo(width / 2, 0);
            context.lineTo(width, height / 2);
            context.lineTo(width / 2, height);
            context.lineTo(0, height / 2);
            context.closePath();
            context.stroke();
        } else if (element.points?.length) {
            element.points.filter((point) => Array.isArray(point) && point.length >= 2 &&
                Number.isFinite(point[0]) && Number.isFinite(point[1])).forEach((point, index) => {
                if (index === 0) context.moveTo(point[0] * scale, point[1] * scale);
                else context.lineTo(point[0] * scale, point[1] * scale);
            });
            context.stroke();
        }
        context.restore();
    });
    canvas.hidden = false;
});

document.querySelectorAll("[data-people-dialog]").forEach((dialog) => {
    if (typeof dialog.showModal !== "function") return;
    dialog.removeAttribute("open");
    dialog.showModal();
    dialog.addEventListener("cancel", (event) => {
        event.preventDefault();
        window.location.assign(dialog.dataset.cancel);
    });
});

// A long group roster should not push the actual student list below a phone's first screen.
// Native details remains usable with JavaScript disabled.
document.querySelectorAll("[data-group-picker]").forEach((picker) => {
    const compact = window.matchMedia("(max-width: 840px)");
    const changeLayout = () => { picker.open = !compact.matches; };
    compact.addEventListener("change", changeLayout);
    changeLayout();
});
const note = document.querySelector("#student-note");
if (note) {
    const status = note.form.querySelector("[data-note-state]");
    const saved = status.textContent;
    note.addEventListener("input", () => { status.textContent = note.value === note.defaultValue ? saved : "Есть несохранённые изменения"; });
}
