(() => {
    const form = document.getElementById("pick-form");
    const topics = JSON.parse(document.getElementById("pick-topic-data").textContent);
    const modes = form.querySelectorAll("[data-pick-mode]");
    const additions = form.querySelectorAll("[data-add-rule]");
    function sync() {
        const mode = form.elements.mode.value;
        const totals = {base: 0, advanced: 0, high: 0, other: 0};
        const names = topics[form.elements.subject.value + ":" + form.elements.exam_type.value] || [];
        for (const section of modes) {
            const active = section.dataset.pickMode === mode;
            section.hidden = !active;
            section.disabled = !active;
            if (!active) continue;
            for (const row of section.querySelectorAll(".pick-row")) {
                const number = row.querySelector("input").valueAsNumber;
                row.querySelector("[data-pick-topic]").textContent = names[number - 1] || "";
                if (!number) continue;
                if (mode === "common") {
                    const level = row.querySelector('[name="level"]').value || form.elements.difficulty.value;
                    const key = Object.hasOwn(totals, level) ? level : "other";
                    totals[key] += row.querySelector('[name="count"]').valueAsNumber || 0;
                } else {
                    for (const key of ["base", "advanced", "high"]) {
                        totals[key] += row.querySelector('[name="' + key + '"]').valueAsNumber || 0;
                    }
                }
            }
        }
        for (const add of additions) {
            const rows = document.getElementById(add.dataset.addRule);
            add.hidden = false;
            add.disabled = rows.children.length >= 100;
            for (const button of rows.querySelectorAll("[data-remove-rule]")) {
                button.hidden = rows.children.length === 1;
            }
        }
        form.querySelector("[data-pick-total]").textContent = Object.values(totals).reduce((sum, value) => sum + value, 0);
        form.querySelector("[data-pick-subject]").textContent = [form.elements.subject, form.elements.exam_type]
            .map(select => select.selectedOptions[0].textContent).join(" · ");
        for (const [key, count] of Object.entries(totals)) {
            form.querySelector('[data-pick-count="' + key + '"]').textContent = count;
        }
        form.querySelector("[data-pick-other]").hidden = totals.other === 0;
    }
    for (const add of additions) {
        add.addEventListener("click", () => {
            const rows = document.getElementById(add.dataset.addRule);
            const row = rows.firstElementChild.cloneNode(true);
            for (const input of row.querySelectorAll("input")) {
                input.value = input.name === "count" ? "1" : input.min === "0" ? "0" : "";
            }
            for (const select of row.querySelectorAll("select")) select.value = "";
            rows.append(row);
            sync();
            row.querySelector("input").focus();
        });
    }
    form.addEventListener("click", event => {
        const remove = event.target.closest("[data-remove-rule]");
        if (!remove) return;
        const row = remove.closest(".pick-row");
        const rows = row.parentElement;
        if (rows.children.length === 1) return;
        row.remove();
        sync();
        form.querySelector('[data-add-rule="' + rows.id + '"]').focus();
    });
    form.addEventListener("input", sync);
    sync();
})();
