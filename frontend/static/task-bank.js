(() => {
    const query = document.getElementById("bank-query");
    const form = document.getElementById("bank-draft");
    const button = document.getElementById("bank-build");
    const entries = [...form.querySelectorAll("[data-bank-task]")].map(card => ({
        card,
        id: card.dataset.bankTask,
        text: card.querySelector(".task-condition").textContent.toLocaleLowerCase("ru"),
    }));
    if (!query) {
        button.disabled = true;
        return;
    }
    const summary = document.getElementById("bank-summary");
    const empty = document.getElementById("bank-no-matches");
    const update = () => {
        const term = query.value.trim().toLocaleLowerCase("ru").replace(/^id\s+/u, "");
        let visible = 0;
        for (const {card, id, text} of entries) {
            card.hidden = !(text.includes(term) || id === term);
            if (!card.hidden) visible += 1;
        }
        const chosen = form.querySelectorAll("input[name='task']:checked").length;
        button.disabled = chosen === 0;
        button.textContent = chosen ? `Собрать вариант · ${chosen}` : "Собрать вариант";
        summary.textContent = `Показано ${visible} из ${entries.length}`;
        empty.hidden = visible > 0;
    };
    query.hidden = false;
    query.addEventListener("input", update);
    form.addEventListener("change", update);
    update();
})();
