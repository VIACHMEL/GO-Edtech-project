// Display-only calculator. Saving always posts the editable date and ruble amount.
(() => {
    const money = new Intl.NumberFormat("ru-RU", {style: "currency", currency: "RUB", minimumFractionDigits: 0});
    function coverage(terms, input) {
        const entered = Math.round(input.valueAsNumber * 100);
        if (!input.validity.valid || !(terms.rate > 0) || !Number.isSafeInteger(entered) || entered <= 0) return "";
        // Match the ledger's rounding of each full lesson before converting the remainder.
        const full = terms.unit ? Math.floor(entered / terms.unit) : 0;
        const minutes = terms.unit
            ? full * terms.minutes + Math.min(terms.minutes - 1, Math.floor((entered % terms.unit) * 60 / terms.rate))
            : Math.floor(entered * 60 / terms.rate);
        const time = Math.floor(minutes / 60) + " ч " + minutes % 60 + " мин";
        return "Введённая сумма по текущей ставке " + money.format(terms.rate / 100) + "/ч: около " + time +
            (terms.unit ? "; полных занятий по " + terms.minutes + " мин: " + full : "") + ". Это оценка, а не списание.";
    }

    const edit = document.querySelector("[data-edit-payment-preview]");
    if (edit) {
        const terms = JSON.parse(document.getElementById("crm-edit-payment-terms").textContent);
        const amount = edit.closest("form").elements.amount;
        const show = () => {
            const hint = coverage(terms, amount);
            edit.hidden = !hint;
            edit.textContent = hint;
        };
        amount.addEventListener("input", show);
        show();
        return;
    }
    const panel = document.querySelector("[data-payment-calculator]");
    if (!panel) return;
    const form = panel.closest("form");
    const {student_id: student, occurred_on: day, amount} = form.elements;
    const count = panel.querySelector("#crm-lesson-count");
    const preview = panel.querySelector("[data-payment-preview]");
    const apply = panel.querySelector("[data-apply-payment]");
    const defaults = JSON.parse(document.getElementById("crm-payment-defaults").textContent);
    // A validation response (including a revision or API error) is the teacher's draft.
    let ownDay = panel.dataset.bound === "yes", ownAmount = ownDay;
    const limitMinor = Math.round(Number(amount.max) * 100);
    day.addEventListener("input", () => { ownDay = true; });
    amount.addEventListener("input", () => { ownAmount = true; refresh(false, false); });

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
        if (ownAmount) sumHint = coverage(s, amount) || sumHint;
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
