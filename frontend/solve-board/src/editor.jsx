import React, { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { createRoot } from "react-dom/client";
import {
    CaptureUpdateAction, convertToExcalidrawElements, Excalidraw, exportToBlob, exportToSvg,
} from "@excalidraw/excalidraw";
import "@excalidraw/excalidraw/index.css";
import { boardSocketURL, createBoardSession } from "./board-session.js";
import { boardImageIDs, createBoardImages } from "./board-images.js";
import { captureCondition } from "./task-condition.js";
import { PresentationEditor } from "./presentation-editor.jsx";
import "./editor.css";

const editorOptions = {
    canvasActions: { export: false, loadScene: false, saveToActiveFile: false },
    tools: { image: false },
};
const INITIAL_STATUS = { text: "Подключаем доску…", canEdit: false, ready: false };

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
            if (event.key !== "Escape" || event.defaultPrevented) return;
            setExpanded(false);
            button.current?.focus();
        }
        window.addEventListener("keydown", onEscape);
        return () => window.removeEventListener("keydown", onEscape);
    }, [expanded, button]);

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
            fileId: file.id, status: "saved", locked: true, groupIds: [groupID],
            customData: { taskCondition: taskID },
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
    editor.updateScene({
        elements: [...scene.filter(element => !ids.has(element.id)), ...elements],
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

function BoardEditor({ boardID, url, attemptID, taskID, setPending, slide, presentationControls }) {
    const [editor, setEditor] = useState(null);
    const [status, setStatus] = useState(INITIAL_STATUS);
    const [assetMessage, setAssetMessage] = useState("");
    const [imagesUnavailable, setImagesUnavailable] = useState(false);
    const [addingImage, setAddingImage] = useState("");
    const [pinMessage, setPinMessage] = useState("");
    const [pinnedTasks, setPinnedTasks] = useState(() => new Set());
    const [exporting, setExporting] = useState(false);
    const [zoom, setZoom] = useState(100);
    const [theme, setTheme] = useState(() => document.documentElement.dataset.theme === "midnight" ? "dark" : "light");
    const panel = useRef(null);
    const canvas = useRef(null);
    const fullscreenButton = useRef(null);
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

    useEffect(() => {
        const root = document.documentElement;
        const observer = new MutationObserver(() => {
            setTheme(root.dataset.theme === "midnight" ? "dark" : "light");
        });
        observer.observe(root, { attributes: true, attributeFilter: ["data-theme"] });
        return () => observer.disconnect();
    }, []);
    useEffect(() => () => captureRequest.current?.abort(), []);

    function fitSlide() {
        if (!slide || fittedSlide.current || !canvas.current?.clientWidth || !canvas.current?.clientHeight) return;
        const background = editor?.getSceneElements().find(element => element.id === "pptx-slide-background");
        if (!background) return;
        fittedSlide.current = true;
        editor.scrollToContent([background], { fitToContent: true, viewportZoomFactor: 0.9 });
    }

    useEffect(() => {
        if (!slide || !editor || !canvas.current) return;
        const observer = new ResizeObserver(fitSlide);
        observer.observe(canvas.current);
        return () => observer.disconnect();
    }, [editor, slide]);

    useEffect(() => {
        const surface = canvas.current;
        if (!editor || !surface) return;
        function zoomWithWheel(event) {
            const drawing = event.target.closest("canvas");
            if (!drawing || event.ctrlKey || event.metaKey || !event.deltaY) return;
            event.preventDefault();
            event.stopPropagation();
            const { left, top } = surface.getBoundingClientRect();
            const pixels = event.deltaY * (event.deltaMode === 1 ? 16 : event.deltaMode === 2 ? 120 : 1);
            changeZoom(editor, Math.exp(-Math.max(-120, Math.min(120, pixels)) / 600), {
                x: event.clientX - left, y: event.clientY - top,
            });
        }
        surface.addEventListener("wheel", zoomWithWheel, { capture: true, passive: false });
        return () => surface.removeEventListener("wheel", zoomWithWheel, true);
    }, [editor]);
    useEffect(() => { setPinMessage(""); }, [taskID]);

    async function refreshImages(elements, currentAssets) {
        const request = ++loadRequest.current;
        const loaded = await loadSceneImages(editor, currentAssets.images, elements);
        if (assets.current !== currentAssets || loadRequest.current !== request) return;
        const available = loaded.filter(result => result.status === "fulfilled").map(result => result.value);
        if (available.length) editor.addFiles(available);
        setImagesUnavailable(loaded.some(result => result.status === "rejected"));
    }

    useEffect(() => {
        if (!editor) return;
        function setAssetOwner(owner) {
            if ((assets.current?.owner ?? null) === owner) return;
            assets.current?.images.close();
            editor.resetScene();
            setImagesUnavailable(false);
            setAssetMessage("");
            assets.current = owner ? { owner, images: createBoardImages(boardID, owner) } : null;
        }

        const board = createBoardSession(url, {
            onScene(elements, { draftOwner }) {
                setAssetOwner(draftOwner);
                editor.updateScene({ elements, captureUpdate: CaptureUpdateAction.NEVER });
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

    function revealCondition(elements, force) {
        if (currentTask.current !== taskID) return;
        const container = panel.current?.closest("#solve-board");
        container?.dispatchEvent(new CustomEvent("solve:focus-board", { detail: { force } }));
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
            revealCondition(existing.slice(0, 1), true);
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
        if (elements?.length) revealCondition(elements.slice(0, 1), false);
    }

    function insertTransferredImage(event, files) {
        if (!files?.length || event.target.closest?.("input, textarea, [contenteditable=true]")) return;
        event.preventDefault();
        event.stopPropagation();
        void insertImage(files[0]);
    }

    async function exportBoard(format) {
        const current = assets.current;
        if (!current || exporting) return;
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
    return <div className="board-editor" data-expanded={expanded} ref={panel}>
        {pinTarget && !slide && createPortal(<>
            <button type="button" className="secondary-button" onClick={pinTask}
                disabled={!editor || (!status.canEdit && !pinned) || Boolean(addingImage)}>
                {pinned ? "Показать на доске" : "Добавить на доску"}
            </button>
            {pinMessage && <p className="save-status" role="status">{pinMessage}</p>}
        </>, pinTarget)}
        {presentationControls}
        <p className="save-status" id="solve-board-status" role="status">{status.text}</p>
        <div className="board-toolbar" role="group" aria-label="Управление доской">
            <button type="button" className="secondary-button" disabled={!status.canEdit || addingImage}
                onClick={() => input.current.click()}>Изображение</button>
            <input ref={input} type="file" accept="image/png,image/jpeg" hidden onChange={event => {
                void insertImage(event.target.files[0]);
                event.target.value = "";
            }} />
            <button type="button" className="secondary-button" disabled={!status.ready || exporting}
                onClick={() => exportBoard("png")}>PNG</button>
            <button type="button" className="secondary-button" disabled={!status.ready || exporting}
                onClick={() => exportBoard("svg")}>SVG</button>
            <button type="button" className="secondary-button" ref={fullscreenButton} aria-pressed={fullscreen || expanded}
                onClick={toggle}>{fullscreen || expanded ? "Свернуть доску" : "На весь экран"}</button>
            <div className="board-zoom" role="group" aria-label="Масштаб доски">
                <button type="button" className="secondary-button" aria-label="Уменьшить масштаб" disabled={!editor || zoom <= 10}
                    onClick={() => changeZoom(editor, 1 / 1.25)}>−</button>
                <output aria-label="Текущий масштаб">{zoom}%</output>
                <button type="button" className="secondary-button" aria-label="Увеличить масштаб" disabled={!editor || zoom >= 400}
                    onClick={() => changeZoom(editor, 1.25)}>+</button>
                <button type="button" className="secondary-button" disabled={!status.ready}
                    onClick={() => editor.scrollToContent(undefined, { fitToContent: true })}>Уместить</button>
            </div>
        </div>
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
        <div className="solve-board-canvas" ref={canvas}
            onPasteCapture={event => insertTransferredImage(event, event.clipboardData.files)}
            onDragOver={event => { if (event.dataTransfer.types.includes("Files")) event.preventDefault(); }}
            onDropCapture={event => insertTransferredImage(event, event.dataTransfer.files)}>
            <Excalidraw excalidrawAPI={setEditor} UIOptions={editorOptions} langCode="ru-RU" gridModeEnabled
                theme={theme} viewModeEnabled={!status.canEdit} validateEmbeddable={false}
                onPaste={data => !boardImageIDs(data.elements || []).some(id => !Object.hasOwn(editor?.getFiles() || {}, id))}
                onChange={(elements, appState) => {
                    session.current?.edit(elements);
                    const nextPinnedTasks = new Set(elements
                        .filter(element => !element.isDeleted && element.customData?.taskCondition)
                        .map(element => element.customData.taskCondition));
                    setPinnedTasks(previous => previous.size === nextPinnedTasks.size &&
                        [...previous].every(id => nextPinnedTasks.has(id)) ? previous : nextPinnedTasks);

                    setZoom(Math.round(appState.zoom.value * 100));
                }} />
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
                    return <BoardEditor key={active.id} boardID={active.id} url={socket} slide={active.slide}
                        attemptID={attemptID} taskID={taskID} setPending={onPending} presentationControls={controls} />;
                }} />);
        },
        close() {
            root.unmount();
        },
    };
}
