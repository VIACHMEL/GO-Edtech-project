/* Submit compact filters on change; keep an ordinary submit button when JavaScript is unavailable. */
document.querySelectorAll('form[data-work-filter]').forEach(form => {
    const select = form.querySelector('select');
    if (!select || typeof form.requestSubmit !== 'function') return;
    form.addEventListener('change', () => form.requestSubmit());
    const submit = form.querySelector('[data-enhanced-submit]');
    if (submit) submit.hidden = true;
});

const queue = document.querySelector(".work-inbox");
if (queue) {
    const query = new URLSearchParams(location.search);
    const key = "review-queue:" + JSON.stringify(["tab","student","sort","before_id"].map(k => query.get(k) || (k === "tab" ? "review" : "")));
    queue.addEventListener("click", e => {
        const row = e.target.closest("li[id^=queue-]");
        if (row && e.target.closest("a")) {
            try {sessionStorage.setItem(key, row.id);} catch {}
        }
    });
    if (!query.has("assignment")) {
        try {
            const id = sessionStorage.getItem(key);
            sessionStorage.removeItem(key);
            const row = id && document.getElementById(id);
            if (row) requestAnimationFrame(() => {row.scrollIntoView({block:"nearest"}); row.querySelector("a")?.focus({preventScroll:true});});
        } catch {}
    }
}
