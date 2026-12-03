document.addEventListener("click", event => {
    const trigger = event.target.closest("[data-open-dialog]");
    if (!trigger) return;
    const dialog = document.getElementById(trigger.dataset.openDialog);
    if (!dialog) return;
    const popover = trigger.closest("[popover]");
    if (popover) {
        popover.hidePopover();
        popover.previousElementSibling.focus();
    }
    dialog.showModal();
});

for (const popover of document.querySelectorAll(".worksheet-action-list[popover]")) {
    const trigger = popover.previousElementSibling;
    function placeMenu() {
        const anchor = trigger.getBoundingClientRect();
        const menuHeight = popover.offsetHeight;
        const margin = 8;
        const spaceBelow = window.innerHeight - anchor.bottom;
        const top = spaceBelow >= menuHeight + margin || spaceBelow >= anchor.top
            ? anchor.bottom + 5 : anchor.top - menuHeight - 5;
        popover.style.right = Math.max(margin, window.innerWidth - anchor.right) + "px";
        popover.style.top = Math.max(margin, Math.min(top, window.innerHeight - menuHeight - margin)) + "px";
    }
    popover.addEventListener("toggle", () => {
        if (popover.matches(":popover-open")) {
            placeMenu();
            window.addEventListener("resize", placeMenu);
            document.addEventListener("scroll", placeMenu, true);
        } else {
            window.removeEventListener("resize", placeMenu);
            document.removeEventListener("scroll", placeMenu, true);
        }
    });
}
