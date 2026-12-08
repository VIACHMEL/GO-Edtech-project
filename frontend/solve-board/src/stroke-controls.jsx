import React, { useEffect, useRef, useState } from "react";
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

export function StrokeControls({ editor, canEdit }) {
    const [style, setStyle] = useState(EMPTY_STYLE);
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

    function setWidth(width) {
        if (!canEdit) return;
        setSelectedWidth(editor, width);
    }

    function finishDrag(event) {
        if (!dragging.current) return;
        dragging.current = false;
        setWidth(event.currentTarget.valueAsNumber);
        setPreviewWidth(null);
    }

    if (!canEdit) return null;
    const width = previewWidth ?? style.width;
    const multipleWidths = previewWidth === null && style.multipleWidths;
    return <div className="board-stroke-controls">
        <label className="board-stroke-width">
            <span>Толщина линии</span>
            <input type="range" min={MIN_WIDTH} max={MAX_WIDTH} step="1" value={width}
                disabled={!style.canSetWidth} aria-valuetext={multipleWidths ? "Разная толщина" : String(width)}
                onPointerDown={() => { dragging.current = true; }}
                onPointerUp={finishDrag} onBlur={finishDrag}
                onPointerCancel={() => { dragging.current = false; setPreviewWidth(null); }}
                onChange={event => {
                    if (dragging.current) setPreviewWidth(event.currentTarget.valueAsNumber);
                    else setWidth(event.currentTarget.valueAsNumber);
                }} />
            <output aria-hidden="true">{multipleWidths ? "—" : width}</output>
        </label>
    </div>;
}
