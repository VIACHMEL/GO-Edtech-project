import React, { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { CaptureUpdateAction, newElementWith } from "@excalidraw/excalidraw";

const GEOMETRIC_TYPES = new Set(["rectangle", "diamond", "ellipse", "line", "arrow"]);
const MIN_WIDTH = 1;
const MAX_WIDTH = 16;
const EMPTY_STYLE = { width: 2, multipleWidths: false, canSetWidth: false };

export const SMOOTH_STROKE_DEFAULTS = { currentItemRoughness: 0 };

export function smoothGeometricStrokes(elements) {
    // Keep scene versions so opening a board does not publish edits to old figures.
    return elements.map(element => GEOMETRIC_TYPES.has(element.type) && element.roughness !== 0
        ? { ...element, roughness: 0 }
        : element);
}

function supportsWidth(type) {
    return type === "freedraw" || GEOMETRIC_TYPES.has(type);
}

function selectedStrokes(elements, selectedElementIds) {
    return elements.filter(element => !element.isDeleted && !element.locked &&
        selectedElementIds[element.id] && supportsWidth(element.type));
}

function readStyle(elements, appState) {
    const selected = selectedStrokes(elements, appState.selectedElementIds);
    const width = selected[0]?.strokeWidth ?? appState.currentItemStrokeWidth;
    return {
        width: Math.min(MAX_WIDTH, Math.max(MIN_WIDTH, width)),
        multipleWidths: selected.some(element => element.strokeWidth !== width),
        canSetWidth: selected.length > 0 || supportsWidth(appState.activeTool.type),
    };
}

function setSelectedWidth(editor, width) {
    const appState = editor.getAppState();
    const scene = editor.getSceneElementsIncludingDeleted();
    const selected = new Set(selectedStrokes(scene, appState.selectedElementIds));
    editor.updateScene({
        appState: { currentItemStrokeWidth: width },
        elements: scene.map(element => selected.has(element) && element.strokeWidth !== width
            ? newElementWith(element, { strokeWidth: width })
            : element),
        captureUpdate: CaptureUpdateAction.IMMEDIATELY,
    });
}

export function StrokeControls({ editor, canvas }) {
    const [style, setStyle] = useState(EMPTY_STYLE);
    const [target, setTarget] = useState(null);
    const [previewWidth, setPreviewWidth] = useState(null);
    const dragging = useRef(false);

    useEffect(() => {
        if (!editor) return;
        function synchronize(elements, appState) {
            const next = readStyle(elements, appState);
            setStyle(previous => previous.width === next.width && previous.multipleWidths === next.multipleWidths &&
                previous.canSetWidth === next.canSetWidth ? previous : next);
        }
        synchronize(editor.getSceneElements(), editor.getAppState());
        return editor.onChange(synchronize);
    }, [editor]);

    useEffect(() => {
        const root = canvas.current;
        const slot = document.createElement("div");
        slot.className = "board-stroke-controls";
        // Excalidraw mounts the opacity control when the desktop or mobile style panel opens.
        function synchronizePanel() {
            const opacity = root.querySelector('[data-testid="opacity"]')?.closest("label");
            if (opacity && opacity.nextElementSibling !== slot) opacity.after(slot);
            if (!opacity) slot.remove();
            setTarget(opacity ? slot : null);
        }
        const observer = new MutationObserver(synchronizePanel);
        observer.observe(root, { childList: true, subtree: true });
        synchronizePanel();
        return () => {
            observer.disconnect();
            slot.remove();
        };
    }, [canvas]);

    function setWidth(width) {
        setSelectedWidth(editor, width);
    }

    function finishDrag(event) {
        if (!dragging.current) return;
        dragging.current = false;
        setWidth(event.currentTarget.valueAsNumber);
        setPreviewWidth(null);
    }

    if (!target || !style.canSetWidth) return null;
    const width = previewWidth ?? style.width;
    const multipleWidths = previewWidth === null && style.multipleWidths;
    const fill = (width - MIN_WIDTH) / (MAX_WIDTH - MIN_WIDTH) * 100;
    return createPortal(<div role="group" aria-label="Толщина линии">
        <div className="board-stroke-heading">
            <span>Толщина линии</span>
            <output aria-label="Текущая толщина">{multipleWidths ? "—" : width}</output>
        </div>
        <div className="board-stroke-width">
            <button type="button" aria-label="Уменьшить толщину на 1" disabled={width <= MIN_WIDTH}
                onClick={() => setWidth(width - 1)}>−1</button>
            <span className="range-wrapper"><input className="range-input" type="range"
                min={MIN_WIDTH} max={MAX_WIDTH} step="1" value={width} aria-label="Толщина линии"
                style={{ background: `linear-gradient(to right, var(--color-slider-track) ${fill}%, var(--button-bg) ${fill}%)` }}
                aria-valuetext={multipleWidths ? "Разная толщина" : String(width)}
                onPointerDown={() => { dragging.current = true; }}
                onPointerUp={finishDrag} onBlur={finishDrag}
                onPointerCancel={() => { dragging.current = false; setPreviewWidth(null); }}
                onChange={event => {
                    if (dragging.current) setPreviewWidth(event.currentTarget.valueAsNumber);
                    else setWidth(event.currentTarget.valueAsNumber);
                }} /></span>
            <button type="button" aria-label="Увеличить толщину на 1" disabled={width >= MAX_WIDTH}
                onClick={() => setWidth(width + 1)}>+1</button>
        </div>
    </div>, target);
}
