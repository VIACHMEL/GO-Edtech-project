const PAPER_WIDTH = 680;
const MAX_PAPER_WIDTH = 1280;
const PAGE_HEIGHT = 1000;
const IMAGE_LIMIT = 2 * 1024 * 1024;
const BOARD_LIMIT = 16 * 1024 * 1024;
const RASTER_TYPES = new Set(["image/png", "image/jpeg", "image/gif", "image/webp"]);
const XHTML = "http://www.w3.org/1999/xhtml";

const paperStyles = [
    ".task-capture {box-sizing:border-box;padding:24px;background:white;color:#17202d;font:16px/1.55 Arial,sans-serif;overflow-wrap:anywhere}",
    ".task-capture h2 {font:bold 22px/1.25 Arial,sans-serif;margin:0 0 16px}",
    ".task-capture :is(p,pre,table,ul,ol,blockquote) {margin:0 0 12px}",
    ".task-capture :is(ul,ol) {padding-left:24px}",
    ".task-capture ul {list-style:disc}",
    ".task-capture ol {list-style:decimal}",
    ".task-capture table {display:table;border-collapse:collapse}",
    ".task-capture :is(th,td) {padding:4px 7px;border:1px solid #87919d}",
    ".task-capture th {background:#eaf0f6;text-align:left}",
    ".task-capture img.task-formula {display:inline-block;width:auto;height:auto;max-height:2em;vertical-align:middle;margin:0 .08em}",
    ".task-capture img.task-formula-system {max-height:4em}",
    ".task-capture img.task-formula-line {max-height:1.35em}",
    ".task-capture img {display:block;width:auto;max-width:100%;height:auto;max-height:900px;object-fit:contain;margin:8px 0}",
    ".task-capture pre {display:block;background:#edf1f5;padding:8px;white-space:pre-wrap;overflow-wrap:anywhere}",
    ".task-capture-body[data-format='text'] {white-space:pre-wrap}",
].join("\n");

export function conditionPages(height, boundaries, pageHeight) {
    const pages = [];
    for (let top = 0; top < height;) {
        let end = Math.min(height, top + pageHeight);
        if (end < height) {
            const boundary = boundaries.filter(value => value > top + pageHeight / 2 && value <= end).at(-1);
            if (boundary !== undefined) end = boundary;
        }
        pages.push({ top, height: end - top });
        top = end;
    }
    return pages;
}

function asDataURL(blob) {
    return new Promise((resolve, reject) => {
        const reader = new FileReader();
        reader.onload = () => resolve(reader.result);
        reader.onerror = () => reject(reader.error);
        reader.readAsDataURL(blob);
    });
}

async function embedImages(paper, { attemptID, taskID, signal }) {
    const materials = new Map();
    const prefix = "/api/v1/attempts/" + attemptID + "/items/" + taskID + "/materials/";
    for (const img of paper.querySelectorAll("img")) {
        const url = new URL(img.getAttribute("src"), location.href);
        if (url.origin !== location.origin || !url.pathname.startsWith(prefix) ||
            !/^\d+$/.test(url.pathname.slice(prefix.length)) || url.search || url.hash) {
            throw new Error("Рисунок недоступен для добавления на доску.");
        }
        if (!materials.has(url.href)) {
            const response = await fetch(url, { credentials: "same-origin", redirect: "error", signal });
            if (!response.ok) throw new Error("Не удалось загрузить рисунок задания.");
            const blob = await response.blob();
            if (!RASTER_TYPES.has(blob.type) || blob.size > BOARD_LIMIT) {
                throw new Error("Рисунок задания не удалось подготовить для доски.");
            }
            materials.set(url.href, await asDataURL(blob));
        }
        img.removeAttribute("loading");
        img.src = materials.get(url.href);
        await img.decode();
    }
}

function canvasFile(canvas, type, quality) {
    return new Promise(resolve => canvas.toBlob(resolve, type, quality));
}

async function capturePage(markup, width, { top, height }) {
    const svg = '<svg xmlns="http://www.w3.org/2000/svg" width="' + width + '" height="' + height + '">' +
        '<foreignObject width="100%" height="100%"><div xmlns="' + XHTML + '">' +
        '<div style="transform:translateY(-' + top + 'px)">' + markup + "</div></div></foreignObject></svg>";
    const image = new Image();
    image.src = "data:image/svg+xml;charset=utf-8," + encodeURIComponent(svg);
    await image.decode();

    const scale = 1.5;
    const canvas = document.createElement("canvas");
    canvas.width = Math.ceil(width * scale);
    canvas.height = Math.ceil(height * scale);
    const context = canvas.getContext("2d");
    context.fillStyle = "#ffffff";
    context.fillRect(0, 0, canvas.width, canvas.height);
    context.drawImage(image, 0, 0, canvas.width, canvas.height);
    if (top === 0) {
        // A browser can load the SVG yet omit the entire HTML layer.
        const ink = context.getImageData(0, 0, canvas.width, Math.min(100, canvas.height)).data;
        if (!ink.some((byte, index) => index % 4 !== 3 && byte < 160)) {
            throw new Error("Браузер не смог создать снимок условия.");
        }
    }
    let blob = await canvasFile(canvas, "image/png");
    if (blob && blob.size > IMAGE_LIMIT) blob = await canvasFile(canvas, "image/jpeg", 0.94);
    if (!blob || !blob.size || blob.size > IMAGE_LIMIT) {
        throw new Error("Снимок условия превышает лимит файла доски.");
    }
    return blob;
}

export async function captureCondition(source, title, options) {
    const paper = document.createElement("div");
    paper.className = "task-capture";
    paper.style.width = PAPER_WIDTH + "px";
    const styles = document.createElement("style");
    styles.textContent = paperStyles;
    const heading = document.createElement("h2");
    heading.textContent = title;
    const body = source.cloneNode(true);
    body.removeAttribute("id");
    body.className = "task-capture-body";
    for (const link of body.querySelectorAll("a")) link.replaceWith(...link.childNodes);
    paper.append(styles, heading, body);
    await embedImages(paper, options);
    options.signal.throwIfAborted();

    const staging = document.createElement("div");
    staging.style.cssText = "position:fixed;left:-20000px;top:0;visibility:hidden";
    staging.setAttribute("aria-hidden", "true");
    staging.append(paper);
    document.body.append(staging);
    let width, pages, markup;
    try {
        width = Math.min(MAX_PAPER_WIDTH, Math.max(PAPER_WIDTH, paper.scrollWidth + 1));
        paper.style.width = width + "px";
        if (paper.scrollWidth > width) throw new Error("Условие слишком широкое для снимка доски.");
        const top = paper.getBoundingClientRect().top;
        const boundaries = [...paper.querySelectorAll("p, tr, img, li, pre, blockquote")]
            .map(node => Math.ceil(node.getBoundingClientRect().bottom - top)).sort((a, b) => a - b);
        pages = conditionPages(paper.scrollHeight, boundaries, PAGE_HEIGHT);
        if (pages.length > 12) throw new Error("Условие слишком длинное для снимка доски.");
        markup = new XMLSerializer().serializeToString(paper);
    } finally {
        staging.remove();
    }
    const files = [];
    let bytes = 0;
    for (const page of pages) {
        options.signal.throwIfAborted();
        const file = await capturePage(markup, width, page);
        bytes += file.size;
        if (bytes > BOARD_LIMIT) throw new Error("Снимок условия превышает лимит объёма доски.");
        files.push(file);
    }
    return files;
}
