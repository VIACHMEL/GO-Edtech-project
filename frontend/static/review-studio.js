// One list for both layouts. The native disclosure is also usable without JavaScript.
for (const index of document.querySelectorAll("[data-rs-index]")) {
    const compact = matchMedia("(max-width: 860px)");
    const fit = () => { index.open = !compact.matches; };
    fit();
    compact.addEventListener("change", fit);
}
