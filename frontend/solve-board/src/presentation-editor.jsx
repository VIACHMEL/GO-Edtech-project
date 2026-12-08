import React, { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";

import { getPresentationBoard, presentationRequest } from "./board-presentation.js";

const fileType = ".pptx,application/vnd.openxmlformats-officedocument.presentationml.presentation";
const messageByStatus = {
    400: "Не удалось прочитать презентацию или выбрать слайд.",
    401: "Сеанс закончился. Войдите снова.",
    403: "Нет доступа к этому действию.",
    404: "Презентация недоступна.",
    409: "Состояние доски изменилось. Обновляем данные.",
    413: "Презентация превышает допустимый размер.",
    415: "Выберите презентацию в формате PPTX.",
    422: "Не удалось открыть слайды этого PPTX.",
    503: "Обработка презентаций временно недоступна.",
};

async function readPresentation(boardID, action) {
    const { url, options } = presentationRequest(boardID, action);
    const response = await fetch(url, options);
    if (!response.ok) {
        const fallback = messageByStatus[response.status] || "Не удалось обновить презентацию.";
        if (action.file && response.headers.get("content-type")?.startsWith("text/plain")) {
            const reason = (await response.text()).trim();
            if (reason && reason.length <= 240) throw new Error(reason);
        }
        throw new Error(fallback);
    }
    return response.json();
}

export function PresentationEditor({ board, setPending, renderEditor }) {
    const [state, setState] = useState(null);
    const [showSlides, setShowSlides] = useState(true);
    const [pending, setPendingState] = useState(false);
    const [working, setWorking] = useState(false);
    const [message, setMessage] = useState("");
    const activeBoard = useRef(board);
    const pendingEdit = useRef(false);
    const request = useRef(null);
    const generation = useRef(0);
    const input = useRef(null);
    const mounted = useRef(false);
    const { presentation, can_edit: canEdit, can_upload: canUpload } = state ?? {};
    const active = getPresentationBoard(board, presentation, showSlides, activeBoard.current, pending);
    useLayoutEffect(() => { activeBoard.current = active; }, [active]);

    useEffect(() => {
        mounted.current = true;
        const stop = new AbortController();
        let timer;
        async function refresh() {
            const started = generation.current;
            if (!request.current) {
                try {
                    const snapshot = await readPresentation(board.id, {
                        signal: AbortSignal.any([stop.signal, AbortSignal.timeout(6000)]),
                    });
                    if (!stop.signal.aborted && started === generation.current) setState(snapshot);
                } catch {
                    // The board itself stays usable while metadata temporarily fails.
                }
            }
            if (!stop.signal.aborted) timer = window.setTimeout(refresh, 2000);
        }
        void refresh();
        return () => {
            mounted.current = false;
            stop.abort();
            request.current?.abort();
            window.clearTimeout(timer);
        };
    }, [board.id]);

    const onPending = useCallback(value => {
        pendingEdit.current = value;
        setPendingState(value);
        setPending(value);
    }, [setPending]);

    async function change(action) {
        if (pendingEdit.current || request.current) return;
        const controller = new AbortController();
        request.current = controller;
        generation.current += 1;
        setWorking(true);
        setMessage(action.file ? "Открываем слайды…" : "");
        try {
            const signal = AbortSignal.any([controller.signal, AbortSignal.timeout(action.file ? 90000 : 8000)]);
            const saved = await readPresentation(board.id, { ...action, signal });
            if (controller.signal.aborted) return;
            setState(saved);
            setShowSlides(true);
            setMessage("");
        } catch (error) {
            if (!controller.signal.aborted) setMessage(error.message || "Не удалось обновить презентацию.");
        } finally {
            if (request.current === controller) request.current = null;
            if (mounted.current) setWorking(false);
        }
    }

    const inSlides = Boolean(active.slide);
    const slides = presentation?.slides ?? [];
    const position = slides.findIndex(item => item.number === active.slide);
    const controls = (canUpload || presentation || message) && <div className="board-presentation" aria-label="Презентация на доске">
        {canUpload && <>
            <button type="button" className="secondary-button" disabled={pending || working} onClick={() => input.current.click()}>
                Прикрепить PPTX
            </button>
            <input ref={input} type="file" accept={fileType} hidden onChange={event => {
                const file = event.target.files[0];
                event.target.value = "";
                if (file) void change({ file });
            }} />
        </>}
        {presentation && <>
            <span className="board-presentation-name" title={presentation.filename}>{presentation.filename}</span>
            <button type="button" className="secondary-button" disabled={pending || working}
                onClick={() => setShowSlides(!inSlides)}>{inSlides ? "К доске" : "Показать слайды"}</button>
            {inSlides && <div className="board-presentation-navigation" role="group" aria-label="Слайды">
                <button type="button" className="secondary-button" aria-label="Предыдущий слайд"
                    disabled={pending || working || !canEdit || position <= 0}
                    onClick={() => change({ slide: slides[position - 1].number })}>‹</button>
                <output aria-label="Текущий слайд">Слайд {position + 1} из {slides.length}</output>
                <button type="button" className="secondary-button" aria-label="Следующий слайд"
                    disabled={pending || working || !canEdit || position < 0 || position >= slides.length - 1}
                    onClick={() => change({ slide: slides[position + 1].number })}>›</button>
            </div>}
            <a className="text-link" href={`/api/v1/boards/${board.id}/presentation/original`}>Скачать PPTX</a>
        </>}
        {message && <p className="save-status" role="status">{message}</p>}
    </div>;
    return renderEditor(active, onPending, controls);
}
