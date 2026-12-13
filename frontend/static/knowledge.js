const exam = document.querySelector("#knowledge-exam");
const number = document.querySelector("#knowledge-number");

if (exam && number) {
    const updateNumbers = () => {
        const limit = Number(exam.selectedOptions[0]?.dataset.taskCount || 0);
        for (const option of number.options) {
            option.hidden = option.disabled = Number(option.value) > limit;
        }
        if (Number(number.value) > limit) number.value = "0";
        number.disabled = !limit;
    };
    exam.addEventListener("change", updateNumbers);
    updateNumbers();
}

for (const image of document.querySelectorAll(".knowledge-cover")) {
    image.addEventListener("error", () => { image.hidden = true; });
    if (image.complete && !image.naturalWidth) image.hidden = true;
}

const upload = document.querySelector("[data-document-upload]");
if (upload) {
    const button = upload.querySelector("button[type=submit]");
    const label = button.textContent;
    upload.addEventListener("submit", event => {
        if (button.disabled) {
            event.preventDefault();
            return;
        }
        upload.setAttribute("aria-busy", "true");
        button.textContent = "Готовим превью…";
        button.disabled = true;
    });
    window.addEventListener("pageshow", () => {
        upload.removeAttribute("aria-busy");
        button.disabled = false;
        button.textContent = label;
    });
}
