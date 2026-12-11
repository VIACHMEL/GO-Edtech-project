(() => {
    const result = document.querySelector("[data-invite-result]");
    if (!result) return;

    const buttons = result.querySelectorAll("[data-invite-copy]");
    const status = result.querySelector('[role="status"]');
    const code = result.querySelector("#invite-code");
    const login = result.querySelector("#invite-login");
    const password = result.querySelector("#invite-password");
    if (!buttons.length || !status || (!code && !(login && password))) return;

    for (const button of buttons) {
        button.hidden = false;
        button.addEventListener("click", async () => {
            const values = {code: code?.value, login: login?.value, password: password?.value};
            const url = result.dataset.loginUrl;
            const text = button.dataset.inviteCopy === "instruction"
                ? (code ? `Войдите в кабинет ученика: ${url}\nНа главной откройте «Принять приглашение», введите код ${code.value} и нажмите «Подключиться».`
                        : `Вход в кабинет ученика: ${url}\nЛогин: ${login.value}\nНачальный пароль: ${password.value}\nПосле входа смените пароль в настройках.`)
                : values[button.dataset.inviteCopy];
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
                status.textContent = {instruction: "Инструкция скопирована.", code: "Код скопирован.", login: "Логин скопирован.", password: "Пароль скопирован."}[button.dataset.inviteCopy];
            } catch {
                status.textContent = "Не удалось скопировать. Выделите данные и скопируйте их вручную.";
            }
        });
    }
})();
