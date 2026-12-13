import assert from "node:assert/strict";
import test from "node:test";

import { currentPresentationPage, getPresentationBoard, presentationRequest, validatePresentationFile } from "../src/board-presentation.js";

const parent = { id: 21, ws_path: "/ws/boards/21" };
const deck = {
    selected_slide: 2,
    slides: [
        { number: 1, board_id: 22, ws_path: "/ws/boards/22" },
        { number: 2, board_id: 23, ws_path: "/ws/boards/23" },
    ],
};

test("follows the saved selection without leaving a slide with pending edits", () => {
    const first = getPresentationBoard(parent, { ...deck, selected_slide: 1 }, true, parent, false);
    assert.deepEqual(first, { id: 22, ws_path: "/ws/boards/22", slide: 1 });
    assert.equal(getPresentationBoard(parent, deck, true, first, true), first);
    assert.deepEqual(getPresentationBoard(parent, deck, true, first, false), {
        id: 23, ws_path: "/ws/boards/23", slide: 2,
    });
    assert.equal(getPresentationBoard(parent, deck, false, first, false), parent);
});

test("uploads the original bytes with a URL-encoded name", async () => {
    const file = new Blob(["pptx"]);
    Object.defineProperty(file, "name", { value: "Урок 14.pptx" });
    const request = presentationRequest(21, { file });
    assert.equal(request.url, "/api/v1/boards/21/presentation");
    assert.equal(request.options.method, "POST");
    assert.equal(request.options.body, file);
    assert.equal(request.options.headers["X-Presentation-Filename"], encodeURIComponent(file.name));
});

test("requests a saved selection without relying on cached GETs", () => {
    assert.equal(presentationRequest(21).options.cache, "no-store");
    const request = presentationRequest(21, { slide: 2 });
    assert.equal(request.options.method, "PUT");
    assert.deepEqual(JSON.parse(request.options.body), { selected_slide: 2 });
});


test("the 10 MiB limit applies to a PPTX, not the board image cap", () => {
    assert.equal(validatePresentationFile({ name: "Мой урок.PPTX", size: 10 * 1024 * 1024 }), "");
    assert.match(validatePresentationFile({ name: "lesson.pptx", size: 10 * 1024 * 1024 + 1 }), /10 МиБ/);
    assert.ok(validatePresentationFile({ name: "lesson.pdf", size: 150 }));
    assert.ok(validatePresentationFile({ name: "empty.pptx", size: 0 }));
});

test("continuous presentation has one shared socket with a local viewport", () => {
    const continuous = { ...deck, layout: "continuous", slide_count: 21, selected_slide: 1, slides: [deck.slides[0]] };
    const board = getPresentationBoard(parent, continuous, true, parent, false);
    assert.deepEqual(board, { id: 22, ws_path: "/ws/boards/22", slide: 1, continuous: true });
    assert.equal(getPresentationBoard(parent, continuous, false, board, true), board);
    const file = { name: "lesson.pptx" };
    assert.equal(presentationRequest(21, { file, layout: "continuous" }).options.headers["X-Presentation-Layout"], "continuous");
    assert.equal(presentationRequest(21, { file, layout: "slides" }).options.headers["X-Presentation-Layout"], "slides");
    const pages = [{ y: 0, height: 675 }, { y: 723, height: 675 }, { y: 1446, height: 675 }];
    assert.equal(currentPresentationPage(pages, { scrollY: 0, height: 675, zoom: { value: 1 } }), 0);
    assert.equal(currentPresentationPage(pages, { scrollY: -723, height: 675, zoom: { value: 1 } }), 1);
    assert.equal(currentPresentationPage(pages, { scrollY: -1000, height: 675, zoom: { value: .5 } }), 2);
    assert.equal(currentPresentationPage(pages, { scrollY: -10000, height: 675, zoom: { value: 1 } }), 2);
});
