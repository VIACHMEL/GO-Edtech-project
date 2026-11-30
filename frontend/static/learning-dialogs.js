document.addEventListener("click", event => {
    const trigger = event.target.closest("[data-open-dialog]");
    if (!trigger) return;
    document.getElementById(trigger.dataset.openDialog)?.showModal();
});
