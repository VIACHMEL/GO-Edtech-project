import assert from "node:assert/strict";
import test from "node:test";
import { conditionPages } from "../src/task-condition.js";

test("keeps a short condition on one page", () => {
    assert.deepEqual(conditionPages(220, [10, 150, 220], 1000), [{ top: 0, height: 220 }]);
});

test("breaks between content blocks and covers the entire condition", () => {
    assert.deepEqual(conditionPages(2310, [680, 940, 1500, 1730, 2310], 1000), [
        { top: 0, height: 940 },
        { top: 940, height: 790 },
        { top: 1730, height: 580 },
    ]);
});

test("keeps consecutive slices if a single block exceeds a page", () => {
    assert.deepEqual(conditionPages(1325, [], 1000), [
        { top: 0, height: 1000 },
        { top: 1000, height: 325 },
    ]);
});
