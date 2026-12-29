(() => {
  'use strict';

  document.documentElement.classList.add('js');
  const list = document.getElementById('cards');
  const cards = [...list.children];
  const dots = [...document.querySelectorAll('.dots button')];
  const files = [...document.querySelectorAll('.files')];
  const previous = document.getElementById('previous');
  const next = document.getElementById('next');
  const caption = document.getElementById('card-name');
  const dialog = list.closest('dialog'); // null on the page of its own
  let current = -1;

  const show = index => {
    if (index === current) return;
    current = index;
    cards.forEach((card, i) => card.classList.toggle('current', i === index));
    dots.forEach((dot, i) => i === index ? dot.setAttribute('aria-current', 'true') : dot.removeAttribute('aria-current'));
    files.forEach((file, i) => { file.hidden = i !== index; });
    caption.textContent = cards[index].querySelector('img').alt;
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

  // draw returns the current card as a PNG file.
  const draw = () => new Promise((resolve, reject) => {
    const image = cards[current].querySelector('img');
    const canvas = document.createElement('canvas');
    canvas.width = image.naturalWidth;
    canvas.height = image.naturalHeight;
    canvas.getContext('2d').drawImage(image, 0, 0);
    canvas.toBlob(blob => blob ? resolve(blob) : reject(new Error('the card could not be drawn')));
  });

  // Pages without image files next to them save the embedded cards.
  const save = (url, name) => {
    const link = document.createElement('a');
    link.href = url;
    link.download = name;
    link.click();
  };
  for (const button of document.querySelectorAll('[data-save]')) {
    button.addEventListener('click', async () => {
      const name = button.dataset.save;
      if (name.endsWith('.svg')) {
        save(cards[current].querySelector('img').src, name);
        return;
      }
      const url = URL.createObjectURL(await draw());
      save(url, name);
      setTimeout(() => URL.revokeObjectURL(url), 10000);
    });
  }

  // PNG is copied as an image, and SVG as its source, which design tools and
  // editors accept.
  const copy = document.getElementById('copy');
  const status = copy.querySelector('[role="status"]');
  const label = status.textContent;
  let reset = 0;
  const source = () => new TextDecoder().decode(Uint8Array.from(atob(cards[current].querySelector('img').src.split(',')[1]), c => c.charCodeAt(0)));
  copy.hidden = !(navigator.clipboard && window.ClipboardItem);
  copy.addEventListener('click', async event => {
    const type = event.target.closest('button')?.dataset.copy;
    if (!type) return;
    let copied = true;
    try {
      // Safari requires the call within the click, before the image is ready.
      if (type === 'png') await navigator.clipboard.write([new ClipboardItem({ 'image/png': draw() })]);
      else await navigator.clipboard.writeText(source());
    } catch { copied = false; }
    copy.classList.toggle('done', copied);
    copy.classList.toggle('failed', !copied);
    status.textContent = copied ? copy.dataset.done : copy.dataset.failed;
    clearTimeout(reset);
    reset = setTimeout(() => {
      copy.classList.remove('done', 'failed');
      status.textContent = label;
    }, 2000);
  });

  if (!dialog) return;
  const share = document.querySelector('[data-card]');
  const open = () => {
    const index = Number(share.dataset.card);
    if (!dialog.open) dialog.showModal();
    go(index, 'instant');
    show(index);
    list.focus();
  };
  share.addEventListener('click', open);
  dialog.querySelector('.close').addEventListener('click', () => dialog.close());
  dialog.addEventListener('close', () => share.focus({ preventScroll: true }));
  // Only the backdrop is outside of the box of the dialog.
  dialog.addEventListener('click', event => {
    if (event.target !== dialog) return;
    const box = dialog.getBoundingClientRect();
    if (event.clientX < box.left || event.clientX > box.right || event.clientY < box.top || event.clientY > box.bottom) dialog.close();
  });
  if (location.hash === '#mintmark') open();
})();
