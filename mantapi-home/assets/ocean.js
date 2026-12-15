// The original still is the only fallback. No src or preload until motion is wanted.
(() => {
  const hero = document.querySelector('.hero');
  const stage = hero.querySelector('.ocean');
  const film = stage.querySelector('video');
  const toggle = document.querySelector('#motion');
  const reduced = matchMedia('(prefers-reduced-motion: reduce)');
  const network = navigator.connection;
  if (!film?.canPlayType('video/mp4')) return;

  const conserve = () => reduced.matches || network?.saveData || /(^|-)2g$/.test(network?.effectiveType);
  let paused = !!conserve();
  let visible = !('IntersectionObserver' in window);
  let away = false;
  let attempt = 0;
  let failed = false;
  const wanted = () => visible && !document.hidden && !paused && !away && !failed;

  function label() {
    hero.classList.toggle('is-paused', paused);
    stage.classList.toggle('still', !wanted());
    const text = paused ? toggle.dataset.play : toggle.dataset.pause;
    toggle.setAttribute('aria-label', text);
    toggle.title = text;
  }

  function fallback() {
    failed = true;
    paused = true;
    attempt++;
    film.pause();
    stage.classList.remove('rendering');
    toggle.hidden = true;
    label();
  }

  function sync() {
    label();
    if (!wanted()) {
      attempt++;
      film.pause();
      return;
    }
    if (!film.paused) return;
    if (!film.hasAttribute('src')) {
      // Choose once: rotating a phone must not restart the loop or download both.
      const small = matchMedia('(max-width: 850px)').matches || network?.saveData ||
        ['slow-2g', '2g', '3g'].includes(network?.effectiveType);
      film.muted = true;
      film.src = small ? film.dataset.compact : film.dataset.film;
    }
    const id = ++attempt;
    film.play().catch(error => {
      if (id !== attempt || !wanted()) return;
      if (error.name === 'NotSupportedError') return fallback();
      // Autoplay may be denied. Leave an explicit, localized play affordance.
      paused = true;
      label();
    });
  }

  film.addEventListener('error', fallback);
  film.addEventListener('playing', () => {
    if (!wanted()) return film.pause();
    stage.classList.add('rendering');
  });
  film.addEventListener('pause', () => {
    if (wanted() && film.paused) {
      paused = true;
      label();
    }
  });
  toggle.addEventListener('click', () => {
    paused = !paused;
    visible = true;
    sync();
  });
  function policyChange() {
    if (!conserve()) return; // Don't undo a manual pause.
    paused = true;
    sync();
  }
  reduced.addEventListener('change', policyChange);
  network?.addEventListener?.('change', policyChange);
  document.addEventListener('visibilitychange', sync);
  document.addEventListener('languagechange:home', label);
  window.addEventListener('pagehide', () => { away = true; sync(); });
  window.addEventListener('pageshow', () => { away = false; sync(); });
  if ('IntersectionObserver' in window) {
    new IntersectionObserver(([entry]) => {
      visible = entry.isIntersecting;
      sync();
    }).observe(hero);
  }
  toggle.hidden = false;
  sync();
})();
