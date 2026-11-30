import assert from "node:assert/strict";
import test from "node:test";

async function selectedTask(query, remembered) {
    let clicked;
    globalThis.location = { href: "http://127.0.0.1/solve/?attempt=7" + query };
    globalThis.sessionStorage = { getItem() { return remembered; } };
    const container = { dataset: { currentIndex: "0" }, addEventListener() {} };
    globalThis.document = {
        getElementById(id) {
            if (id === "variant-data") return { textContent: JSON.stringify({
                id: 7, tasks: [
                    { id: 1, board: { id: 10 } },
                    { id: 2, board: { id: 20 } },
                    { id: 3, board: { id: 30 } },
                ],
            }) };
            return container;
        },
        querySelector(selector) {
            return { disabled: false, click() { clicked = selector; } };
        },
    };
    try {
        await import(`../src/solve-board.js?navigation=${encodeURIComponent(query)}`);
        return clicked;
    } finally {
        delete globalThis.location;
        delete globalThis.sessionStorage;
        delete globalThis.document;
    }
}

test("a board card opens its board even when another task was remembered", async () => {
    assert.equal(await selectedTask("&board=20", "2"), '[data-task-index="1"]');
});

test("an unavailable board falls back to the remembered task", async () => {
    assert.equal(await selectedTask("&board=999", "2"), '[data-task-index="2"]');
});
