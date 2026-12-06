document.querySelectorAll("[data-password-toggle]").forEach(button => {
    const input = document.getElementById(button.getAttribute("aria-controls"));
    button.hidden = false;
    button.addEventListener("click", () => {
        const show = input.type === "password";
        input.type = show ? "text" : "password";
        button.textContent = show ? "Скрыть" : "Показать";
    });
});

document.querySelectorAll("form[data-refresh-csrf]").forEach(form => {
    form.addEventListener("submit", () => {
        const cookie = document.cookie.split("; ").find(item => item.startsWith("csrftoken="));
        if (cookie) form.elements.csrfmiddlewaretoken.value = cookie.slice("csrftoken=".length);
    });
});
