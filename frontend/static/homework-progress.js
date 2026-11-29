const pending = [];
let fetching = false;

async function fetchVisibleProgress() {
    if (fetching) return;
    fetching = true;
    try {
        while (pending.length) {
            const cell = pending.shift();
            cell.textContent = "Загрузка…";
            try {
                const response = await fetch(cell.dataset.progressUrl);
                if (!response.ok) throw new Error();
                const {progress} = await response.json();
                if (!progress?.total) {
                    cell.textContent = "Ещё не начато";
                    continue;
                }
                const value = Math.round(progress.saved / progress.total * 100);
                const meter = document.createElement("progress");
                meter.max = progress.total;
                meter.value = progress.saved;
                meter.setAttribute("aria-label", `Сохранено ответов: ${progress.saved} из ${progress.total}`);
                cell.replaceChildren(meter, " " + value + "%");
            } catch {
                cell.textContent = "Нет данных";
            }
        }
    } finally {
        fetching = false;
    }
}

const progressObserver = new IntersectionObserver(entries => {
    for (const entry of entries) {
        if (!entry.isIntersecting) continue;
        progressObserver.unobserve(entry.target);
        pending.push(entry.target);
    }
    fetchVisibleProgress();
});
for (const cell of document.querySelectorAll("[data-progress-url]")) progressObserver.observe(cell);
