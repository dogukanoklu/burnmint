(() => {
  'use strict';

  const table = document.getElementById('sessions');
  const headers = [...table.tHead.rows[0].cells];

  // Each session is a tbody, so its detail row moves along with it.
  const value = (body, column) => {
    const cell = body.rows[0].cells[column];
    return 'sort' in cell.dataset ? Number(cell.dataset.sort) : cell.textContent;
  };
  const compare = (a, b) => typeof a === 'number' ? a - b : a.localeCompare(b);

  headers.forEach((header, column) => {
    const button = header.querySelector('button');
    if (!button) return;
    button.addEventListener('click', () => {
      const numeric = typeof (table.tBodies[0] && value(table.tBodies[0], column)) === 'number';
      const current = header.getAttribute('aria-sort');
      const order = current ? (current === 'ascending' ? 'descending' : 'ascending')
        : numeric ? 'descending' : 'ascending';
      headers.forEach(h => h.removeAttribute('aria-sort'));
      header.setAttribute('aria-sort', order);
      const sign = order === 'ascending' ? 1 : -1;
      const sorted = [...table.tBodies].sort((a, b) => sign * compare(value(a, column), value(b, column)));
      table.append(...sorted);
    });
  });

  table.addEventListener('click', event => {
    const toggle = event.target.closest('.toggle');
    if (!toggle) return;
    const open = toggle.getAttribute('aria-expanded') !== 'true';
    toggle.setAttribute('aria-expanded', String(open));
    document.getElementById(toggle.getAttribute('aria-controls')).hidden = !open;
  });

  document.getElementById('filter').addEventListener('input', event => {
    const query = event.target.value.trim().toLowerCase();
    for (const body of table.tBodies) {
      body.hidden = !body.dataset.search.toLowerCase().includes(query);
    }
  });

  // Charts wider than the screen start with the most recent days.
  for (const chart of document.querySelectorAll('.recent')) {
    chart.scrollLeft = document.documentElement.dir === 'rtl' ? 0 : chart.scrollWidth;
  }

  const tooltip = document.createElement('div');
  tooltip.className = 'tooltip';
  tooltip.hidden = true;
  document.body.append(tooltip);
  for (const slot of document.querySelectorAll('.slot[data-tip]')) {
    slot.addEventListener('pointermove', event => {
      tooltip.replaceChildren(...slot.dataset.tip.split('\n').map(line => {
        const row = document.createElement('div');
        row.textContent = line;
        return row;
      }));
      tooltip.hidden = false;
      const { width, height } = tooltip.getBoundingClientRect();
      const left = Math.min(event.clientX + 12, innerWidth - width - 8);
      tooltip.style.left = `${Math.max(8, left)}px`;
      tooltip.style.top = `${Math.max(8, event.clientY - height - 12)}px`;
    });
    slot.addEventListener('pointerleave', () => { tooltip.hidden = true; });
  }
})();
