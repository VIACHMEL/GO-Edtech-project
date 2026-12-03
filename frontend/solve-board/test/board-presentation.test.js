import assert from "node:assert/strict";
import test from "node:test";

import { getPresentationBoard, presentationRequest } from "../src/board-presentation.js";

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
