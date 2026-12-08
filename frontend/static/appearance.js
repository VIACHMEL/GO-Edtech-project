(() => {
    const themeKey = "go-edtech:appearance";
    const fontKey = "go-edtech:font";
    const themes = new Set(["cobalt", "amber", "midnight", "graphite"]);
    const fonts = new Set(["default", "arial", "georgia"]);
    const root = document.documentElement;

    function renderTheme(value) {
        const theme = themes.has(value) ? value : "amber";
        root.dataset.theme = theme;
        for (const picker of document.querySelectorAll("[data-theme-picker]")) {
            picker.value = theme;
            picker.closest("label").hidden = false;
        }
        for (const button of document.querySelectorAll("[data-theme-choice]")) {
            button.setAttribute("aria-pressed", String(button.dataset.themeChoice === theme));
        }
    }

    function renderFont(value) {
        const font = fonts.has(value) ? value : "default";
        root.dataset.font = font;
        for (const picker of document.querySelectorAll("[data-font-picker]")) {
            picker.value = font;
            picker.closest("label").hidden = false;
        }
    }

    function readPreference(key) {
        try {
            return localStorage.getItem(key);
        } catch {
            return null;
        }
    }

    function savePreference(key, value) {
        try {
            localStorage.setItem(key, value);
        } catch {
            // The active document can still change appearance.
        }
    }

    function selectTheme(value) {
        renderTheme(value);
        savePreference(themeKey, root.dataset.theme);
    }

    renderTheme(readPreference(themeKey));
    renderFont(readPreference(fontKey));
    document.addEventListener("DOMContentLoaded", () => {
        renderTheme(root.dataset.theme);
        renderFont(root.dataset.font);
    });
    document.addEventListener("change", event => {
        const picker = event.target;
        if (picker.matches("[data-theme-picker]")) selectTheme(picker.value);
        if (picker.matches("[data-font-picker]")) {
            renderFont(picker.value);
            savePreference(fontKey, root.dataset.font);
        }
    });
    document.addEventListener("click", event => {
        const choice = event.target.closest("[data-theme-choice]");
        if (choice) selectTheme(choice.dataset.themeChoice);
    });
    window.addEventListener("storage", event => {
        if (event.key === themeKey || event.key === null) renderTheme(event.newValue);
        if (event.key === fontKey || event.key === null) renderFont(event.newValue);
    });
})();
