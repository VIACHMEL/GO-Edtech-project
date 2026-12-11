(() => {
    const days = [...document.querySelectorAll("[data-heat-day]")];
    const readout = document.querySelector(".stats-heat-readout");
    if (!days.length || !readout) return;
    function inspect(day) {
        days.forEach(item => { item.tabIndex = item === day ? 0 : -1; });
        readout.textContent = day.getAttribute("aria-label");
    }
    days.forEach((day, i) => {
        day.tabIndex = i === 0 ? 0 : -1;
        day.addEventListener("focus", () => inspect(day));
        day.addEventListener("click", () => inspect(day));
        day.addEventListener("keydown", event => {
            const step = {ArrowLeft:-1, ArrowRight:1, ArrowUp:-7, ArrowDown:7}[event.key];
            const next = event.key === "Home" ? 0 : event.key === "End" ? days.length - 1 : step ? i + step : null;
            if (next === null) return;
            event.preventDefault();
            days[Math.min(days.length-1, Math.max(0,next))].focus();
        });
    });
})();
