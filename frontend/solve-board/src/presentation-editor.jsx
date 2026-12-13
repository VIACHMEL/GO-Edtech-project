import React, { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";

import { getPresentationBoard, presentationRequest, validatePresentationFile } from "./board-presentation.js";

import "./presentation.css";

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
    const [incoming, setIncoming] = useState(null);
    const [layout, setLayout] = useState("continuous");
    const [page, setPage] = useState(0);
    const viewport = useRef(null);
    const dialog = useRef(null);
    const [showSlides, setShowSlides] = useState(true);
    const [pending, setPendingState] = useState(false);
    const [working, setWorking] = useState(false);
    const [message, setMessage] = useState("");
    const activeBoard = useRef(board);
    const uploading = useRef(false);
    const pendingEdit = useRef(false);
    const request = useRef(null);
    const generation = useRef(0);
    const input = useRef(null);
    const mounted = useRef(false);
    const { presentation, can_edit: canEdit, can_upload: canUpload } = state ?? {};
    const active = getPresentationBoard(board, presentation, showSlides, activeBoard.current, pending);
    useLayoutEffect(() => { activeBoard.current = active; }, [active]);

    useEffect(() => {
        if (incoming && canUpload && !dialog.current?.open) dialog.current?.showModal();
        if (!canUpload && incoming) setIncoming(null);
    }, [incoming, canUpload]);
    useEffect(() => {
        if (!active.continuous) setPage(0);
    }, [active.continuous]);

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
        setPending(value || uploading.current);
    }, [setPending]);

    async function change(action) {
        if (pendingEdit.current || request.current) return;
        const controller = new AbortController();
        request.current = controller;
        generation.current += 1;
        if (action.file) {
            uploading.current = true;
            setPending(true);
        }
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
            if (mounted.current) {
                if (action.file) {
                    uploading.current = false;
                    setPending(pendingEdit.current);
                }
                setWorking(false);
            }
        }
    }

    function chooseFile(file) {
        if (!file) return;
        if (!canUpload || working || pendingEdit.current) {
            setMessage(presentation ? "К этой доске уже прикреплена презентация." :
                pendingEdit.current || working ? "Дождитесь сохранения доски." : "Презентацию может прикрепить преподаватель.");
            return;
        }
        const error = validatePresentationFile(file);
        setMessage(error);
        if (!error) setIncoming(file);
    }

    function onDrop(event) {
        const file = event.dataTransfer.files[0];
        if (!file?.name.toLowerCase().endsWith(".pptx")) return false;
        event.preventDefault();
        event.stopPropagation();
        chooseFile(file);
        return true;
    }

    const inSlides = Boolean(active.slide);
    const slides = presentation?.slides ?? [];
    const count = presentation?.slide_count ?? slides.length;
    const position = active.continuous ? page : slides.findIndex(item => item.number === active.slide);
    const canNavigate = active.continuous || (!pending && !working && canEdit);
    function navigate(index) {
        if (active.continuous) viewport.current?.(index);
        else if (slides[index]) void change({ slide: slides[index].number });
    }

    const menu = (canUpload || presentation) && <div className="board-presentation-menu">
        {canUpload && <button type="button" disabled={pending || working} onClick={() => input.current?.click()}>
            Прикрепить PPTX <span>до 10 МиБ</span>
        </button>}
        {presentation && <>
            <span className="board-presentation-name" title={presentation.filename}>{presentation.filename}</span>
            {slides.length ? <button type="button" disabled={pending || working}
                onClick={() => setShowSlides(!inSlides)}>{inSlides ? "К доске" : "Показать слайды"}</button>
                : <span className="board-presentation-name">Слайды недоступны на доске</span>}
            <a href={`/api/v1/boards/${board.id}/presentation/original`}>Скачать PPTX</a>
        </>}
    </div>;
    const overlay = <>
        {canUpload && <input ref={input} type="file" accept={fileType} hidden onChange={event => {
            const file = event.target.files[0];
            event.target.value = "";
            chooseFile(file);
        }} />}
        {canUpload && <dialog className="board-presentation-dialog" ref={dialog} aria-labelledby="pptx-title"
            onClose={() => setIncoming(null)} onKeyDown={event => event.stopPropagation()}>
            <form onSubmit={event => {
                event.preventDefault();
                if (pending || working || !incoming) return;
                dialog.current.close();
                void change({ file: incoming, layout });
            }}>
                <h2 id="pptx-title">Как открыть презентацию?</h2>
                <p className="board-presentation-file">{incoming?.name}</p>
                <fieldset>
                    <legend className="board-visually-hidden">Расположение слайдов</legend>
                    <label>
                        <input type="radio" name="pptx-layout" value="continuous" checked={layout === "continuous"}
                            onChange={event => setLayout(event.target.value)} />
                        <span><strong>Лентой на одной доске</strong>
                            Слайды друг под другом. Листайте колёсиком или перемещайте доску рукой.</span>
                    </label>
                    <label>
                        <input type="radio" name="pptx-layout" value="slides" checked={layout === "slides"}
                            onChange={event => setLayout(event.target.value)} />
                        <span><strong>Отдельная доска для каждого слайда</strong>
                            Стрелки переключают слайд у обоих участников.</span>
                    </label>
                </fieldset>
                <p>До 10 МиБ и 30 слайдов. Выбранный режим сохранится на этой доске.</p>
                <div>
                    <button className="secondary-button" type="button" onClick={() => dialog.current.close()}>Отмена</button>
                    <button type="submit" className="button" disabled={pending || working}>Открыть</button>
                </div>
            </form>
        </dialog>}
        {(message || inSlides) && <div className="board-presentation-overlay">
            {message && <div role="status" className="board-presentation-status">
                <span>{message}</span>
                {!working && <button type="button" aria-label="Закрыть сообщение" onClick={() => setMessage("")}>×</button>}
            </div>}
            {inSlides && <div className="board-presentation-navigation" role="group" aria-label="Слайды">
                <button type="button" aria-label="Предыдущий слайд" title="Предыдущий слайд"
                    disabled={!canNavigate || position <= 0} onClick={() => navigate(position - 1)}>{active.continuous ? "↑" : "‹"}</button>
                <output aria-label="Текущий слайд">{position + 1} из {count}</output>
                <button type="button" aria-label="Следующий слайд" title="Следующий слайд"
                    disabled={!canNavigate || position < 0 || position >= count - 1} onClick={() => navigate(position + 1)}>{active.continuous ? "↓" : "›"}</button>
            </div>}
        </div>}
    </>;
    return renderEditor(active, onPending, { menu, overlay, onDrop, viewport, setPage });
}
