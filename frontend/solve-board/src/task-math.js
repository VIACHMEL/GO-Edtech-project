const conditionSelector = ".task-condition";
const delimiters = [
    { left: "\\(", right: "\\)", display: false },
    { left: "\\[", right: "\\]", display: true },
    { left: "$$", right: "$$", display: true },
];
const pending = new Set();
let renderer;
let queued = false;

function schedule(element) {
    if (element?.matches(conditionSelector)) pending.add(element);
    if (!queued && pending.size) {
        queued = true;
        void renderPending();
    }
}

async function renderPending() {
    try {
        renderer ??= (await import("katex/contrib/auto-render")).default;
        observer.disconnect();
        for (const condition of pending) {
            if (!condition.isConnected) continue;
            renderer(condition, {
                delimiters, trust: false, throwOnError: true, maxExpand: 200, maxSize: 8,
                output: "mathml", errorCallback() {},
                ignoredTags: ["script", "noscript", "style", "textarea", "pre", "code", "option", "math"],
            });
        }
    } catch {
        // The original condition remains readable when the renderer is unavailable.
    } finally {
        pending.clear();
        queued = false;
        observe();
    }
}

const observer = new MutationObserver(records => {
    for (const record of records) {
        schedule(record.target.closest?.(conditionSelector));
        for (const node of record.addedNodes) {
            if (!(node instanceof Element)) continue;
            schedule(node);
            node.querySelectorAll(conditionSelector).forEach(schedule);
        }
    }
});

function observe() {
    observer.observe(document.body, { childList: true, subtree: true });
}

observe();
document.querySelectorAll(conditionSelector).forEach(schedule);
