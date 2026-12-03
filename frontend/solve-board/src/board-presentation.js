export function getPresentationBoard(parent, presentation, showSlides, previous, pending) {
    if (pending) return previous;
    const slide = showSlides && presentation?.slides.find(item => item.number === presentation.selected_slide);
    if (!slide) return parent;
    return { id: slide.board_id, ws_path: slide.ws_path, slide: slide.number };
}

export function presentationRequest(boardID, { file, slide, signal } = {}) {
    const url = `/api/v1/boards/${boardID}/presentation`;
    const options = { cache: "no-store", signal };
    if (file) {
        Object.assign(options, {
            method: "POST",
            headers: {
                "Content-Type": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
                "X-Presentation-Filename": encodeURIComponent(file.name),
            },
            body: file,
        });
    } else if (slide !== undefined) {
        Object.assign(options, {
            method: "PUT",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ selected_slide: slide }),
        });
    }
    return { url, options };
}
