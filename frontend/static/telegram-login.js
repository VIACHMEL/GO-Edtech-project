// The browser proof is an HttpOnly cookie. The client only sees the public ticket.
(() => {
    const post = (form) => fetch(form.getAttribute("action"), {
        method: "POST", body: new FormData(form), credentials: "same-origin", cache: "no-store",
        headers: {Accept: "application/json"}
    });
    const launch = document.querySelector("[data-telegram-launch]");
    if (launch && window.fetch) launch.addEventListener("submit", async event => {
        event.preventDefault();
        if (launch.dataset.busy) return;
        launch.dataset.busy = "1";
        // Reserve the Telegram window during the click, not after an asynchronous request.
        let tab;
        try {
            tab = window.open("about:blank", "_blank");
            if (tab) tab.opener = null;
            const response = await post(launch);
            const data = await response.json();
            if (!response.ok) throw new Error(data.error || "Не удалось открыть бота.");
            const bot = new URL(data.url);
            const wait = new URL(data.wait_url, location.origin);
            if (bot.origin !== "https://t.me" || wait.origin !== location.origin) throw new Error("Не удалось открыть бота.");
            if (tab && !tab.closed) tab.location.replace(bot.href);
            location.assign(wait.href); // blocked popups have the same manual link on this page
        } catch (error) {
            if (tab && !tab.closed) tab.close();
            let notice = launch.querySelector("[role=alert]");
            if (!notice) {
                notice = document.createElement("p"); notice.setAttribute("role", "alert");
                notice.className = "form-notice is-error"; launch.append(notice);
            }
            notice.textContent = error.message || "Не удалось открыть Telegram. Попробуйте ещё раз или войдите по паролю.";
            delete launch.dataset.busy;
        }
    });
    const form = document.querySelector("[data-telegram-check]");
    if (!form || !window.fetch) return;
    const label = document.querySelector("[data-telegram-status]");
    const retry = document.querySelector("[data-telegram-restart]");
    const until = Date.now() + 300000;
    let busy = false, ended = false, timer;
    function stop(text) {
        ended = true; clearTimeout(timer);
        label.textContent = text; retry.hidden = false;
        form.querySelector("button").disabled = true;
    }
    function later(ms) {
        clearTimeout(timer);
        if (!ended && !document.hidden) timer = setTimeout(check, ms);
    }
    async function check() {
        if (ended || busy || document.hidden) return;
        if (Date.now() >= until) return stop("Время ожидания закончилось. Начните вход заново.");
        clearTimeout(timer); busy = true;
        let delay = 4000;
        try {
            const response = await post(form);
            const data = await response.json();
            if (response.ok && ["/student/", "/teacher/"].includes(data.destination)) {
                ended = true; location.replace(data.destination); return;
            }
            if (!response.ok) {
                if ([400, 401, 403, 404].includes(response.status)) return stop(data.error || "Запрос завершён.");
                delay = 12000; label.textContent = "Не удалось проверить вход. Повторим через несколько секунд.";
            } else {
                label.textContent = "Ждём подтверждения в боте.";
            }
        } catch {
            delay = 12000; label.textContent = "Нет связи с сайтом. Проверьте подключение или повторите вручную.";
        } finally { busy = false; later(delay); }
    }
    form.addEventListener("submit", event => { event.preventDefault(); check(); });
    document.addEventListener("visibilitychange", () => { if (document.hidden) clearTimeout(timer); else check(); });
    window.addEventListener("focus", check);
    window.addEventListener("pageshow", () => later(400));
    window.addEventListener("pagehide", () => clearTimeout(timer));
    later(1500);
})();
