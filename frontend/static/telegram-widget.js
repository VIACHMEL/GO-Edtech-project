window.edtechTelegramAuth = function (payload) {
    const form = document.querySelector("[data-telegram-form]");
    if (!form || !payload || typeof payload !== "object") return;
    form.elements.telegram.value = JSON.stringify(payload);
    form.requestSubmit();
};
