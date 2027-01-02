// The usage limits of a live report. It asks the server for them and draws the
// meter in the header, the list of all limits, and warnings. The server
// computes what depends on time; the shares of projects come from the turns of
// the page.
const followLimits = api => {
  'use strict';

  const { data, T, F, h, s, isolate, number, folder, isoDay, dayOf, clock, turns } = api;
  const L = T.Limits;
  const $ = id => document.getElementById(id);
  const button = $('limits');
  const popover = $('limits-popover');
  const toast = $('limits-toast');
  const WARN = 80, DANGER = 90;
  const HOUR = 60; // minutes

  /* ---------- What the browser keeps ---------- */

  // Choice of the header, the switch for warnings, and which ones were given.
  const KEY = 'burnmint-limits';
  const stored = () => {
    try { return JSON.parse(localStorage.getItem(KEY)) || {}; } catch { return {}; }
  };
  const { told: given, ...chosen } = stored();
  const choice = { auto: true, short: '', long: '', notify: false, ...chosen };
  // Which windows were announced is shared by the pages of this address, so
  // that only one of them does it.
  let told = given || {};
  const save = () => {
    try { localStorage.setItem(KEY, JSON.stringify({ ...choice, told })); } catch { /* not kept then */ }
  };

  /* ---------- Formats ---------- */

  const level = percent => percent >= DANGER ? 'danger' : percent >= WARN ? 'warn' : 'normal';
  const percent = v => isolate(F.PercentLeading ? `%${v}` : `${v}%`);
  const fill = (format, value) => format.replace('%s', () => value);
  const duration = minutes => {
    const m = Math.max(0, minutes);
    const parts = m >= 24 * HOUR ? [[L.DaysFormat, Math.floor(m / (24 * HOUR))], [L.HoursFormat, Math.floor(m / HOUR) % 24]]
      : m >= HOUR ? [[L.HoursFormat, Math.floor(m / HOUR)], [L.MinutesFormat, m % HOUR]] : [[L.MinutesFormat, m]];
    return parts.map(([format, n]) => fill(format, number(n))).join(' ');
  };
  // when names a time, with its day if that is not today.
  const when = minutes => {
    const day = dayOf(minutes);
    if (day === dayOf(now)) return isolate(clock(minutes));
    const name = day - dayOf(now) < 7 ? F.Weekdays[(day + 4) % 7] : isoDay(day); // 1970-01-01 was a Thursday
    return `${name} ${isolate(clock(minutes))}`;
  };
  const NAMES = { '5h': L.FiveHours, daily: L.Daily, weekly: L.Weekly };
  const windowName = w => [NAMES[w.Kind] || w.Kind, w.Model && isolate(w.Model)].filter(Boolean).join(' · ');
  const poolName = p => [p.Tool, p.Group || p.Plan].filter(Boolean).map(isolate).join(' · ');

  const track = (w) => h('span', { class: 'limit-track' },
    h('i', { 'width%': w.Expired ? 0 : Math.min(w.Used, 100) }),
    w.Elapsed >= 0 && h('u', { style: `inset-inline-start:${w.Elapsed}%` }));
  const value = w => w.Expired ? '—' : percent(w.Used);
  const levelOf = w => w.Expired ? 'normal' : level(w.Used);
  const icon = path => s('svg', { class: 'icon', viewBox: '0 0 16 16', 'aria-hidden': 'true' }, s('path', { d: path }));

  /* ---------- Shares of projects ---------- */

  // What of this computer counted against a window: the shares of the largest
  // projects and of the top model, by cost, or by tokens if nothing is priced.
  const shares = (pool, w) => {
    const counted = turns().filter(t => t.session.provider === pool.Provider && t.at >= w.Start && t.at <= now &&
      (!pool.Models || pool.Models.some(prefix => t.model.startsWith(prefix))) && (!w.Model || t.model.includes(w.Model.toLowerCase())));
    // A turn without a price would count as nothing by cost.
    const priced = !counted.some(t => t.unpriced) && counted.some(t => t.cost > 0);
    const weight = t => priced ? t.cost : t.tokens;
    const total = counted.reduce((n, t) => n + weight(t), 0);
    const top = (key, limit) => {
      const sums = new Map();
      for (const t of counted) sums.set(key(t), (sums.get(key(t)) || 0) + weight(t));
      return [...sums].sort((a, b) => b[1] - a[1]).slice(0, limit).map(([name, n]) => [name, Math.round(n / total * 100)]);
    };
    return total > 0 ? { projects: top(t => t.session.project, 3), models: top(t => t.model, 1) } : null;
  };
  const details = (pool, w) => {
    const line = (name, text, kind) => h('div', {}, h('span', { class: kind }, name), h('b', {}, text));
    // The turns tell what counted only if they are all there, and if it is
    // known since when the window runs.
    const known = w.Start > 0 && !w.Expired && !state.Filtered;
    const used = known && shares(pool, w);
    return h('div', { class: 'limit-details' },
      w.Expired && h('div', {}, h('span', { class: 'limit-label' }, L.HasReset)),
      w.Resets > 0 && !w.Expired && h('div', {}, h('span', {}, fill(L.ResetsFormat, when(w.Resets)))),
      used ? [
        used.projects.map(([name, share]) => line(h('bdi', {}, folder(name)), percent(share))),
        used.models.map(([name, share]) => line(`${T.TopModel}: ${isolate(name)}`, percent(share), 'limit-label')),
        h('div', {}, h('span', {}, L.LogsNote)),
      ] : known && h('div', {}, h('span', {}, L.NoLocalUsage)));
  };

  /* ---------- Warnings ---------- */

  // Browsers play sound only after a click or key, which makes this.
  let audio;
  const prepareSound = () => {
    audio ||= new AudioContext();
    audio.resume();
  };
  const chime = () => {
    if (!audio) return;
    audio.resume();
    [660, 880].forEach((frequency, i) => {
      const tone = audio.createOscillator();
      const gain = audio.createGain();
      const at = audio.currentTime + i * 0.16;
      tone.frequency.value = frequency;
      gain.gain.setValueAtTime(0.0001, at);
      gain.gain.exponentialRampToValueAtTime(0.15, at + 0.02);
      gain.gain.exponentialRampToValueAtTime(0.0001, at + 0.3);
      tone.connect(gain).connect(audio.destination);
      tone.start(at);
      tone.stop(at + 0.32);
    });
  };
  const system = () => 'Notification' in window ? Notification.permission : 'unsupported';

  const plainIcon = document.querySelector('link[rel="icon"]').href;
  // Systems need a picture in pixels, so the mark is drawn once.
  let mark = '';
  const picture = new Image();
  picture.addEventListener('load', () => {
    const canvas = Object.assign(document.createElement('canvas'), { width: 192, height: 192 });
    canvas.getContext('2d').drawImage(picture, 0, 0, 192, 192);
    mark = canvas.toDataURL();
  });
  picture.src = plainIcon;

  let dismissal;
  const dismiss = () => toast.classList.remove('shown');
  // The card leaves after a while, but not while it cannot be seen.
  const linger = () => {
    clearTimeout(dismissal);
    if (!document.hidden) dismissal = setTimeout(dismiss, 10000);
  };
  toast.addEventListener('pointerenter', () => clearTimeout(dismissal));
  toast.addEventListener('pointerleave', linger);

  const card = list => {
    toast.replaceChildren(...list.map(({ pool, w }, i) => h('div', { 'data-level': 'danger' },
      h('div', { class: 'limit-what' }, h('span', { class: 'dot' }), h('span', {}, `${isolate(pool.Short)} · ${windowName(w)}`), h('b', {}, value(w)),
        i === 0 && h('button', { type: 'button', class: 'control square plain', 'aria-label': popover.dataset.close, on: dismiss }, icon('M4 4l8 8M12 4l-8 8'))),
      track(w),
      h('small', {}, [w.Resets > 0 && fill(L.ResetsInFormat, duration(w.Resets - now)), w.Full && fill(L.PaceFormat, when(w.Full))].filter(Boolean).join(' · ')))));
    toast.classList.add('shown');
    linger();
  };

  // notify raises one notification of the system, or else shows the card with
  // our own sound. The system has its own, so they are never both given.
  const notify = list => {
    const inPage = () => { chime(); card(list); };
    if (system() !== 'granted') return inPage();
    const [{ pool, w }, ...others] = list;
    const lines = [];
    if (w.Resets > 0) lines.push(`${fill(L.ResetsInFormat, duration(w.Resets - now))} · ${when(w.Resets)}`);
    if (w.Full) lines.push(fill(L.PaceFormat, when(w.Full)));
    for (const o of others) lines.push(`${isolate(o.pool.Short)} · ${windowName(o.w)} · ${value(o.w)}`);
    try {
      const note = new Notification(`${isolate(pool.Short)} · ${windowName(w)} · ${value(w)}`,
        { body: lines.join('\n'), icon: mark || undefined, tag: 'burnmint-limits', renotify: true, lang: document.documentElement.lang, dir: F.RTL ? 'rtl' : 'ltr' });
      note.addEventListener('click', () => {
        focus();
        if (!popover.matches(':popover-open')) button.click();
        note.close();
      });
      note.addEventListener('error', inPage);
    } catch { inPage(); } // some browsers raise them only from a service worker
  };

  const title = document.title;
  const warn = all => {
    const current = all.filter(({ w }) => !w.Expired);
    const worst = Math.max(0, ...current.map(({ w }) => w.Used));
    const text = (worst >= WARN ? `${percent(worst)} · ` : '') + title;
    if (document.title !== text) document.title = text;
    const color = worst >= DANGER ? '#EF4444' : worst >= WARN ? '#FBBF24' : '';
    const href = color ? `data:image/svg+xml,${encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16"><circle cx="8" cy="8" r="7" fill="${color}"/></svg>`)}` : plainIcon;
    const link = document.querySelector('link[rel="icon"]');
    if (link.href !== href) link.href = href;

    if (!choice.notify) return;
    // Each window is announced once when it is almost full, until it resets.
    told = stored().told || told;
    const fresh = current.filter(({ w }) => {
      if (w.Used < DANGER) { delete told[w.ID]; return false; }
      return !(w.ID in told) || Math.abs(told[w.ID] - w.Resets) > 10; // the minute of a reset may waver
    });
    // Without the system, the open list shows the same, so the card waits.
    if (fresh.length && !(system() !== 'granted' && popover.matches(':popover-open') && !document.hidden)) {
      for (const { w } of fresh) told[w.ID] = w.Resets;
      notify(fresh);
    }
    save();
  };

  /* ---------- Meter and list ---------- */

  let state = null; // the last answer of the server
  let now = 0;
  const opened = new Set(); // windows with details

  const everyWindow = () => state.Pools.flatMap(pool => pool.Windows.map(w => ({ pool, w })));
  // The header has a place for a short window and one for the week.
  const PLACES = ['short', 'long'];
  const placeOf = w => w.Model ? '' : w.Kind === '5h' || w.Kind === 'daily' ? 'short' : w.Kind === 'weekly' ? 'long' : '';

  // Without a choice, the fullest limit of each length shows. Pools are
  // independent, so they are never averaged.
  const headerChoice = all => {
    const fullest = place => all.filter(x => placeOf(x.w) === place).reduce((a, b) => !a || (!b.w.Expired && (a.w.Expired || b.w.Used > a.w.Used)) ? b : a, null);
    const chosen = place => all.find(x => placeOf(x.w) === place && x.w.ID === choice[place]);
    const auto = choice.auto || !PLACES.some(chosen);
    return { auto, shown: Object.fromEntries(PLACES.map(place => [place, auto ? fullest(place) : chosen(place)])) };
  };

  const choose = changes => {
    Object.assign(choice, changes);
    told = stored().told || told;
    save();
    draw();
  };

  // fit makes room for the meter if the views or the buttons of the header no
  // longer fit into one row.
  const bar = button.parentElement;
  const crowded = () => {
    const tabs = bar.querySelector('.tabs'), actions = bar.querySelector('.actions');
    return tabs.scrollWidth > tabs.clientWidth + 1 || actions.scrollWidth > actions.clientWidth + 1 || actions.offsetHeight > 40;
  };
  const fit = () => {
    bar.classList.remove('tight', 'stacked');
    // Narrow screens have rows of their own for the views, by the styles.
    if (innerWidth <= 600) return;
    if (crowded()) bar.classList.add('tight');
    if (crowded()) bar.classList.replace('tight', 'stacked');
  };

  const drawMeter = (all, shown) => {
    const places = PLACES.filter(place => shown[place]);
    button.hidden = !state.Pools.length && !state.Failed && !state.Pending;
    if (!places.length) {
      const text = state.Pending && !state.Pools.length ? L.Loading : state.Failed && !state.Pools.length ? L.Unavailable : L.Title;
      button.replaceChildren(h('span', { class: 'limits-note' }, text));
      button.setAttribute('aria-label', L.Title);
      return;
    }
    const rest = all.filter(x => !places.some(place => shown[place] === x));
    const same = places.length === 2 && shown.short.pool.Short === shown.long.pool.Short;
    const spoken = [];
    const slots = places.map((place, i) => {
      const { pool, w } = shown[place];
      spoken.push([pool.Short, windowName(w), value(w), pool.Outdated && L.NotUpdated].filter(Boolean).join(' '));
      const name = h('span', { class: 'limit-name' }, isolate(pool.Short));
      const cells = [h('span', { class: 'limit-window' }, windowName(w)), track(w), h('b', {}, value(w))];
      // The tool of both rows is written once, halfway between them.
      if (!same || i === 0) cells.unshift(name);
      for (const cell of cells) cell.style.gridRow = same && cell === name ? '1 / 3' : String(i + 1);
      return h('span', { class: pool.Outdated ? 'limit-slot outdated' : 'limit-slot', 'data-level': levelOf(w) }, cells);
    });
    const others = rest.length > 0 && h('span', { class: 'limit-others', 'data-level': level(Math.max(0, ...rest.filter(x => !x.w.Expired).map(x => x.w.Used))) }, isolate(`+${rest.length}`));
    if (others) others.style.gridRow = `1 / ${places.length + 1}`;
    button.replaceChildren(...slots, ...(others ? [others] : []));
    button.setAttribute('aria-label', `${L.Title}: ${spoken.join(', ')}`);
  };

  const switchRow = (label, on, text, focus, toggle) => h('section', { class: 'limit-option' }, h('span', {}, label),
    h('button', { type: 'button', class: 'control small', 'aria-pressed': String(on), 'data-focus': focus, on: toggle }, h('span', { class: 'dot' }), h('span', {}, text)));

  // age tells how old values are, if they are old or could not be updated.
  const age = pool => [
    pool.Outdated && L.NotUpdated,
    (pool.Age >= 15 || pool.Outdated && pool.Age > 0) && fill(L.AgoFormat, duration(pool.Age)),
  ].filter(Boolean).join(' · ');

  const drawList = (all, auto, shown) => {
    const current = Object.fromEntries(PLACES.map(place => [place, shown[place]?.w.ID || '']));
    const poolSection = pool => {
      // The name of a pool shows its windows in the header, and only those.
      const head = h('button', {
        type: 'button', class: 'limit-head', 'data-focus': pool.ID,
        on: () => choose({ auto: false, short: '', long: '', ...Object.fromEntries(pool.Windows.filter(placeOf).map(w => [placeOf(w), w.ID])) }),
      }, h('span', {}, poolName(pool)), h('small', {}, age(pool)));
      const rows = pool.Windows.map(w => {
        const place = placeOf(w);
        const on = place !== '' && current[place] === w.ID;
        const row = h('button', {
          type: 'button', class: 'limit-row', 'data-level': levelOf(w), 'data-focus': w.ID, 'aria-pressed': place ? String(on) : undefined,
          on: () => {
            // Unpicking the last limit would leave the header empty.
            if (!place || on && PLACES.filter(p => current[p]).length === 1) return;
            choose({ ...current, auto: false, [place]: on ? '' : w.ID });
          },
        }, h('span', { class: 'limit-window' }, windowName(w)), track(w), h('b', {}, value(w)),
        h('span', { class: 'limit-left' }, w.Expired ? L.HasReset : w.Resets > 0 && duration(w.Resets - now)),
        w.Full > 0 && h('span', { class: 'limit-pace' }, fill(L.PaceFormat, when(w.Full))));
        const info = (w.Expired || w.Resets > 0) && h('button', {
          type: 'button', class: 'limit-info', 'aria-label': `${L.Details}: ${pool.Short} ${windowName(w)}`, 'aria-expanded': String(opened.has(w.ID)), 'data-focus': `info|${w.ID}`,
          on: event => {
            event.stopPropagation(); // the list is redrawn, so the target would look outside of it
            if (!opened.delete(w.ID)) opened.add(w.ID);
            draw();
          },
        }, s('svg', { class: 'icon', viewBox: '0 0 16 16', 'aria-hidden': 'true' }, s('circle', { cx: 8, cy: 8, r: 6 }), s('path', { d: 'M8 7.5v3.5M8 5v.01' })));
        return h('div', { class: on ? 'limit-line on' : 'limit-line' }, row, info, opened.has(w.ID) && details(pool, w));
      });
      return h('section', { class: pool.Outdated || pool.Age >= 30 ? 'limit-stale' : '' }, head, rows);
    };

    const focused = popover.contains(document.activeElement) ? document.activeElement.dataset.focus : '';
    popover.replaceChildren(...[
      all.length > 0 && switchRow(L.ShowInHeader, auto, L.Auto, 'auto', () => choose({ auto: !auto, ...current })),
      ...state.Pools.map(poolSection),
      ...(state.Failed || []).map(name => h('section', {}, h('div', { class: 'limit-head' }, h('span', {}, isolate(name))), h('div', { class: 'limit-message' }, L.Unavailable))),
      state.Pending && h('section', {}, h('div', { class: 'limit-message' }, L.Loading)),
      switchRow(fill(L.NotifyFormat, percent(DANGER)) + (choice.notify && system() !== 'granted' ? ` · ${L.NoSystemAccess}` : ''), choice.notify, choice.notify ? L.On : L.Off, 'notify', () => {
        choice.notify = !choice.notify;
        told = {};
        save();
        dismiss();
        if (choice.notify) {
          prepareSound();
          if (system() === 'default') Notification.requestPermission().then(draw);
        }
        draw();
        schedule();
      }),
    ].filter(Boolean));
    if (focused) popover.querySelector(`[data-focus="${CSS.escape(focused)}"]`)?.focus({ preventScroll: true });
  };

  const draw = () => {
    if (!state) return;
    const all = everyWindow();
    const { auto, shown } = headerChoice(all);
    drawMeter(all, shown);
    fit();
    if (popover.matches(':popover-open')) drawList(all, auto, shown);
    warn(all);
  };

  /* ---------- Requests ---------- */

  // The server asks the tools only while a page wants to know: while it is
  // visible, or warns in the background, and the switch for live updates is on.
  const live = () => $('live')?.getAttribute('aria-pressed') !== 'false';
  let timer = 0, busy = false, last = '';
  const schedule = () => {
    clearTimeout(timer);
    if (!live() || document.hidden && !choice.notify) return;
    const wait = state?.Pending ? 2000 : document.hidden ? 60000 : Math.max(data.Interval, 5000);
    timer = setTimeout(poll, wait);
  };
  const poll = async () => {
    clearTimeout(timer);
    if (busy || !live()) return;
    busy = true;
    try {
      const response = await fetch(`limits?run=${data.Run}`);
      // The report itself notices a restarted server or a lost connection.
      if (response.ok) {
        const text = await response.text();
        if (text !== last) {
          last = text;
          state = JSON.parse(text);
          now = state.Now;
          draw();
        }
      }
    } catch { /* tried again later */ }
    busy = false;
    schedule();
  };

  const place = () => {
    const box = button.getBoundingClientRect();
    const left = F.RTL ? box.left : box.right - popover.offsetWidth;
    popover.style.left = `${Math.max(8, Math.min(left, innerWidth - popover.offsetWidth - 8))}px`;
    popover.style.top = `${box.bottom + 4}px`;
    popover.style.maxHeight = `${Math.max(160, innerHeight - box.bottom - 12)}px`;
  };
  popover.addEventListener('toggle', event => {
    const open = event.newState === 'open';
    button.setAttribute('aria-expanded', String(open));
    if (!open) { draw(); return; } // a waiting card may show now
    dismiss();
    if (state) {
      const all = everyWindow();
      const { auto, shown } = headerChoice(all);
      drawList(all, auto, shown);
    }
    place();
  });
  addEventListener('resize', () => {
    fit();
    if (popover.matches(':popover-open')) place();
  });
  // The period in the header changes its width.
  new ResizeObserver(() => requestAnimationFrame(fit)).observe($('range'));
  document.addEventListener('visibilitychange', () => {
    if (document.hidden) { schedule(); return; }
    if (toast.classList.contains('shown')) linger();
    poll();
  });
  // The switch of the report pauses the limits as well.
  $('live')?.addEventListener('click', () => { if (live()) poll(); else clearTimeout(timer); });
  // A page that warns needs a click or key before it may play its sound.
  for (const type of ['pointerdown', 'keydown']) addEventListener(type, () => { if (choice.notify) prepareSound(); }, { once: true });

  // The choice is shared with other pages of this address. Which warnings were
  // given is read when needed; redrawing for it could give them again.
  addEventListener('storage', event => {
    if (event.key !== KEY) return;
    const { told: shared, ...others } = stored();
    if (Object.entries(others).every(([name, value]) => choice[name] === value)) return;
    Object.assign(choice, others);
    told = shared || {};
    draw();
    schedule();
  });

  poll();
};
