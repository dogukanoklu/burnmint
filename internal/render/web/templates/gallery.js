(() => {
  'use strict';

  document.documentElement.classList.add('js');
  const list = document.getElementById('cards');
  const cards = [...list.children];
  const dots = [...document.querySelectorAll('.dots button')];
  const files = [...document.querySelectorAll('.files')];
  const previous = document.getElementById('previous');
  const next = document.getElementById('next');
  const dialog = list.closest('dialog'); // null on the page of its own
  let current = -1;

  const show = index => {
    if (index === current) return;
    current = index;
    cards.forEach((card, i) => card.classList.toggle('current', i === index));
    dots.forEach((dot, i) => i === index ? dot.setAttribute('aria-current', 'true') : dot.removeAttribute('aria-current'));
    files.forEach((file, i) => { file.hidden = i !== index; });
    previous.disabled = index === 0;
    next.disabled = index === cards.length - 1;
  };

  // Distances from the center work in both reading directions.
  const nearest = () => {
    const box = list.getBoundingClientRect();
    const distances = cards.map(card => {
      const rect = card.getBoundingClientRect();
      return Math.abs(rect.left + rect.width / 2 - box.left - box.width / 2);
    });
    return distances.indexOf(Math.min(...distances));
  };
  const go = (index, behavior = 'auto') => {
    const card = cards[Math.max(0, Math.min(cards.length - 1, index))];
    const box = list.getBoundingClientRect();
    const rect = card.getBoundingClientRect();
    list.scrollBy({ left: rect.left + rect.width / 2 - box.left - box.width / 2, behavior });
  };

  list.addEventListener('scroll', () => show(nearest()), { passive: true });
  previous.addEventListener('click', () => go(current - 1));
  next.addEventListener('click', () => go(current + 1));
  dots.forEach((dot, i) => dot.addEventListener('click', () => go(i)));
  cards.forEach((card, i) => card.addEventListener('click', () => go(i)));
  document.addEventListener('keydown', event => {
    if (dialog && !dialog.open) return;
    if (event.altKey || event.ctrlKey || event.metaKey) return;
    const forward = document.documentElement.dir === 'rtl' ? 'ArrowLeft' : 'ArrowRight';
    if (event.key === 'ArrowLeft' || event.key === 'ArrowRight') {
      event.preventDefault();
      go(current + (event.key === forward ? 1 : -1));
    }
  });
  show(nearest());

  // Pages without image files next to them save the embedded cards.
  const save = (url, name) => {
    const link = document.createElement('a');
    link.href = url;
    link.download = name;
    link.click();
  };
  for (const button of document.querySelectorAll('[data-save]')) {
    button.addEventListener('click', () => {
      const name = button.dataset.save;
      const image = cards[current].querySelector('img');
      if (name.endsWith('.svg')) {
        save(image.src, name);
        return;
      }
      const canvas = document.createElement('canvas');
      canvas.width = image.naturalWidth;
      canvas.height = image.naturalHeight;
      canvas.getContext('2d').drawImage(image, 0, 0);
      canvas.toBlob(blob => {
        const url = URL.createObjectURL(blob);
        save(url, name);
        setTimeout(() => URL.revokeObjectURL(url), 10000);
      });
    });
  }

  if (!dialog) return;
  const open = index => {
    if (!dialog.open) dialog.showModal();
    go(index, 'instant');
    show(index);
    list.focus();
  };
  for (const link of document.querySelectorAll('[data-card]')) {
    link.addEventListener('click', event => {
      event.preventDefault();
      open(Number(link.dataset.card));
    });
  }
  dialog.querySelector('.close').addEventListener('click', () => dialog.close());
  if (location.hash === '#mintmark') open(0);
})();
