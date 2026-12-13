(() => {
    const form = document.querySelector(".avatar-picker");
    const preview = document.querySelector(".settings-identity .avatar");
    if (!form || !preview) return;
    const upload = form.elements.photo;
    const status = form.querySelector(".portrait-status");
    let photoURL;
    form.addEventListener("change", event => {
        form.querySelector(".form-notice")?.remove();
        if (event.target.name === "preset") {
            upload.value = "";
            URL.revokeObjectURL(photoURL);
            preview.replaceChildren(event.target.nextElementSibling.cloneNode());
            status.textContent = "";
        } else if (event.target === upload && upload.files.length) {
            const file = upload.files[0];
            form.querySelectorAll("[name=preset]").forEach(radio => radio.checked = false);
            const image = new Image();
            image.alt = "";
            image.className = "portrait";
            URL.revokeObjectURL(photoURL);
            photoURL = URL.createObjectURL(file);
            image.onload = () => {
                if (image.src !== photoURL) return;
                preview.replaceChildren(image);
                status.textContent = file.name;
            };
            image.onerror = () => {
                if (image.src === photoURL) status.textContent = "Не удалось открыть фото. Выберите JPEG или PNG.";
            };
            if (file.size > 5 * 1024 * 1024) {
                status.textContent = "Выберите фото до 5 МБ.";
                return;
            }
            image.src = photoURL;
        }
    });
})();
