// Dropdowns, the date range picker, and tooltips. They know nothing about the
// data of the report and take all texts from it.
const controls = (() => {
  'use strict';

  const RTL = document.documentElement.dir === 'rtl';
  const MARGIN = 8; // to the edges of the window
  const clamp = (v, low, high) => Math.max(low, Math.min(v, high));
  const element = (tag, attributes, ...children) => {
    const e = document.createElement(tag);
    for (const [name, value] of Object.entries(attributes)) e.setAttribute(name, value);
    e.append(...children);
    return e;
  };

  // attach opens panel below button. The browser closes it on Escape and on a
  // click elsewhere.
  const attach = (button, panel, opened) => {
    const place = () => {
      panel.style.maxHeight = '';
      const box = button.getBoundingClientRect();
      const { offsetWidth: width, scrollHeight } = panel;
      const [below, above] = [innerHeight - box.bottom, box.top].map(space => space - MARGIN - 4);
      const up = scrollHeight > below && above > below;
      const height = Math.min(scrollHeight + 2, 360, Math.max(up ? above : below, 120));
      panel.style.maxHeight = `${height}px`;
      panel.style.left = `${clamp(RTL ? box.right - width : box.left, MARGIN, innerWidth - width - MARGIN)}px`;
      panel.style.top = `${up ? box.top - height - 4 : box.bottom + 4}px`;
    };
    button.popoverTargetElement = panel;
    // Unlike toggle, this event comes before the next key press.
    panel.addEventListener('beforetoggle', event => { if (event.newState === 'open') opened(); });
    panel.addEventListener('toggle', event => {
      const open = event.newState === 'open';
      button.setAttribute('aria-expanded', String(open));
      for (const name of ['scroll', 'resize']) (open ? addEventListener : removeEventListener)(name, place, { passive: true });
      if (!open) return;
      place();
      panel.querySelector('.current')?.scrollIntoView({ block: 'nearest' });
    });
    return place;
  };
  const isOpen = panel => panel.matches(':popover-open');

  // dropdown replaces a select element. The focus stays on the button, which
  // names the current option for screen readers.
  const dropdown = (button, change) => {
    const menu = document.getElementById(button.getAttribute('aria-controls'));
    const caption = button.querySelector('.value-label');
    let options = [];
    let current = 0;
    let typed = '', typedAt = 0;

    const mark = (index, scroll = true) => {
      current = clamp(index, 0, options.length - 1);
      [...menu.children].forEach((item, i) => item.classList.toggle('current', i === current));
      const item = menu.children[current];
      button.setAttribute('aria-activedescendant', item.id);
      if (scroll) item.scrollIntoView({ block: 'nearest' });
    };
    const choose = index => {
      menu.hidePopover();
      button.focus();
      if (options[index].value !== button.value) change(options[index].value);
    };
    attach(button, menu, () => {
      menu.style.minWidth = `${Math.max(200, button.offsetWidth)}px`;
      mark(options.findIndex(o => o.value === button.value));
    });
    menu.addEventListener('toggle', event => { if (event.newState === 'closed') button.removeAttribute('aria-activedescendant'); });
    menu.addEventListener('pointermove', event => {
      const item = event.target.closest('.option');
      if (item) mark([...menu.children].indexOf(item), false);
    });
    menu.addEventListener('click', event => {
      const item = event.target.closest('.option');
      if (item) choose([...menu.children].indexOf(item));
    });
    button.addEventListener('keydown', event => {
      if (event.altKey || event.ctrlKey || event.metaKey) return;
      const { key } = event;
      const open = isOpen(menu);
      const target = { ArrowDown: current + 1, ArrowUp: current - 1, PageDown: current + 8, PageUp: current - 8, Home: 0, End: options.length - 1 }[key];
      if (target !== undefined) {
        event.preventDefault();
        if (open) mark(target); else menu.showPopover();
      } else if (open && (key === 'Enter' || key === ' ')) {
        event.preventDefault();
        choose(current);
      } else if (open && key === 'Tab') {
        menu.hidePopover();
      } else if (key.length === 1 && key !== ' ') {
        // Typing jumps to the option that starts with the letters.
        typed = event.timeStamp - typedAt > 700 ? key : typed + key;
        typedAt = event.timeStamp;
        const found = options.findIndex(o => o.label.toLowerCase().startsWith(typed.toLowerCase()));
        if (!open) menu.showPopover();
        if (found >= 0) mark(found);
      }
    });

    // Options are {value, label, note, title}. The first one stands for no choice.
    return (list, value) => {
      options = list;
      button.value = value;
      button.classList.toggle('active', value !== '');
      const chosen = options.find(o => o.value === value) || { label: value };
      caption.replaceChildren(element('bdi', {}, chosen.label));
      menu.replaceChildren(...options.map((o, i) => {
        const item = element('div', { class: 'option', role: 'option', id: `${menu.id}-${i}`, 'aria-selected': String(o.value === value) },
          element('span', { class: 'label' }, element('bdi', {}, o.label)));
        if (o.note) item.append(element('span', { class: 'mono' }, o.note));
        if (o.title && o.title !== o.label) item.dataset.tip = o.title;
        return item;
      }));
    };
  };

  // dateRange picks a range of days, which are numbers counted from 1970-01-01.
  // Options are the texts and functions {months, weekdays, name(day), iso(day),
  // parse(text), used(day), first, last, change(from, to)}. The first and last day may change.
  const dateRange = (button, panel, inputs, o) => {
    const [title, grid] = [panel.querySelector('.calendar-title span'), panel.querySelector('.month')];
    const monthOf = day => { const d = new Date(day * 864e5); return d.getUTCFullYear() * 12 + d.getUTCMonth(); };
    const startOf = month => Date.UTC(Math.floor(month / 12), month % 12, 1) / 864e5;
    let month = monthOf(o.last), focused = o.last;
    let range = [null, null];
    let anchor = null; // the first day of a range while the second is missing

    const paint = (from, to) => {
      for (const cell of grid.querySelectorAll('button')) {
        const day = Number(cell.dataset.day);
        const within = from !== null && day >= from && day <= to;
        cell.classList.toggle('within', within);
        cell.classList.toggle('first', within && day === from);
        cell.classList.toggle('last', within && day === to);
        cell.setAttribute('aria-pressed', String(within));
      }
    };
    const paintRange = () => anchor === null
      ? paint(range[0] ?? (range[1] === null ? null : o.first), range[1] ?? o.last) : paint(anchor, anchor);
    const draw = () => {
      const first = startOf(month);
      const offset = (first + 3) % 7; // from Monday
      title.textContent = `${o.months[month % 12]} ${Math.floor(month / 12)}`;
      const cells = Array.from({ length: startOf(month + 1) - first }, (_, i) => {
        const day = first + i;
        const cell = element('button', { type: 'button', 'data-day': day, 'aria-label': o.name(day), tabindex: day === focused ? 0 : -1 }, String(i + 1));
        cell.disabled = day < o.first || day > o.last;
        cell.classList.toggle('used', o.used(day));
        if (!i) cell.style.gridColumnStart = offset + 1;
        return cell;
      });
      // Joined scripts cannot be cut to three letters, but CLDR has single ones.
      const names = [1, 2, 3, 4, 5, 6, 0].map(d => element('span', { 'aria-hidden': 'true' }, RTL ? o.weekdays[d][0] : o.weekdays[d]));
      grid.replaceChildren(...names, ...cells);
      const [previous, next] = panel.querySelectorAll('[data-step]');
      previous.disabled = month <= monthOf(o.first);
      next.disabled = month >= monthOf(o.last);
      paintRange();
    };
    const move = day => {
      focused = clamp(day, o.first, o.last);
      month = monthOf(focused);
      draw();
      grid.querySelector(`[data-day="${focused}"]`).focus();
    };

    const place = attach(button, panel, () => {
      anchor = null;
      focused = clamp(range[1] ?? o.last, o.first, o.last);
      month = monthOf(focused);
      draw();
    });
    panel.addEventListener('click', event => {
      const target = event.target.closest('button');
      if (!target) return;
      if (target.dataset.step) {
        month += Number(target.dataset.step);
        focused = clamp(startOf(month), o.first, o.last);
        draw();
        place();
        return;
      }
      const day = Number(target.dataset.day);
      if (anchor === null) {
        [anchor, focused] = [day, day];
        paintRange();
        return;
      }
      const ends = [Math.min(anchor, day), Math.max(anchor, day)];
      anchor = null;
      panel.hidePopover();
      button.focus();
      o.change(...ends);
    });
    grid.addEventListener('pointerover', event => {
      const day = Number(event.target.closest('button:not(:disabled)')?.dataset.day);
      if (anchor !== null && day) paint(Math.min(anchor, day), Math.max(anchor, day));
    });
    grid.addEventListener('keydown', event => {
      const side = RTL ? -1 : 1;
      const step = { ArrowLeft: -side, ArrowRight: side, ArrowUp: -7, ArrowDown: 7, PageUp: -28, PageDown: 28 }[event.key];
      if (!step) return;
      event.preventDefault();
      move(Number(event.target.dataset.day) + step);
      if (anchor !== null) paint(Math.min(anchor, focused), Math.max(anchor, focused));
    });
    inputs.forEach((input, i) => {
      input.addEventListener('change', () => {
        const day = input.value.trim() ? o.parse(input.value.trim()) : null;
        if (day === undefined) {
          input.value = range[i] === null ? '' : o.iso(range[i]); // not a date
          return;
        }
        const ends = i ? [range[0], day] : [day, range[1]];
        if (ends[0] !== null && ends[1] !== null && ends[0] > ends[1]) ends.reverse();
        o.change(...ends);
        anchor = null;
        if (day !== null) month = monthOf(focused = clamp(day, o.first, o.last));
        draw();
      });
      input.addEventListener('keydown', event => {
        if (event.key !== 'Enter') return;
        event.preventDefault();
        input.blur(); // applies the change
        panel.hidePopover();
        button.focus();
      });
    });

    return (from, to) => {
      range = [from, to];
      inputs.forEach((input, i) => {
        input.value = range[i] === null ? '' : o.iso(range[i]);
        input.placeholder = o.iso(i ? o.last : o.first);
      });
      button.classList.toggle('active', from !== null || to !== null);
    };
  };

  /* A tooltip has one line per entry. Tabs separate the label, the value, and
     the class of the color of an entry. */
  const clean = text => String(text).replace(/[\t\n]+/g, ' ');
  const pair = (name, value, series = '') => `${clean(name)}\t${value}\t${series}`;
  const lines = (...entries) => entries.filter(Boolean).map(e => e.includes('\t') ? e : clean(e)).join('\n');

  const tooltip = element('div', { class: 'tooltip', role: 'presentation' });
  document.body.append(tooltip);
  let shown = null, content = '';
  const hide = () => { tooltip.classList.remove('shown'); shown = null; };
  const show = (target, x) => {
    const tip = target.dataset.tip;
    if (!tip.trim()) return;
    if (target !== shown || tip !== content) {
      tooltip.replaceChildren(...tip.split('\n').map((line, i) => {
        const [name, value, series] = line.split('\t');
        if (value === undefined) return element('div', { class: i ? 'sub' : 'head' }, name);
        const row = element('div', { class: series ? 'pair series' : 'pair' });
        if (series) row.append(element('i', { class: series }));
        row.append(element('span', { class: 'label' }, name), element('span', { class: 'mono' }, value));
        return row;
      }));
      [shown, content] = [target, tip];
    }
    // The top layer covers everything else, so the tooltip joins an open one.
    const layer = target.closest('dialog, [popover]') || document.body;
    if (tooltip.parentElement !== layer) layer.append(tooltip);
    // Large areas, such as the days of a chart, have the tooltip at the pointer.
    const box = target.getBoundingClientRect();
    const center = box.width > 80 && x !== undefined ? x : box.left + box.width / 2;
    const { offsetWidth: width, offsetHeight: height } = tooltip;
    const above = box.top - height - 8;
    const top = above >= MARGIN ? above : box.bottom + 8 + height <= innerHeight - MARGIN ? box.bottom + 8 : MARGIN;
    tooltip.style.left = `${clamp(center - width / 2, MARGIN, Math.max(MARGIN, innerWidth - width - MARGIN))}px`;
    tooltip.style.top = `${top}px`;
    tooltip.classList.add('shown');
  };
  document.addEventListener('pointermove', event => {
    const target = event.target.closest?.('[data-tip]');
    if (target) show(target, event.clientX); else if (shown) hide();
  });
  document.addEventListener('focusin', event => {
    const target = event.target.closest('[data-tip]');
    if (target && event.target.matches(':focus-visible')) show(target); else hide();
  });
  document.addEventListener('pointerleave', hide);
  document.addEventListener('click', hide);
  document.addEventListener('keydown', event => { if (event.key === 'Escape') hide(); });
  document.addEventListener('scroll', hide, { passive: true, capture: true });

  return { dropdown, dateRange, tips: { pair, lines } };
})();
