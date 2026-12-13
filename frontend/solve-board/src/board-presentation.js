export function getPresentationBoard(parent, presentation, showSlides, previous, pending) {
    if (pending) return previous;
    const slide = showSlides && presentation?.slides.find(item => item.number === presentation.selected_slide);
    if (!slide) return parent;
    return { id: slide.board_id, ws_path: slide.ws_path, slide: slide.number,
        ...(presentation.layout === "continuous" ? { continuous: true } : {}) };
}

export function validatePresentationFile(file) {
    if (!file?.name?.toLowerCase().endsWith(".pptx") || !file.size) return "Выберите непустой файл PPTX.";
    return file.size > 10 * 1024 * 1024 ? "Размер презентации должен быть до 10 МиБ." : "";
}

// In a vertical deck, the nearest page to the centre of the viewport
// determines the local indicator. No camera movement is sent to peers.
export function currentPresentationPage(pages, { scrollY, height, zoom }) {
    const centre = height / (2 * zoom.value) - scrollY;
    let nearest = 0, distance = Infinity;
    pages.forEach(({ y, height }, index) => {
        const d = Math.abs(y + height / 2 - centre);
        if (d < distance) { nearest = index; distance = d; }
    });
    return nearest;
}

export function presentationRequest(boardID, { file, slide, signal, layout = "slides" } = {}) {
    const url = `/api/v1/boards/${boardID}/presentation`;
    const options = { cache: "no-store", signal };
    if (file) {
        Object.assign(options, {
            method: "POST",
            headers: {
                "Content-Type": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
                "X-Presentation-Filename": encodeURIComponent(file.name),
                "X-Presentation-Layout": layout,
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
