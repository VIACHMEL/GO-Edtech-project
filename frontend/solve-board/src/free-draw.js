import { mutateElement } from "@excalidraw/excalidraw";

const MOUSE_PRESSURE = 0.5;

export function configureFreeDraw(editor, canvas) {
    let activeStroke = null;
    let existingStarts = null;

    function rememberExistingStarts(event) {
        existingStarts = null;
        if (editor.getAppState().activeTool.type !== "freedraw" ||
            (event.pointerType !== "mouse" && event.pointerType !== "pen")) return;
        existingStarts = new Set(editor.getSceneElements().filter(isStrokeStart).map(element => element.id));
    }
    canvas.addEventListener("pointerdown", rememberExistingStarts, true);

    const unsubscribeDown = editor.onPointerDown((tool, _state, event) => {
        activeStroke = null;
        const starts = existingStarts;
        existingStarts = null;
        if (tool.type !== "freedraw" || !starts) return;

        // The editor inserts the stroke before emitting pointerdown. In a frame,
        // it inserts the stroke before the frame element, outside the end of the list.
        const stroke = editor.getSceneElements().find(element => isStrokeStart(element) && !starts.has(element.id));
        if (!stroke) return;

        const isMouse = event.pointerType === "mouse";
        mutateElement(stroke, {
            simulatePressure: false,
            pressures: [isMouse ? MOUSE_PRESSURE : event.pressure],
        });
        activeStroke = { id: stroke.id, pointerId: event.pointerId, isMouse };
    });

    const unsubscribeUp = editor.onPointerUp((_tool, _state, event) => {
        if (!activeStroke || activeStroke.pointerId !== event.pointerId) return;
        const { id, isMouse } = activeStroke;
        activeStroke = null;

        // The editor appends the release point after notifying listeners. It can
        // duplicate the last move, and a mouse release reports zero pressure.
        queueMicrotask(() => {
            const stroke = editor.getSceneElements().find(element => element.id === id);
            if (stroke?.type !== "freedraw") return;
            let { points, pressures } = stroke;
            const last = points.at(-1);
            const previous = points.at(-2);
            // Keep the two points Excalidraw uses to represent a click-sized dot.
            if (points.length > 2 && last[0] === previous[0] && last[1] === previous[1]) {
                points = points.slice(0, -1);
                pressures = pressures.slice(0, -1);
            }
            if (isMouse) pressures = points.map(() => MOUSE_PRESSURE);
            if (pressures !== stroke.pressures) mutateElement(stroke, { points, pressures });
        });
    });

    return () => {
        canvas.removeEventListener("pointerdown", rememberExistingStarts, true);
        unsubscribeDown();
        unsubscribeUp();
    };
}

function isStrokeStart(element) {
    return element.type === "freedraw" && element.points.length === 1;
}
