(() => {
    const key = "go-edtech:appearance";
    const themes = new Set(["cobalt", "amber", "midnight"]);
    const root = document.documentElement;

    function render(value) {
        const theme = themes.has(value) ? value : "cobalt";
        root.dataset.theme = theme;
        for (const picker of document.querySelectorAll("[data-theme-picker]")) {
            picker.value = theme;
            picker.closest("label").hidden = false;
        }
    }

    try {
        render(localStorage.getItem(key));
    } catch {
        render(null);
    }
    document.addEventListener("DOMContentLoaded", () => render(root.dataset.theme));
    document.addEventListener("change", event => {
        const picker = event.target;
        if (!picker.matches("[data-theme-picker]")) return;
        render(picker.value);
        try {
            localStorage.setItem(key, root.dataset.theme);
        } catch {
            // The active document can still change appearance.
        }
    });
    window.addEventListener("storage", event => {
        if (event.key === key || event.key === null) render(event.newValue);
    });
})();
