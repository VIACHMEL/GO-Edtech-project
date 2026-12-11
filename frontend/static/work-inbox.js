/* Submit compact filters on change; keep an ordinary submit button when JavaScript is unavailable. */
document.querySelectorAll('form[data-work-filter]').forEach(form => {
    const select = form.querySelector('select');
    if (!select || typeof form.requestSubmit !== 'function') return;
    select.addEventListener('change', () => form.requestSubmit());
    const submit = form.querySelector('[data-enhanced-submit]');
    if (submit) submit.hidden = true;
});
