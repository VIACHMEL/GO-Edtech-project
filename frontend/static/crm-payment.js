// Display-only calculator. Saving always posts the editable date and ruble amount.
(() => {
    const panel = document.querySelector("[data-payment-calculator]");
    if (!panel) return;
    const form = panel.closest("form");
    const {student_id: student, occurred_on: day, amount} = form.elements;
    const count = panel.querySelector("#crm-lesson-count");
    const preview = panel.querySelector("[data-payment-preview]");
    const apply = panel.querySelector("[data-apply-payment]");
    const defaults = JSON.parse(document.getElementById("crm-payment-defaults").textContent);
    const money = new Intl.NumberFormat("ru-RU", {style: "currency", currency: "RUB", minimumFractionDigits: 0});
    // A validation response (including a revision or API error) is the teacher's draft.
    let ownDay = panel.dataset.bound === "yes", ownAmount = ownDay;
    const limitMinor = Math.round(Number(amount.max) * 100);
    day.addEventListener("input", () => { ownDay = true; });
    amount.addEventListener("input", () => { ownAmount = true; });

    function refresh(setDate, setAmount) {
        const s = defaults[student.value];
        panel.hidden = !s;
        count.disabled = !s;
        if (!s) {
            if (setDate && !ownDay) day.value = panel.dataset.today;
            if (setAmount && !ownAmount) amount.value = "";
            return;
        }
        const n = count.valueAsNumber;
        const validCount = Number.isInteger(n) && n >= 1 && n <= +count.max;
        const total = validCount && s.unit ? n * s.unit : 0;
        const valid = total > 0 && total <= limitMinor;
        if (setDate && !ownDay) day.value = s.date;
        if (setAmount && !ownAmount) amount.value = valid ? (total / 100).toFixed(2) : "";
        const dateText = s.date.split("-").reverse().join(".");
        const dateHint = s.from_lesson ? "Последнее занятие: " + dateText + "." : "Проведённых занятий ещё нет. Дата по умолчанию: " + dateText + ".";
        let sumHint;
        if (!s.unit) sumHint = "Для расчёта задайте ставку и длительность занятия в карточке. Можно ввести сумму вручную.";
        else if (!validCount) sumHint = "Введите число занятий от 1 до " + count.max + ".";
        else if (!valid) sumHint = "Сумма выходит за допустимые пределы.";
        else sumHint = n + " × " + s.minutes + " мин по " + money.format(s.rate / 100) + "/ч = " + money.format(total / 100) + ".";
        preview.textContent = dateHint + " " + sumHint;
        apply.textContent = valid ? "Подставить дату и сумму" : "Подставить дату";
    }
    student.addEventListener("change", () => {
        count.value = defaults[student.value]?.count ?? 1;
        refresh(true, true);
    });
    count.addEventListener("input", () => refresh(false, true));
    apply.addEventListener("click", () => {
        ownDay = false;
        const s = defaults[student.value], n = count.valueAsNumber;
        const canSetAmount = s?.unit && Number.isInteger(n) && n >= 1 && n <= +count.max && n * s.unit <= limitMinor;
        if (canSetAmount) ownAmount = false;
        refresh(true, Boolean(canSetAmount));
    });
    refresh(false, false); // Never replace server-rendered, submitted, or autofilled fields on load.
})();
