(() => {
    const root = document.querySelector(".crm");
    if (!root) return;

    root.addEventListener("toggle", (event) => {
        const expanded = event.target;
        if (!expanded.matches(".crm-dropdown[open]")) return;
        root.querySelectorAll(".crm-dropdown[open]").forEach((dropdown) => {
            if (dropdown !== expanded) dropdown.open = false;
        });
    }, true);

    document.addEventListener("click", (event) => {
        root.querySelectorAll(".crm-dropdown[open]").forEach((dropdown) => {
            if (!dropdown.contains(event.target)) dropdown.open = false;
        });
    });

    root.addEventListener("keydown", (event) => {
        const dropdown = event.target.closest(".crm-dropdown[open]");
        if (dropdown && event.key === "Escape") {
            dropdown.open = false;
            dropdown.querySelector("summary").focus();
        }
    });

    const cost = root.querySelector("[data-lesson-preview]");
    if (cost) {
        const form = cost.closest("form");
        const rates = JSON.parse(document.getElementById("crm-lesson-rates").textContent);
        const formatter = new Intl.NumberFormat("ru-RU", {style: "currency", currency: "RUB", minimumFractionDigits: 0});
        const update = () => {
            const {amount, duration_minutes: duration, student_id: student, lesson_status: status} = form.elements;
            const rate = rates[student.value], fixed = amount.value !== "";
            const minutes = duration.valueAsNumber;
            const valid = student.value && Number.isInteger(minutes) && minutes > 0 && minutes <= 1440 &&
                           (fixed ? amount.validity.valid && Number.isFinite(amount.valueAsNumber) : Number.isSafeInteger(rate));
            if (!valid) {
                cost.textContent = "Для расчёта выберите ученика и укажите длительность.";
                return;
            }
            const result = fixed ? amount.valueAsNumber : Math.floor((rate * minutes + 30) / 60) / 100;
            const basis = fixed ? "фиксированная цена" : formatter.format(rate / 100) + "/ч × " + minutes + " мин";
            cost.textContent = "Стоимость: " + formatter.format(result) + " (" + basis + "). " +
                (status.value === "held" ? "Войдёт в стоимость проведённых уроков." : "При этом статусе списания нет.");
        };
        form.addEventListener("input", update);
        form.addEventListener("change", update);
        update();
    }

    const reminder = root.querySelector("[data-crm-reminder-dialog]");
    root.querySelector("[data-crm-reminders]")?.addEventListener("click", () => reminder.showModal());
    reminder?.addEventListener("click", async (event) => {
        const button = event.target.closest("[data-crm-copy]");
        if (!button) return;
        const textarea = button.closest(".crm-reminder").querySelector("textarea");
        try {
            await navigator.clipboard.writeText(textarea.value);
            button.textContent = "Скопировано";
        } catch {
            textarea.focus();
            textarea.select();
        }
    });

    const sort = root.querySelector("[data-crm-sort]");
    sort?.addEventListener("click", () => {
        const header = sort.closest("th");
        const ascending = header.getAttribute("aria-sort") === "descending";
        const body = sort.closest("table").tBodies[0];
        const rows = [...body.querySelectorAll("tr[data-crm-date]")];
        rows.sort((a, b) => (ascending ? 1 : -1) * a.dataset.crmDate.localeCompare(b.dataset.crmDate));
        body.append(...rows);
        header.setAttribute("aria-sort", ascending ? "ascending" : "descending");
        sort.querySelector("span").textContent = ascending ? "▴" : "▾";
    });
})();
