document.querySelectorAll("[data-password-toggle]").forEach(button => {
    const input = document.getElementById(button.getAttribute("aria-controls"));
    if (!input) return;
    button.hidden = false;
    const label = input.labels?.[0]?.textContent.trim().toLowerCase() || "пароль";
    button.setAttribute("aria-label", "Показать: " + label);
    button.addEventListener("click", () => {
        const show = input.type === "password";
        input.type = show ? "text" : "password";
        button.textContent = show ? "Скрыть" : "Показать";
        button.setAttribute("aria-label", button.textContent + ": " + label);
    });
});

document.querySelectorAll("form[data-refresh-csrf]").forEach(form => {
    form.addEventListener("submit", () => {
        const cookie = document.cookie.split("; ").find(item => item.startsWith("csrftoken="));
        if (cookie) form.elements.csrfmiddlewaretoken.value = cookie.slice("csrftoken=".length);
    });
});

const reset = document.querySelector("[data-reset-from-fragment]");
if (reset) {
    const token = new URLSearchParams(location.hash.slice(1)).get("token");
    if (token && /^[a-f0-9]{64}$/.test(token)) {
        reset.querySelector("input[name=token]").value = token;
        reset.hidden = false;
        document.querySelector("[data-reset-help]").hidden = true;
        history.replaceState(null, "", location.pathname + location.search);
    }
}
