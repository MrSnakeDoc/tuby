(() => {
  const sequenceTimeout = 1000;
  const shortcuts = new Map([
    ['gh', () => navigate('/')],
    ['gm', () => navigate('/missed')],
    ['gw', () => navigate('/watch-later')],
    ['gac', () => showChickenCastro()],
    ['ac', () => document.querySelector('[data-add-channel-button]')?.click()],
    ['ag', () => homeAction(() => document.querySelector('[data-create-category-button]')?.click())],
    ['ca', () => homeAction(() => window.tubySetAllCategories?.(true))],
    ['ea', () => homeAction(() => window.tubySetAllCategories?.(false))],
    ['na', () => document.dispatchEvent(new Event('tuby:request-notification-permission'))],
  ]);
  const prefixes = new Set();
  shortcuts.forEach((_, shortcut) => {
    for (let index = 1; index < shortcut.length; index += 1) prefixes.add(shortcut.slice(0, index));
  });
  let prefix = '';
  let timer;

  document.addEventListener('keydown', event => {
    if (event.key === 'Escape') {
      resetSequence();
      return;
    }
    if (event.repeat || event.metaKey || event.ctrlKey || event.altKey) return;
    if (isTyping(event.target) || document.querySelector('dialog[open]')) {
      resetSequence();
      return;
    }
    if (event.key === '/') {
      focusSearch(event);
      return;
    }
    if (event.key === '?') {
      showShortcuts(event);
      return;
    }
    handleSequence(event);
  });

  document.addEventListener('htmx:afterSwap', () => {
    if (!document.querySelector('[data-page="chicken-castro"]')) {
      document.body.classList.remove('is-chicken-castro');
    }
  });

  const handleSequence = event => {
    const key = event.key.toLowerCase();
    const candidate = prefix + key;
    const action = shortcuts.get(candidate);
    resetSequence();
    if (action) {
      event.preventDefault();
      action();
      return;
    }
    if (prefixes.has(candidate)) {
      startSequence(event, candidate);
      return;
    }
    if (prefixes.has(key)) startSequence(event, key);
  };

  const startSequence = (event, key) => {
    event.preventDefault();
    prefix = key;
    clearTimeout(timer);
    timer = setTimeout(resetSequence, sequenceTimeout);
  };

  const resetSequence = () => {
    prefix = '';
    clearTimeout(timer);
  };

  const focusSearch = event => {
    const input = document.querySelector('#channel-search');
    if (!input) return;
    event.preventDefault();
    resetSequence();
    input.focus();
  };

  const showShortcuts = event => {
    const dialog = document.querySelector('#shortcuts-dialog');
    if (!dialog) return;
    event.preventDefault();
    resetSequence();
    dialog.showModal();
  };

  const showChickenCastro = () => {
    const app = document.querySelector('#app');
    if (!app) return;
    document.body.classList.add('is-chicken-castro');
    const page = document.createElement('section');
    page.className = 'page chicken-castro-page';
    page.dataset.page = 'chicken-castro';
    const poster = document.createElement('div');
    poster.className = 'chicken-castro-poster';
    const image = document.createElement('img');
    image.className = 'chicken-castro-image';
    image.src = '/static/img/chicken-castro.png';
    image.alt = 'Chicken Castro';
    const stamp = document.createElement('img');
    stamp.className = 'chicken-castro-stamp';
    stamp.src = '/static/img/tampon.svg';
    stamp.alt = '';
    poster.append(image, stamp);
    page.append(poster);
    app.replaceChildren(page);
    window.scrollTo({top: 0, behavior: 'instant'});
  };

  const navigate = path => {
    document.body.classList.remove('is-chicken-castro');
    document.querySelector(`.dock-link[href="${path}"]`)?.click();
  };

  const homeAction = action => {
    if (!document.querySelector('.category-list')) return;
    action();
  };

  const isTyping = target => target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement ||
    target instanceof HTMLSelectElement || target?.isContentEditable;
})();
