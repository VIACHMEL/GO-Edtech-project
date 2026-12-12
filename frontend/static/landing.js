const hero = document.querySelector('.hero-scene');
const reducedMotion = matchMedia('(prefers-reduced-motion: reduce)');

if ('IntersectionObserver' in window && !reducedMotion.matches) {
    const observer = new IntersectionObserver((entries) => {
        for (const entry of entries) {
            if (!entry.isIntersecting) continue;
            entry.target.classList.add('is-visible');
            observer.unobserve(entry.target);
        }
    }, { threshold: .32 });
    for (const element of document.querySelectorAll('[data-scene], [data-reveal]')) {
        observer.observe(element);
    }
}

const canTiltHero = matchMedia('(min-width: 821px) and (hover: hover) and (pointer: fine)');

if (hero) {
    let frame;
    function resetHeroTilt() {
        cancelAnimationFrame(frame);
        for (const property of ['--tilt-x', '--tilt-y', '--shift-x', '--shift-y']) {
            hero.style.removeProperty(property);
        }
    }

    hero.addEventListener('pointermove', (event) => {
        if (!canTiltHero.matches || reducedMotion.matches || event.pointerType === 'touch') return;
        cancelAnimationFrame(frame);
        frame = requestAnimationFrame(() => {
            const bounds = hero.getBoundingClientRect();
            const horizontal = (event.clientX - bounds.left) / bounds.width - .5;
            const vertical = (event.clientY - bounds.top) / bounds.height - .5;
            hero.style.setProperty('--tilt-x', `${vertical * -9}deg`);
            hero.style.setProperty('--tilt-y', `${horizontal * 11}deg`);
            hero.style.setProperty('--shift-x', `${horizontal * 19}px`);
            hero.style.setProperty('--shift-y', `${vertical * 15}px`);
        });
    });
    hero.addEventListener('pointerleave', resetHeroTilt);
    canTiltHero.addEventListener('change', resetHeroTilt);
    reducedMotion.addEventListener('change', resetHeroTilt);
}
