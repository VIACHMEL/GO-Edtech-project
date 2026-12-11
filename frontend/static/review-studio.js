// One list for both layouts. The native disclosure is also usable without JavaScript.
for (const index of document.querySelectorAll("[data-rs-index]")) {
    const compact = matchMedia("(max-width: 860px)");
    const fit = () => { index.open = !compact.matches; };
    fit();
    compact.addEventListener("change", fit);
}

const index = document.querySelector("[data-rs-index]");
const mode = index?.querySelector("[data-review-mode]");
if (mode) {
    mode.hidden = false;
    index.classList.add("rs-selection-ready");
    mode.addEventListener("click", () => {
        const open = index.classList.toggle("rs-selecting");
        mode.setAttribute("aria-pressed", String(open));
        mode.textContent = open ? "Завершить выбор" : "Выбрать для автопроверки";
    });
    index.querySelector("[data-review-pending]").addEventListener("click", () => {
        const inputs = index.querySelectorAll("input[name=item]:not(:disabled)");
        for (const input of inputs) input.checked = input.dataset.pending === "1";
        inputs[0]?.dispatchEvent(new Event("change"));
    });
}
// Keep the current review workspace in place between server-rendered items.
// Never persist answers, notes or names; scroll positions expire on first use.
if (index) {
    const key = "rs-scroll:" + location.pathname;
    const scroller = document.querySelector(".page");
    const remember = () => {
        try { sessionStorage.setItem(key,JSON.stringify([window.scrollY,scroller?.scrollTop || 0,index.querySelector("ol").scrollTop,index.open])); } catch {}
    };
    document.querySelectorAll('.review-studio a[href^="?item="]').forEach(a => a.addEventListener("click", remember));
    document.querySelector(".rs-editor form")?.addEventListener("submit", remember);
    try {
        const raw = sessionStorage.getItem(key); sessionStorage.removeItem(key);
        if (raw) {
            const [y,inside,list,open] = JSON.parse(raw);
            index.open = open;
            requestAnimationFrame(() => {window.scrollTo(0,y); if(scroller) scroller.scrollTop = inside; index.querySelector("ol").scrollTop=list;});
        }
    } catch {}
}
