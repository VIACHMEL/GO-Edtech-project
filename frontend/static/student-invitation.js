(() => {
    const result = document.querySelector("[data-invite-result]");
    if (!result) return;

    const button = result.querySelector("[data-invite-copy]");
    const status = result.querySelector('[role="status"]');
    const code = result.querySelector("#invite-code");
    const login = result.querySelector("#invite-login");
    const password = result.querySelector("#invite-password");
    if (!button || !status || (!code && !(login && password))) return;

    button.hidden = false;
    button.addEventListener("click", async () => {
        const text = code ? code.value : `Логин: ${login.value}\nПароль: ${password.value}`;
        try {
            if (navigator.clipboard?.writeText) {
                await navigator.clipboard.writeText(text);
            } else {
                // Older browsers and non-HTTPS development hosts.
                const field = document.createElement("textarea");
                field.value = text;
                field.readOnly = true;
                field.style.position = "fixed";
                field.style.left = "-9999px";
                result.append(field);
                try {
                    field.select();
                    if (!document.execCommand("copy")) throw new Error("Copy unavailable");
                } finally {
                    field.remove();
                    button.focus();
                }
            }
            status.textContent = code ? "Код скопирован." : "Логин и пароль скопированы.";
        } catch {
            status.textContent = "Не удалось скопировать. Выделите данные и скопируйте их вручную.";
        }
    });
})();
