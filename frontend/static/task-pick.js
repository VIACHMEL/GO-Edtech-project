const rules = document.getElementById("pick-rules");
const addRule = document.getElementById("pick-add-rule");

function syncRuleControls() {
    addRule.hidden = false;
    addRule.disabled = rules.children.length >= 100;
    for (const button of rules.querySelectorAll("[data-remove-rule]")) {
        button.hidden = rules.children.length === 1;
    }
}

addRule.addEventListener("click", () => {
    if (rules.children.length >= 100) return;
    const row = rules.firstElementChild.cloneNode(true);
    const number = row.querySelector('[name="number"]');
    number.value = "";
    row.querySelector('[name="count"]').value = "1";
    row.querySelector('[name="level"]').value = "";
    rules.append(row);
    syncRuleControls();
    number.focus();
});

rules.addEventListener("click", event => {
    const button = event.target.closest("[data-remove-rule]");
    if (!button || rules.children.length === 1) return;
    button.closest("fieldset").remove();
    syncRuleControls();
    addRule.focus();
});

syncRuleControls();
