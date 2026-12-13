import React, { useEffect, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { createRoot } from "react-dom/client";
import {
    CaptureUpdateAction, convertToExcalidrawElements, Excalidraw, exportToBlob, exportToSvg, MainMenu, newElementWith,
} from "@excalidraw/excalidraw";
import "@excalidraw/excalidraw/index.css";
import { boardSocketURL, createBoardSession } from "./board-session.js";
import { boardImageIDs, createBoardImages } from "./board-images.js";
import { configureFreeDraw } from "./free-draw.js";
import { SMOOTH_STROKE_DEFAULTS, smoothGeometricStrokes, StrokeControls } from "./stroke-controls.jsx";
import { captureCondition } from "./task-condition.js";
import { currentPresentationPage, presentationScrollY, presentationViewport } from "./board-presentation.js";
import { PresentationEditor } from "./presentation-editor.jsx";
import "./editor.css";

const editorOptions = {
    canvasActions: { export: false, loadScene: false, saveToActiveFile: false },
    tools: { image: false },
};
const INITIAL_STATUS = { text: "Открываем доску…", canEdit: false, ready: false };

function getBoardTheme() {
    const theme = document.documentElement.dataset.theme;
    return theme === "midnight" || theme === "graphite" ? "dark" : "light";
}

function MenuIcon({ path }) {
    return <svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor"
        strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <path d={path} />
    </svg>;
}

function FullscreenIcon({ expanded }) {
    return <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"
        strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <path d={expanded ? "M4 9h5V4m6 0v5h5M4 15h5v5m6 0v-5h5" : "M9 4H4v5m11-5h5v5M4 15v5h5m6 0h5v-5"} />
    </svg>;
}

function useExpandedBoard(panel, button) {
    const [fullscreen, setFullscreen] = useState(false);
    const [expanded, setExpanded] = useState(false);

    useEffect(() => {
        function onFullscreen() {
            setFullscreen(document.fullscreenElement === panel.current);
        }
        document.addEventListener("fullscreenchange", onFullscreen);
        return () => document.removeEventListener("fullscreenchange", onFullscreen);
    }, [panel]);

    useEffect(() => {
        if (!expanded) return;
        function onEscape(event) {
            if (event.key !== "Escape" || event.defaultPrevented ||
                event.target.closest?.("textarea, [contenteditable=true]") ||
                panel.current?.querySelector("dialog[open], [role=dialog], .dropdown-menu, .board-read-menu[open], .default-sidebar")) return;
            setExpanded(false);
            button.current?.focus();
        }
        window.addEventListener("keydown", onEscape, true);
        return () => window.removeEventListener("keydown", onEscape, true);
    }, [expanded, panel, button]);

    async function toggle() {
        if (fullscreen) await document.exitFullscreen();
        else if (expanded) setExpanded(false);
        else {
            try {
                if (!panel.current.requestFullscreen) throw new Error();
                await panel.current.requestFullscreen();
            } catch {
                setExpanded(true);
            }
        }
    }

    return { fullscreen, expanded, toggle };
}

function changeZoom(editor, multiplier, anchor) {
    const { zoom, scrollX, scrollY, width, height } = editor.getAppState();
    const value = Math.min(4, Math.max(0.1, zoom.value * multiplier));
    const offset = 1 / value - 1 / zoom.value;
    const { x, y } = anchor ?? { x: width / 2, y: height / 2 };
    editor.updateScene({ appState: {
        zoom: { ...zoom, value }, scrollX: scrollX + x * offset, scrollY: scrollY + y * offset,
    }, captureUpdate: CaptureUpdateAction.NEVER });
}

function addImage(editor, { file, width, height }) {
    const appState = editor.getAppState();
    const scale = Math.min(1, 420 / Math.max(width, height));
    const [image] = convertToExcalidrawElements([{
        type: "image",
        fileId: file.id,
        status: "saved",
        x: appState.width / (2 * appState.zoom.value) - appState.scrollX - width * scale / 2,
        y: appState.height / (2 * appState.zoom.value) - appState.scrollY - height * scale / 2,
        width: width * scale,
        height: height * scale,
    }]);
    editor.addFiles([file]);
    editor.updateScene({
        elements: [...editor.getSceneElementsIncludingDeleted(), image],
        appState: { selectedElementIds: { [image.id]: true } },
        captureUpdate: CaptureUpdateAction.IMMEDIATELY,
    });
}

function pinnedCondition(editor, taskID) {
    return editor.getSceneElements().filter(element => element.customData?.taskCondition === taskID);
}

function conditionSelection(elements) {
    return {
        selectedElementIds: Object.fromEntries(elements.map(element => [element.id, true])),
        selectedGroupIds: Object.fromEntries(elements.flatMap(element => element.groupIds ?? []).map(id => [id, true])),
    };
}

function addConditionImages(editor, taskID, pages) {
    const scene = editor.getSceneElementsIncludingDeleted();
    const { scrollX, scrollY, zoom } = editor.getAppState();
    const x = editor.getSceneElements().reduce((edge, element) => Math.max(edge,
        element.x + element.width + 48), 24 / zoom.value - scrollX);
    let y = 24 / zoom.value - scrollY;
    const groupID = "condition-" + taskID;
    const previousVersions = new Map(scene.map(element => [element.id, element.version]));
    const skeletons = pages.map(({ file, width, height }, index) => {
        const id = groupID + "-" + index;
        const element = {
            id, type: "image", x, y, width: width / 1.5, height: height / 1.5,
            fileId: file.id, status: "saved", groupIds: [groupID],
            customData: { taskCondition: taskID, taskConditionEditable: true },
            version: (previousVersions.get(id) ?? 0) + 1,
        };
        y += element.height + 16;
        return element;
    });
    if (Math.abs(x) > 99_000 || y > 99_000 || skeletons[0].y < -99_000) {
        throw new Error("Переместитесь ближе к центру доски и повторите.");
    }
    const elements = convertToExcalidrawElements(skeletons, { regenerateIds: false });
    const ids = new Set(elements.map(element => element.id));
    editor.addFiles(pages.map(page => page.file));
    editor.setActiveTool({ type: "selection" });
    editor.updateScene({
        elements: [...scene.filter(element => !ids.has(element.id)), ...elements],
        appState: conditionSelection(elements),
        captureUpdate: CaptureUpdateAction.IMMEDIATELY,
    });
    return elements;
}

async function loadSceneImages(editor, images, elements) {
    const files = editor.getFiles();
    const missing = boardImageIDs(elements).filter(id => !Object.hasOwn(files, id));
    return Promise.allSettled(missing.map(id => images.load(id)));
}

function downloadBoard(blob, filename) {
    const href = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = href;
    link.download = filename;
    document.body.append(link);
    link.click();
    link.remove();
    setTimeout(() => URL.revokeObjectURL(href), 1000);
}

function BoardEditor({ boardID, url, attemptID, taskID, setPending, slide, continuous, presentationControls }) {
    const [editor, setEditor] = useState(null);
    const [status, setStatus] = useState(INITIAL_STATUS);
    const [hasMarks, setHasMarks] = useState(false);
    const [assetMessage, setAssetMessage] = useState("");
    const [imagesUnavailable, setImagesUnavailable] = useState(false);
    const [addingImage, setAddingImage] = useState("");
    const [pinMessage, setPinMessage] = useState("");
    const [pinnedTasks, setPinnedTasks] = useState(() => new Map());
    const [exporting, setExporting] = useState(false);
    const [zoom, setZoom] = useState(100);
    const [theme, setTheme] = useState(getBoardTheme);
    const panel = useRef(null);
    const canvas = useRef(null);
    const fullscreenButton = useRef(null);
    const drag = useRef(null);
    const actions = useRef(null);
    const input = useRef(null);
    const session = useRef(null);
    const assets = useRef(null);
    const activity = useRef({ addingImage: false, pending: false });
    const connection = useRef(INITIAL_STATUS);
    const loadRequest = useRef(0);
    const captureRequest = useRef(null);
    const fittedSlide = useRef(false);
    const currentTask = useRef(taskID);
    currentTask.current = taskID;
    const { fullscreen, expanded, toggle } = useExpandedBoard(panel, fullscreenButton);
    const isExpanded = fullscreen || expanded;

    useEffect(() => {
        const root = document.documentElement;
        const observer = new MutationObserver(() => setTheme(getBoardTheme()));
        observer.observe(root, { attributes: true, attributeFilter: ["data-theme"] });
        return () => observer.disconnect();
    }, []);
    useEffect(() => () => captureRequest.current?.abort(), []);
    useEffect(() => editor && status.canEdit ? configureFreeDraw(editor, canvas.current) : undefined, [editor, status.canEdit]);

    useLayoutEffect(() => {
        const widget = canvas.current?.querySelector(".excalidraw");
        if (!widget) return;
        widget.inert = !status.canEdit;
        if (status.canEdit) widget.removeAttribute("aria-hidden"); else widget.setAttribute("aria-hidden","true");
        // Mounting/removing the editing toolbar moves the canvas without changing its size.
        // Refresh the library's cached viewport offsets so selection handles hit where drawn.
        editor?.refresh();
        const frame = requestAnimationFrame(() => editor?.refresh());
        return () => cancelAnimationFrame(frame);
    }, [editor,status.canEdit]);

    // Excalidraw 0.18 leaves a few toolbar names untranslated in its Russian locale.
    useEffect(() => {
        const surface = canvas.current;
        if (!surface) return;
        const names = {"More tools": "Другие инструменты", "Laser pointer":"Лазерная указка", "Frame tool":"Рамка",
            "Web Embed":"Встроенная ссылка", "Mermaid to Excalidraw":"Диаграмма Mermaid", "Find on canvas":"Найти на доске"};
        function localize() {
            const menu = surface.querySelector('[data-testid="main-menu-trigger"]');
            if (menu && !menu.getAttribute("aria-label")) menu.setAttribute("aria-label", "Меню доски");
            const search = surface.querySelector('[data-testid="search-menu-button"] .dropdown-menu-item__text');
            if (search?.textContent === "Find on canvas") search.textContent = names["Find on canvas"];
            const hint = surface.querySelector(".HintViewer span")?.firstChild;
            if (hint?.nodeType === Node.TEXT_NODE && /^Double click the image or press Enter to crop the image\.?$/i.test(hint.nodeValue))
                hint.nodeValue = "Дважды нажмите на изображение или нажмите Enter, чтобы его обрезать.";
            surface.querySelectorAll("[aria-label],[title]").forEach(node => {
                for (const attr of ["aria-label","title"]) {
                    const value = node.getAttribute(attr); if (Object.hasOwn(names, value)) node.setAttribute(attr, names[value]);
                }
            });
        }
        localize();
        const observer = new MutationObserver(localize);
        observer.observe(surface, {subtree:true, childList:true, characterData:true, attributes:true, attributeFilter:["title","aria-label"]});
        return () => observer.disconnect();
    }, [editor]);
    function pan(dx, dy) {
        if (!editor) return;
        const state = editor.getAppState(), scale = state.zoom.value || 1;
        editor.updateScene({appState:{scrollX:state.scrollX+dx/scale,scrollY:state.scrollY+dy/scale},captureUpdate:CaptureUpdateAction.NEVER});
    }

    function pages() {
        return editor.getSceneElements().filter(el => /^pptx-slide-background(?:-\d+)?$/.test(el.id));
    }

    function focusPage(page) {
        // A restored mobile tab can finish its socket handshake before
        // Excalidraw measures the canvas. Its cached size may still be 0×0.
        const { clientWidth: width, clientHeight: height } = canvas.current;
        editor.updateScene({
            appState: presentationViewport(page, { width, height }),
            captureUpdate: CaptureUpdateAction.NEVER,
        });
    }

    function fitSlide() {
        if (!slide || fittedSlide.current || !canvas.current?.clientWidth || !canvas.current?.clientHeight) return;
        const background = editor?.getSceneElements().find(element => element.id === "pptx-slide-background");
        if (!background) return;
        fittedSlide.current = true;
        if (continuous && connection.current.canEdit) editor.setActiveTool({ type: "hand" });
        focusPage(background);
    }

    useEffect(() => {
        if (!slide || !editor || !canvas.current) return;
        const observer = new ResizeObserver(fitSlide);
        observer.observe(canvas.current);
        return () => observer.disconnect();
    }, [editor, slide]);

    const { viewport, setPage } = presentationControls;
    useEffect(() => {
        const surface = canvas.current;
        if (!continuous || !editor || !surface) return;
        const activePage = () => currentPresentationPage(pages(), editor.getAppState());
        viewport.current = index => {
            const page = pages()[index];
            if (page) focusPage(page);
        };
        const unsubscribe = editor.onScrollChange(() => setPage(activePage()));
        function changePage(event) {
            if (event.key !== "PageDown" && event.key !== "PageUp") return;
            if (event.defaultPrevented || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey ||
                event.target.closest("input,textarea,select,[contenteditable=true],dialog,.dropdown-menu")) return;
            if (!surface.contains(event.target) && !(event.target === document.body && surface.matches(":hover"))) return;
            event.preventDefault();
            event.stopPropagation();
            viewport.current(activePage() + (event.key === "PageDown" ? 1 : -1));
        }
        window.addEventListener("keydown", changePage, true);
        return () => {
            window.removeEventListener("keydown", changePage, true);
            viewport.current = null;
            unsubscribe();
        };
    }, [continuous, editor, viewport, setPage]);

    useEffect(() => {
        const surface = canvas.current;
        if (!editor || !surface) return;
        function zoomWithWheel(event) {
            const drawing = event.target.closest("canvas,.board-read-surface");
            if (!drawing || event.ctrlKey || event.metaKey || !event.deltaY) return;
            event.preventDefault();
            event.stopPropagation();
            if (continuous) {
                const unit = event.deltaMode === 1 ? 16 : event.deltaMode === 2 ? surface.clientHeight : 1;
                const state = editor.getAppState();
                editor.updateScene({
                    appState: {
                        scrollX: state.scrollX - event.deltaX * unit / state.zoom.value,
                        scrollY: presentationScrollY(pages(), state, event.deltaY * unit),
                    },
                    captureUpdate: CaptureUpdateAction.NEVER,
                });
                return;
            }
            const { left, top } = surface.getBoundingClientRect();
            const pixels = event.deltaY * (event.deltaMode === 1 ? 16 : event.deltaMode === 2 ? 120 : 1);
            changeZoom(editor, Math.exp(-Math.max(-120, Math.min(120, pixels)) / 600), {
                x: event.clientX - left, y: event.clientY - top,
            });
        }
        surface.addEventListener("wheel", zoomWithWheel, { capture: true, passive: false });
        return () => surface.removeEventListener("wheel", zoomWithWheel, true);
    }, [editor, continuous]);
    useEffect(() => { setPinMessage(""); }, [taskID]);
    useEffect(() => {
        if (editor && status.canEdit && pinnedTasks.has(taskID)) editCondition({ select: false });
    }, [editor, status.canEdit, taskID, pinnedTasks]);

    useEffect(() => {
        function closeOutside(event) {
            const menu = actions.current;
            if (menu?.open && !menu.contains(event.target)) menu.open = false;
        }
        document.addEventListener("pointerdown", closeOutside);
        document.addEventListener("focusin", closeOutside);
        return () => {
            document.removeEventListener("pointerdown", closeOutside);
            document.removeEventListener("focusin", closeOutside);
        };
    }, []);

    async function refreshImages(elements, currentAssets) {
        const request = ++loadRequest.current;
        // Open the first pages immediately rather than queuing an entire
        // 30-slide deck against the browser's connection and timeout limits.
        const files = editor.getFiles();
        const missing = boardImageIDs(elements).filter(id => !Object.hasOwn(files, id));
        let unavailable = false;
        for (let offset = 0; offset < missing.length; offset += 4) {
            const batch = missing.slice(offset, offset + 4);
            const loaded = await Promise.allSettled(batch.map(id => currentAssets.images.load(id)));
            if (assets.current !== currentAssets || loadRequest.current !== request) return;
            const available = loaded.filter(result => result.status === "fulfilled").map(result => result.value);
            if (available.length) editor.addFiles(available);
            if (available.length < batch.length) unavailable = true;
        }
        setImagesUnavailable(unavailable);
    }

    useEffect(() => {
        if (!editor) return;
        function setAssetOwner(owner) {
            if ((assets.current?.owner ?? null) === owner) return;
            assets.current?.images.close();
            editor.resetScene();
            editor.updateScene({ appState: SMOOTH_STROKE_DEFAULTS, captureUpdate: CaptureUpdateAction.NEVER });
            setImagesUnavailable(false);
            setAssetMessage("");
            assets.current = owner ? { owner, images: createBoardImages(boardID, owner) } : null;
        }

        const board = createBoardSession(url, {
            onScene(elements, { draftOwner }) {
                setAssetOwner(draftOwner);
                setHasMarks(elements.some(el => !el.isDeleted));
                editor.updateScene({ elements: smoothGeometricStrokes(elements), captureUpdate: CaptureUpdateAction.NEVER });
                if (assets.current) void refreshImages(elements, assets.current);
                if (slide && !fittedSlide.current) requestAnimationFrame(fitSlide);
            },
            async prepareOperation(elements, { draftOwner }) {
                const ids = boardImageIDs(elements);
                if (!ids.length) return elements;
                const current = assets.current;
                if (!current || current.owner !== draftOwner) throw new Error("Доска недоступна.");
                try {
                    for (const id of ids) await current.images.upload(id);
                } catch (error) {
                    if (assets.current === current && error.name === "Error") setAssetMessage(error.message);
                    throw error;
                }
                if (assets.current === current) setAssetMessage("");
                return elements;
            },
            onStatus(next) {
                setAssetOwner(next.draftOwner ?? null);
                connection.current = next;
                activity.current.pending = next.pending;
                setPending(next.pending || activity.current.addingImage);
                setStatus(next);
            },
        });
        session.current = board;
        board.connect();
        return () => {
            board.close();
            assets.current?.images.close();
            assets.current = null;
            session.current = null;
            setPending(false);
        };
    }, [boardID, editor, url, setPending, slide]);

    async function insertImages(message, prepare, insert, onError) {
        const current = assets.current;
        if (!current || !connection.current.canEdit || activity.current.addingImage) return;
        activity.current.addingImage = true;
        setPending(true);
        setAddingImage(message);
        setAssetMessage("");
        try {
            const blobs = await prepare();
            const drafts = [];
            for (const blob of blobs) drafts.push(await current.images.draft(blob));
            if (assets.current !== current || !connection.current.canEdit) return;
            const inserted = insert(drafts);
            session.current?.edit(editor.getSceneElementsIncludingDeleted());
            return inserted;
        } catch (error) {
            if (assets.current === current) onError(error);
        } finally {
            activity.current.addingImage = false;
            setAddingImage("");
            if (session.current) setPending(activity.current.pending);
        }
    }

    function insertImage(blob) {
        if (!blob) return;
        return insertImages("Добавляем изображение…", () => [blob], ([draft]) => addImage(editor, draft),
            error => setAssetMessage(error.message || "Не удалось добавить изображение."));
    }

    function revealCondition(elements) {
        if (currentTask.current !== taskID) return;
        if (!isExpanded) {
            const container = panel.current?.closest("#solve-board");
            container?.dispatchEvent(new CustomEvent("solve:focus-board"));
        }
        let retries = 8;
        function positionCondition() {
            if (!panel.current || currentTask.current !== taskID) return;
            const canvas = panel.current.querySelector(".solve-board-canvas");
            const { width, height } = editor.getAppState();
            if (width >= 100 && height >= 100 &&
                Math.abs(width - canvas.clientWidth) <= 4 && Math.abs(height - canvas.clientHeight) <= 4) {
                editor.scrollToContent(elements, { fitToContent: true, viewportZoomFactor: width < 640 ? 0.64 : 0.88 });
            } else if (retries > 0) {
                retries -= 1;
                editor.refresh();
                requestAnimationFrame(positionCondition);
            }
        }
        requestAnimationFrame(positionCondition);
    }

    async function pinTask() {
        const existing = pinnedCondition(editor, taskID);
        if (existing.length) {
            const condition = connection.current.canEdit ? editCondition() : existing;
            revealCondition(condition);
            return;
        }
        const source = document.getElementById("solve-task-prompt");
        const title = document.getElementById("solve-task-title")?.textContent;
        if (!source || !title) return;
        const controller = new AbortController();
        captureRequest.current = controller;
        setPinMessage("");
        const elements = await insertImages("Добавляем условие…",
            () => captureCondition(source, title, {
                attemptID, taskID, signal: AbortSignal.any([controller.signal, AbortSignal.timeout(20_000)]),
            }),
            drafts => {
                const arrived = pinnedCondition(editor, taskID);
                return arrived.length ? arrived : addConditionImages(editor, taskID, drafts);
            },
            error => {
                if (currentTask.current === taskID) {
                    const message = error.name === "Error" ? error.message : "Не удалось подготовить снимок условия.";
                    setPinMessage(message);
                }
            });
        if (captureRequest.current === controller) captureRequest.current = null;
        if (elements?.length) revealCondition(elements);
    }

    function insertTransferredImage(event, file) {
        if (!file || !connection.current.canEdit || event.target.isContentEditable ||
            event.target.closest?.("input, textarea, select")) return;
        event.preventDefault();
        event.stopPropagation();
        void insertImage(file);
    }

    useEffect(() => {
        if (!editor) return;
        function pasteImage(event) {
            const target = event.target;
            const boardPanel = panel.current;
            if (!boardPanel?.contains(target) && !(target === document.body && boardPanel?.getClientRects().length)) return;
            const data = event.clipboardData;
            const item = Array.from(data?.items ?? []).find(item => item.kind === "file" && item.type.startsWith("image/"));
            const file = item?.getAsFile() ?? Array.from(data?.files ?? []).find(file => file.type.startsWith("image/"));
            insertTransferredImage(event, file);
        }
        document.addEventListener("paste", pasteImage, true);
        return () => document.removeEventListener("paste", pasteImage, true);
    }, [editor]);

    function closeActions() {
        if (actions.current) {
            actions.current.open = false;
            actions.current.querySelector("summary")?.focus();
        } else if (editor?.getAppState().openMenu === "canvas") {
            editor.updateScene({ appState: { openMenu: null }, captureUpdate: CaptureUpdateAction.NEVER });
            canvas.current?.querySelector(".main-menu-trigger")?.focus();
        }
    }

    // The native mobile menu doesn't close on Escape. Let the menu consume it
    // before handling the fallback fullscreen shortcut.
    useEffect(() => {
        function closeOnEscape(event) {
            if (event.key !== "Escape" || !(actions.current?.open || editor?.getAppState().openMenu === "canvas")) return;
            event.preventDefault();
            event.stopPropagation();
            closeActions();
        }
        window.addEventListener("keydown", closeOnEscape, true);
        return () => window.removeEventListener("keydown", closeOnEscape, true);
    }, [editor]);

    function editCondition({ unlockExplicitly = false, select = true } = {}) {
        const scene = editor.getSceneElementsIncludingDeleted();
        const condition = [];
        let changed = false;
        const elements = scene.map(element => {
            if (element.isDeleted || element.customData?.taskCondition !== taskID) return element;
            if (!element.customData.taskConditionEditable || (unlockExplicitly && element.locked)) {
                element = newElementWith(element, {
                    locked: false,
                    customData: { ...element.customData, taskConditionEditable: true },
                });
                changed = true;
            }
            condition.push(element);
            return element;
        });
        if (select) editor.setActiveTool({ type: "selection" });
        if (changed || select) {
            editor.updateScene({
                ...(changed ? { elements } : {}),
                ...(select ? { appState: conditionSelection(condition.filter(element => !element.locked)) } : {}),
                captureUpdate: changed ? CaptureUpdateAction.IMMEDIATELY : CaptureUpdateAction.NEVER,
            });
        }
        return condition;
    }

    function unlockCondition() {
        if (!connection.current.canEdit) return;
        closeActions();
        revealCondition(editCondition({ unlockExplicitly: true }));
    }

    async function exportBoard(format) {
        const current = assets.current;
        if (!current || exporting) return;
        closeActions();
        setExporting(true);
        setAssetMessage("");
        try {
            const elements = editor.getSceneElements();
            if (!elements.length) throw new Error("На доске пока нечего экспортировать.");
            const loaded = await loadSceneImages(editor, current.images, elements);
            if (loaded.some(result => result.status === "rejected")) throw new Error("Загрузите изображения перед экспортом.");
            if (assets.current !== current) return;
            editor.addFiles(loaded.map(result => result.value));
            const options = { elements, files: editor.getFiles(), appState: { exportBackground: true, viewBackgroundColor: "#ffffff" } };
            let blob;
            if (format === "png") {
                blob = await exportToBlob({ ...options, mimeType: "image/png", maxWidthOrHeight: 4096 });
            } else {
                const svg = await exportToSvg({ ...options, renderEmbeddables: false });
                blob = new Blob([new XMLSerializer().serializeToString(svg)], { type: "image/svg+xml" });
            }
            if (assets.current === current) downloadBoard(blob, `board-${boardID}.${format}`);
        } catch (error) {
            if (assets.current === current) setAssetMessage(error.message || "Не удалось экспортировать доску.");
        } finally {
            setExporting(false);
        }
    }

    const pinTarget = document.getElementById("solve-pin-action");
    const pinned = pinnedTasks.has(taskID);
    const pinAction = pinTarget && !slide && (status.canEdit || (status.ready && pinned)) && <>
        <button type="button" className="secondary-button" onClick={pinTask}
            disabled={!editor || (!status.canEdit && !pinned) || Boolean(addingImage)}>
            {pinned ? "Показать на доске" : "Добавить на доску"}
        </button>
        {pinMessage && <p className="save-status" role="status">{pinMessage}</p>}
    </>;
    const statusText = status.text === "Только просмотр"
        ? "Только просмотр · " + (hasMarks ? "Записи на доске" : "На доске пока нет записей")
        : status.text;
    const showNotice = !["Доска синхронизирована", "Сохраняем доску…"].includes(status.text)
        || Boolean(addingImage || assetMessage || imagesUnavailable || (isExpanded && pinMessage));
    const expandButton = <button type="button" className="board-icon-button board-fullscreen" ref={fullscreenButton}
        aria-label={isExpanded ? "Свернуть доску" : "На весь экран"}
        title={isExpanded ? "Свернуть доску" : "На весь экран"} onClick={toggle}>
        <FullscreenIcon expanded={isExpanded} />
    </button>;
    const menuContent = <div className="board-menu-content" onClick={event => {
        if (event.target.closest(".board-presentation-menu button, .board-presentation-menu a")) closeActions();
    }}>
        <div className="board-menu-heading">
            <span>Материалы</span>
            <span className="board-menu-sync">{statusText}</span>
        </div>
        {presentationControls?.menu ?? (React.isValidElement(presentationControls) && presentationControls)}
        {status.canEdit && <>
            <button type="button" disabled={Boolean(addingImage)}
                onClick={() => { closeActions(); input.current.click(); }}
                title="Можно также вставить изображение из буфера обмена">
                <MenuIcon path="M3 5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z M3 17l6-6 4 4 3-3 5 5 M15 8h.1" />
                Загрузить изображение
            </button>
            {pinAction && <button type="button" disabled={Boolean(addingImage)}
                onClick={() => { closeActions(); void pinTask(); }}>
                <MenuIcon path="M14 3H5v18h14V8z M14 3v5h5 M9 12h6 M9 16h4" />
                {pinned ? "Показать на доске" : "Добавить на доску"}
            </button>}
            {!slide && pinnedTasks.get(taskID) &&
                <button type="button" onClick={unlockCondition}>Разблокировать условие</button>}
            <button type="button" onClick={() => {
                closeActions();
                editor.toggleSidebar({ name: "default", tab: "library", force: true });
            }}>
                <MenuIcon path="M12 6Q7 3 2 5v14q5-2 10 1 5-3 10-1V5q-5-2-10 1v14" />
                Библиотека
            </button>
        </>}
        <div className="board-menu-view">
            <div className="board-zoom" role="group" aria-label="Масштаб доски">
                <button type="button" aria-label="Уменьшить масштаб" disabled={!editor || zoom <= 10}
                    onClick={() => changeZoom(editor, 1 / 1.25)}>−</button>
                <output aria-label="Текущий масштаб">{zoom}%</output>
                <button type="button" aria-label="Увеличить масштаб" disabled={!editor || zoom >= 400}
                    onClick={() => changeZoom(editor, 1.25)}>+</button>
                <button type="button" disabled={!status.ready}
                    onClick={() => { closeActions(); editor.scrollToContent(undefined, { fitToContent: true }); }}>Уместить</button>
            </div>
            {status.canEdit && <StrokeControls editor={editor} canEdit />}
        </div>
        <div className="board-downloads">
            <span>Скачать доску</span>
            {["png", "svg"].map(format =>
                <button key={format} type="button" disabled={!status.ready || exporting}
                    aria-label={"Скачать доску как " + format.toUpperCase()}
                    onClick={() => exportBoard(format)}>{format.toUpperCase()}</button>)}
        </div>
    </div>;
    return <div className="board-editor" data-expanded={expanded} data-can-edit={status.canEdit} ref={panel}>
        {pinAction && !isExpanded && createPortal(pinAction, pinTarget)}
        {presentationControls?.overlay}
        {status.canEdit ? <input ref={input} type="file" accept="image/png,image/jpeg" hidden onChange={event => {
            void insertImage(event.target.files[0]);
            event.target.value = "";
        }} /> : <>
            <details className="board-read-menu" ref={actions}>
                <summary className="board-icon-button" role="button" title="Меню доски" aria-label="Меню доски">
                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true">
                        <path d="M4 6h16M4 12h16M4 18h16" />
                    </svg>
                </summary>
                {menuContent}
            </details>
            {expandButton}
        </>}
        <div className={showNotice ? "board-notice" : "board-visually-hidden"}>
            <p className="save-status" id="solve-board-status" role="status">{statusText}</p>
            <div className="board-recovery">
                {status.canReconnect && <button type="button" className="secondary-button"
                    onClick={() => session.current?.connect()}>Подключиться снова</button>}
                {status.canRetryDraft && <button type="button" className="secondary-button" onClick={() => {
                    if (!status.retryOverwritesObjects || window.confirm("Применить свои правки поверх текущего состояния доски?")) {
                        session.current?.retryDraft();
                    }
                }}>{status.retryOverwritesObjects ? "Применить мои правки" : "Повторить сохранение"}</button>}
                {status.canDiscardDraft && <button type="button" className="secondary-button" onClick={() => {
                    if (window.confirm("Удалить несохранённые правки этой доски?")) session.current?.discardDraft();
                }}>Отменить мои правки</button>}
                {imagesUnavailable && <button type="button" className="secondary-button" onClick={() => {
                    if (assets.current) void refreshImages(editor.getSceneElements(), assets.current);
                }}>Загрузить изображения снова</button>}
            </div>
            {(addingImage || assetMessage || imagesUnavailable) && <p className="save-status" role="status">
                {addingImage || assetMessage || "Часть изображений недоступна."}
            </p>}
            {isExpanded && pinMessage && <p className="save-status" role="status">{pinMessage}</p>}
        </div>
        <div className="solve-board-canvas" ref={canvas}
            onDragOver={event => { if (event.dataTransfer.types.includes("Files")) event.preventDefault(); }}
            onDropCapture={event => {
                if (!status.canEdit) { event.preventDefault(); event.stopPropagation(); return; }
                if (presentationControls?.onDrop?.(event)) return;
                insertTransferredImage(event, event.dataTransfer.files[0]);
            }}>
            <Excalidraw excalidrawAPI={setEditor} UIOptions={editorOptions} langCode="ru-RU" gridModeEnabled
                renderTopRightUI={() => status.canEdit ? expandButton : null}
                theme={theme} viewModeEnabled={!status.canEdit} validateEmbeddable={false}
                onPaste={data => status.canEdit && !boardImageIDs(data.elements || []).some(id => !Object.hasOwn(editor?.getFiles() || {}, id))}
                onChange={(elements, appState) => {
                    if (connection.current.canEdit) session.current?.edit(elements);
                    const nextPinnedTasks = new Map();
                    for (const element of elements) {
                        const task = element.customData?.taskCondition;
                        if (!element.isDeleted && task) {
                            nextPinnedTasks.set(task, Boolean(element.locked || nextPinnedTasks.get(task)));
                        }
                    }
                    setPinnedTasks(previous => previous.size === nextPinnedTasks.size &&
                        [...previous].every(([id, locked]) => nextPinnedTasks.get(id) === locked) ? previous : nextPinnedTasks);

                    setZoom(Math.round(appState.zoom.value * 100));
                }}>
                <MainMenu>
                    {menuContent}
                    <MainMenu.Separator />
                    <MainMenu.DefaultItems.SearchMenu />
                    <MainMenu.DefaultItems.Help />
                    {!slide && <MainMenu.DefaultItems.ClearCanvas />}
                    <MainMenu.DefaultItems.ChangeCanvasBackground />
                </MainMenu>
            </Excalidraw>
            {!status.canEdit && <div className="board-read-surface" tabIndex={0} role="region"
                aria-label="Просмотр доски. Для перемещения используйте клавиши со стрелками или перетащите холст."
                onPointerDown={event => {
                    if (event.button !== 0) return;
                    event.currentTarget.focus(); event.currentTarget.setPointerCapture(event.pointerId);
                    drag.current = {x:event.clientX, y:event.clientY};
                }}
                onPointerMove={event => {
                    if (!drag.current || !event.currentTarget.hasPointerCapture(event.pointerId)) return;
                    pan(event.clientX-drag.current.x, event.clientY-drag.current.y);
                    drag.current = {x:event.clientX, y:event.clientY};
                }}
                onLostPointerCapture={() => {drag.current=null;}}
                onKeyDown={event => {
                    const deltas={ArrowLeft:[48,0],ArrowRight:[-48,0],ArrowUp:[0,48],ArrowDown:[0,-48]};
                    if (Object.hasOwn(deltas,event.key)) {event.preventDefault(); pan(...deltas[event.key]);}
                }} />}
        </div>
    </div>;
}

export function mountEditor(container, setPending) {
    const root = createRoot(container);
    return {
        show(board, url, attemptID, taskID) {
            root.render(<PresentationEditor key={board.id} board={board} setPending={setPending}
                renderEditor={(active, onPending, controls) => {
                    const socket = active.slide ? boardSocketURL(active.ws_path, new URL(window.location.href)) : url;
                    return <BoardEditor key={active.id} boardID={active.id} url={socket} slide={active.slide} continuous={active.continuous}
                        attemptID={attemptID} taskID={taskID} setPending={onPending} presentationControls={controls} />;
                }} />);
        },
        close() {
            root.unmount();
        },
    };
}
