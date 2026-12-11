(() => {
    "use strict";
    const selector = 'input:is([type=date],[type=datetime-local],[type=time])';
    const previews = new WeakMap();
    let serial = 0;
    const dateFormat = new Intl.DateTimeFormat("ru-RU", {day:"numeric", month:"long", year:"numeric", timeZone:"UTC"});

    function refresh(input) {
        if (!input.matches(selector) || !input.parentElement || input.closest("[data-no-date-preview]")) return;
        let preview = previews.get(input);
        if (!preview) {
            preview = document.createElement("small");
            preview.className = "date-value-preview";
            do { preview.id = "date-value-preview-" + (++serial); } while (document.getElementById(preview.id));
            // It is a description, not part of an enclosing label's accessible name.
            preview.setAttribute("aria-hidden", "true");
            input.after(preview);
            input.setAttribute("aria-describedby", [input.getAttribute("aria-describedby"), preview.id].filter(Boolean).join(" "));
            previews.set(input, preview);
        }
        const value = input.value;
        let display = "";
        if (value) {
            if (input.type === "time") display = value.slice(0,5) + " (24 ч)";
            else {
                // A form contains local wall time in the selected zone, not a UTC instant.
                const [day, time] = value.split("T");
                const date = new Date(day + "T12:00:00Z");
                if (!Number.isNaN(date.valueOf())) display = dateFormat.format(date) + (time ? ", " + time.slice(0,5) : "");
            }
        }
        if (preview.textContent !== display) preview.textContent = display;
    }
    function scan(root) {
        if (root instanceof HTMLInputElement) refresh(root);
        root.querySelectorAll?.(selector).forEach(refresh);
    }
    scan(document);
    for (const type of ["input", "change"]) document.addEventListener(type, ev => {
        if (ev.target instanceof HTMLInputElement) refresh(ev.target);
        // Calendar and payment assistants also set sibling fields programmatically.
        if (ev.target.form) queueMicrotask(() => scan(ev.target.form));
    });
    document.addEventListener("click", ev => {
        const scope = ev.target.closest("form, dialog");
        if (scope && (ev.target.closest("button, [role=button]"))) queueMicrotask(() => scan(scope));
    });
    document.addEventListener("reset", ev => requestAnimationFrame(() => scan(ev.target)));
    new MutationObserver(changes => {
        for (const change of changes) for (const added of change.addedNodes)
            if (added instanceof HTMLElement && (added.matches(selector) || added.childElementCount)) scan(added);
    }).observe(document.body, {subtree:true, childList:true});

    // Native details has no default Escape dismissal, unlike native dialogs.
    document.addEventListener("keydown", ev => {
        if (ev.key !== "Escape" || ev.defaultPrevented) return;
        const menu = document.activeElement?.closest("details.dashboard-actions[open], details.mobile-more[open]");
        if (menu) { ev.preventDefault(); menu.open = false; menu.querySelector("summary")?.focus(); }
    });

    // A server-rendered modal navigates to a new document. Native dialog focus
    // restoration only works in-document, so remember this tab's originating control.
    const focusKey = "edtech:dialog-origin";
    function record(value) { try { sessionStorage.setItem(focusKey, JSON.stringify(value)); } catch {} }
    function forget() { try { sessionStorage.removeItem(focusKey); } catch {} }
    let previous;
    try { previous = JSON.parse(sessionStorage.getItem(focusKey)); } catch {}
    const route = location.pathname + location.search;
    const dialog = document.querySelector("dialog[data-cancel], dialog[data-return-url]");
    if (previous && Date.now() - previous.at < 15 * 60 * 1000) {
        if (dialog && previous.target === route) {
            const back = new URL(dialog.dataset.cancel || dialog.dataset.returnUrl, location.href);
            previous.back = back.pathname + back.search;
            record(previous);
        } else if (previous.origin === route || previous.back === route) {
            const opener = Array.from(document.querySelectorAll("a[href]")).find(a => new URL(a.href).pathname + new URL(a.href).search === previous.target);
            forget();
            (opener || document.getElementById("main"))?.focus();
        } else { forget(); }
    } else { forget(); }
    document.addEventListener("click", ev => {
        const link = ev.target.closest("a[href]");
        if (!link || ev.ctrlKey || ev.metaKey || ev.shiftKey || ev.altKey || link.target || dialog) return;
        const url = new URL(link.href, location.href);
        if (url.origin !== location.origin || !/^\/teacher\/(calendar|groups)\//.test(url.pathname)) return;
        if (["new", "edit", "add"].some(key => url.searchParams.has(key))) {
            record({origin:route, target:url.pathname + url.search, at:Date.now()});
        }
    });
})();
