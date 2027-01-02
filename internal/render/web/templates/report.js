(() => {
  'use strict';

  const data = JSON.parse(document.getElementById('data').textContent);
  const { Text: T, Format: F } = data;
  const $ = id => document.getElementById(id);
  const DAY = 24 * 60; // minutes
  const COLORS = 4; // the last one is shared by everything beyond the largest
  const MISSED_CACHE = 1, AFTER_COMPACTION = 2, UNDATED = 4;
  const K150 = 150000, K200 = 200000, K300 = 300000;

  /* ---------- Number and date formats, as in package i18n ---------- */

  // Go rounds halves to the even digit, toFixed away from zero. Only multiples
  // of a power of two are exact halves.
  const fixed = (v, digits) => {
    const scaled = v * 10 ** digits;
    const half = scaled % 1 === 0.5 && Number.isInteger(v * 2 ** (digits + 1));
    return (half ? 2 * Math.round(scaled / 2) / 10 ** digits : v).toFixed(digits);
  };
  const isolate = s => F.RTL ? `\u2066${s}\u2069` : s;
  const decimal = (v, digits) => {
    const [whole, fraction] = (digits < 0 ? String(v) : fixed(v, digits)).split('.');
    const grouped = whole.replace(/\B(?=(\d{3})+$)/g, F.Group);
    return fraction ? grouped + F.Decimal + fraction : grouped;
  };
  const abbreviate = n => {
    if (n >= 999995000) return [n / 1e9, 2, F.Billion];
    if (n >= 999950) return [n / 1e6, 2, F.Million];
    if (n >= 1000) return [n / 1e3, 1, F.Thousand];
    return [n, 0, ''];
  };
  const number = n => isolate(decimal(n, 0));
  const short = n => { const [v, digits, unit] = abbreviate(n); return isolate(decimal(v, digits) + unit); };
  const tick = n => { const [v, , unit] = abbreviate(n); return isolate(decimal(v, -1) + unit); };
  const money = v => {
    if (v < 0) return `-${money(-v)}`;
    const s = decimal(v, v > 0 && v < 0.01 ? 4 : 2);
    return F.SymbolFirst ? `$${s}` : `${s} $`;
  };
  const estimate = (v, partial, unknown) => isolate(!partial ? money(v) : unknown ? 'n/a' : `~${money(v)}`);
  const cost = t => estimate(t.cost, t.partial, t.cost === 0);
  const saved = t => estimate(Math.abs(t.saved), t.partial, t.cost === 0 && t.saved === 0);
  const percent = v => { const s = decimal(v, 1); return isolate(F.PercentLeading ? `%${s}` : `${s}%`); };
  const count = (n, noun) => `${number(n)} ${n === 1 ? noun.One : noun.Other}`;
  const two = n => String(n).padStart(2, '0');

  // Days count from 1970-01-01, which was a Thursday.
  const dayOf = minutes => Math.floor(minutes / DAY);
  const weekday = day => (day + 3) % 7; // from Monday
  const shortDay = day => {
    const d = new Date(day * 864e5);
    if (F.RTL) return isoDay(day).slice(5); // joined scripts cannot be cut
    const [month, date] = [F.ShortMonths[d.getUTCMonth()], d.getUTCDate()];
    return F.MonthFirst ? `${month} ${date}` : `${date} ${month}`;
  };
  const weekdayLength = Math.max(...F.Weekdays.map(name => name.length));
  const isoDay = day => new Date(day * 864e5).toISOString().slice(0, 10);
  const parseDay = iso => Math.round(Date.parse(iso) / 864e5);
  const longDay = day => {
    const d = new Date(day * 864e5);
    const [month, date, year] = [F.Months[d.getUTCMonth()], d.getUTCDate(), d.getUTCFullYear()];
    return F.MonthFirst ? `${month} ${date}, ${year}` : `${date} ${month} ${year}`;
  };
  // rangeName is short if the year is clear.
  const rangeName = (from, to) => isolate(to - from < 365 && !F.RTL ? (from === to ? longDay(from) : `${shortDay(from)} – ${shortDay(to)}`) : from === to ? isoDay(from) : `${isoDay(from)} – ${isoDay(to)}`);
  const dateTime = minutes => isolate(`${isoDay(dayOf(minutes))} ${clock(minutes)}`);
  const clock = minutes => { const m = minutes - dayOf(minutes) * DAY; return `${two(Math.floor(m / 60))}:${two(m % 60)}`; };

  const folder = path => path.replace(/[\\/]+$/, '').split(/[\\/]/).pop() || path;
  const cut = (s, length) => [...s].length > length ? `${[...s].slice(0, length - 1).join('')}…` : s;

  /* ---------- Elements ---------- */

  const SVG = 'http://www.w3.org/2000/svg';
  const fill = (element, attributes, children) => {
    for (const [name, value] of Object.entries(attributes || {})) {
      if (value === undefined || value === null || value === false) continue;
      if (name === 'on') element.addEventListener('click', value);
      else if (name === 'width%') element.style.width = `${value}%`;
      else if (name === 'grow') element.style.flexGrow = value;
      else element.setAttribute(name, value === true ? '' : value);
    }
    element.append(...children.flat(4).filter(c => c !== null && c !== undefined && c !== false));
    return element;
  };
  const h = (tag, attributes, ...children) => fill(document.createElement(tag), attributes, children);
  const s = (tag, attributes, ...children) => fill(document.createElementNS(SVG, tag), attributes, children);
  const drawing = (width, height, attributes, ...children) =>
    s('svg', { viewBox: `0 0 ${width} ${height}`, direction: 'ltr', role: 'img', ...attributes }, ...children);
  const label = (x, y, text, attributes) => s('text', { class: 'tick', x, y, ...attributes }, text);
  const { pair, lines: tips } = controls.tips;
  const bdi = text => h('bdi', {}, text);

  /* ---------- Data ---------- */

  const providerTitle = Object.fromEntries(data.Providers.map(p => [p.Name, p.Title]));
  const sessions = [];
  let allTurns = [], badges = {};
  let [now, today, firstDay, lastDay] = [0, 0, 0, 0];
  let usedDays = new Set(); // with tokens
  const readRow = (row, tables, session) => {
    Object.assign(session, {
      key: row.Key, id: row.ID, provider: row.Provider, project: tables.Projects[row.Project], last: row.Last, compactions: row.Compactions,
      tools: (row.Tools || []).map((v, i) => i % 2 ? v : tables.Tools[v]), // pairs of name and calls
    });
    let at = 0;
    session.turns = (row.Turns || []).map((v, i) => {
      at += v[0];
      const [, model, input, write, read, output, price, saving, flags, ...tools] = v;
      const context = input + write + read;
      const { Name: name, Priced: priced } = tables.Models[model];
      return {
        session, number: i + 1, at, day: dayOf(at), input, write, read, output, context, tokens: context + output,
        model: name, unpriced: !priced && context + output > 0,
        cost: price / 1e6, saved: saving / 1e6, flags, tools: tools.map(tool => tables.Tools[tool]),
      };
    });
  };
  // load adds sessions. In a live report, it also replaces and removes them.
  // Replaced ones stay the same object, which keeps them open and in place.
  const load = tables => {
    const removed = new Set(tables.Removed);
    const kept = sessions.filter(session => !removed.has(session.key));
    if (kept.length < sessions.length) sessions.splice(0, sessions.length, ...kept);
    const known = new Map(sessions.filter(session => session.key).map(session => [session.key, session]));
    for (const row of tables.Sessions || []) {
      let session = known.get(row.Key);
      if (!session) sessions.push(session = {});
      readRow(row, tables, session);
    }
    allTurns = sessions.flatMap(session => session.turns);
    badges = tables.Badges;
    now = tables.Now;
    today = dayOf(now);
    usedDays = new Set(allTurns.filter(t => t.tokens > 0).map(t => t.day));
    firstDay = [...usedDays].reduce((a, b) => Math.min(a, b), today);
    lastDay = [...usedDays].reduce((a, b) => Math.max(a, b), firstDay);
  };
  load(data);
  delete data.Sessions; // large, and no longer needed

  const sum = turns => {
    const t = {
      turns: turns.length, input: 0, write: 0, read: 0, output: 0, tokens: 0, context: 0, cost: 0, saved: 0,
      partial: false, peak: 0, over150: 0, over200: 0, compactions: 0, misses: 0, last: 0,
    };
    for (const turn of turns) {
      for (const key of ['input', 'write', 'read', 'output', 'tokens', 'context', 'cost', 'saved']) t[key] += turn[key];
      t.partial = t.partial || turn.unpriced;
      t.peak = Math.max(t.peak, turn.context);
      t.last = Math.max(t.last, turn.at);
      if (turn.context >= K150) t.over150++;
      if (turn.context >= K200) t.over200++;
      if (turn.flags & AFTER_COMPACTION) t.compactions++;
      if (turn.flags & MISSED_CACHE) t.misses++;
    }
    t.hit = t.context ? t.read / t.context * 100 : 0;
    return t;
  };
  const group = (items, key) => {
    const groups = new Map();
    for (const item of items) {
      const k = key(item);
      if (!groups.has(k)) groups.set(k, []);
      groups.get(k).push(item);
    }
    return groups;
  };
  const ranked = (turns, key) => [...group(turns, key)]
    .map(([name, list]) => ({ name, list, ...sum(list) }))
    .sort((a, b) => b.tokens - a.tokens || (a.name < b.name ? -1 : 1));

  /* ---------- Filters ---------- */

  const DEFAULT_DAYS = 30;
  const VIEWS = ['overview', 'sessions', 'activity', 'cache'];
  const none = { provider: '', project: '', model: '', from: '', to: '' };
  const filters = { ...none };
  const view = { name: 'overview', metric: 'tokens', stack: 'model', sort: 'last', ascending: false, query: '', limit: 25, expanded: new Set(), session: null };

  const matches = (turn, f) =>
    (!f.provider || turn.session.provider === f.provider) && (!f.project || turn.session.project === f.project) &&
    (!f.model || turn.model === f.model) && (!f.from || turn.day >= parseDay(f.from)) && (!f.to || turn.day <= parseDay(f.to));
  // Whole sessions match, so that facts recorded without a turn count as well.
  const whole = () => !filters.model && !filters.from && !filters.to;

  // The page opens with the last 30 days, which can be compared with the ones
  // before, unless there is nothing older or nothing newer to see.
  const defaultFrom = () => {
    const from = today - DEFAULT_DAYS + 1;
    return firstDay < from && lastDay >= from ? isoDay(from) : '';
  };
  // dropMissing resets choices that the selected source does not have.
  const dropMissing = () => {
    for (const key of ['project', 'model']) {
      if (filters[key] && !allTurns.some(t => t.tokens > 0 && matches(t, { ...none, provider: filters.provider, [key]: filters[key] }))) filters[key] = '';
    }
  };
  const update = changes => {
    Object.assign(filters, changes);
    dropMissing();
    view.limit = 25;
    writeHash();
    render();
  };
  const writeHash = (push = false) => {
    const query = new URLSearchParams(Object.entries(filters).filter(([, value]) => value));
    if (!filters.from && !filters.to && defaultFrom()) query.set('period', 'all');
    if (filters.from === defaultFrom() && !filters.to) query.delete('from');
    if (view.name !== VIEWS[0]) query.set('view', view.name);
    try {
      history[push ? 'pushState' : 'replaceState'](null, '', String(query) ? `#${query}` : location.pathname + location.search);
    } catch { /* some viewers do not allow this; the filters work without */ }
  };
  const toggle = (key, value) => update({ [key]: filters[key] === value ? '' : value });
  // toggleDays selects days, and returns to the previous period if they are
  // selected already.
  let wider = null;
  const toggleDays = (from, to) => {
    if (filters.from === isoDay(from) && filters.to === isoDay(to)) { update(wider || { from: defaultFrom(), to: '' }); return; }
    wider = { from: filters.from, to: filters.to };
    update({ from: isoDay(from), to: isoDay(to) });
  };
  const validDay = value => /^\d{4}-\d\d-\d\d$/.test(value) && Date.parse(value) > 0 && isoDay(parseDay(value)) === value;
  // readHash applies the filters in the address. Other anchors keep them.
  const readHash = () => {
    if (location.hash && !location.hash.includes('=')) return;
    const query = new URLSearchParams(location.hash.slice(1));
    for (const key of Object.keys(none)) {
      const value = query.get(key) || '';
      const invalid = key === 'provider' ? !Object.hasOwn(providerTitle, value) : key === 'from' || key === 'to' ? !validDay(value) : false;
      filters[key] = invalid ? '' : value;
    }
    if (!filters.from && !filters.to && query.get('period') !== 'all') filters.from = defaultFrom();
    view.name = VIEWS.includes(query.get('view')) ? query.get('view') : VIEWS[0];
    dropMissing();
    view.limit = 25;
  };

  const setRange = controls.dateRange($('range'), $('range-popover'), [$('from'), $('to')], {
    months: F.Months, weekdays: F.Weekdays, name: longDay, iso: isoDay, parse: value => validDay(value) ? parseDay(value) : undefined,
    used: day => usedDays.has(day), get first() { return firstDay; }, get last() { return Math.max(today, lastDay); },
    change: (from, to) => update({ from: from === null ? '' : isoDay(from), to: to === null ? '' : isoDay(to) }),
  });
  const setOptions = Object.fromEntries(['provider', 'project', 'model'].filter($).map(key => [key, controls.dropdown($(key), value => update({ [key]: value }))]));

  const press = (selector, test) => {
    for (const button of document.querySelectorAll(selector)) button.setAttribute('aria-pressed', String(test(button.dataset)));
  };
  const renderControls = () => {
    press('#controls [data-days]', d => !filters.to && filters.from === (d.days === '0' ? '' : isoDay(today - d.days + 1)));
    press('[data-metric]', d => d.metric === view.metric);
    press('[data-stack]', d => d.stack === view.stack);
    for (const tab of document.querySelectorAll('[data-view]')) {
      const selected = tab.dataset.view === view.name;
      tab.setAttribute('aria-selected', String(selected));
      tab.tabIndex = selected ? 0 : -1;
    }
    const [from, to] = [filters.from, filters.to].map(value => value ? parseDay(value) : null);
    setRange(from, to);
    const title = name => providerTitle[name];
    const days = rangeName(from ?? firstDay, to ?? (from === null ? lastDay : Math.max(today, from)));
    const preset = document.querySelector('#presets [aria-pressed="true"]');
    $('range').querySelector('.value-label').textContent = preset ? preset.textContent : days;
    $('range-days').textContent = preset ? days : '';
    // Every other filter is visible, and can be removed with one click.
    const chips = [['provider', T.Source, title], ['project', T.Project, folder], ['model', T.Model, m => m]].filter(([key]) => filters[key]);
    $('chips').hidden = !chips.length;
    $('chip-list').replaceChildren(...chips.map(([key, name, text]) => h('button', { type: 'button', class: 'chip', 'data-key': key, 'data-tip': T.Reset, on: () => update({ [key]: '' }) },
      h('span', {}, name), bdi(text(filters[key])), s('svg', { class: 'icon', viewBox: '0 0 16 16', 'aria-hidden': 'true' }, s('path', { d: 'M4.5 4.5l7 7M11.5 4.5l-7 7' })))));
    $('filter-count').hidden = !chips.length;
    $('filter-count').textContent = chips.length;
    const scope = allTurns.filter(t => matches(t, { ...none, provider: filters.provider }));
    for (const [key, turns, of, text, all] of [
      ['provider', allTurns, t => t.session.provider, title, T.All], ['project', scope, t => t.session.project, folder, T.AllProjects], ['model', scope, t => t.model, m => m, T.AllModels],
    ]) {
      if (!setOptions[key]) continue;
      const options = ranked(turns, of).filter(g => g.tokens > 0).map(g => ({ value: g.name, label: text(g.name), note: short(g.tokens), title: g.name }));
      setOptions[key]([{ value: '', label: all }, ...options], filters[key]);
    }
  };

  /* ---------- Overview ---------- */

  const stats = entries => entries.map(([name, value, style]) => h('div', {}, h('dt', {}, name), h('dd', { class: style }, value)));

  // ranking draws rows of {name, full, value, amount, share, dot, pressed, on}
  // and offers the ones beyond the limit.
  const ranking = (id, rows, limit = 6) => {
    const highest = Math.max(Number.MIN_VALUE, ...rows.map(r => r.amount));
    const visible = view.expanded.has(id) ? rows : rows.slice(0, limit);
    $(id).replaceChildren(...visible.map(r => h('li', {}, h(r.on ? 'button' : 'div', {
      class: 'row', type: r.on && 'button', on: r.on, 'data-key': r.full || r.name, 'aria-pressed': r.pressed === undefined ? null : String(r.pressed),
    },
    h('span', { class: 'name', 'data-tip': r.tip || (r.full && r.full !== r.name ? tips(isolate(r.full)) : null) }, r.dot && h('i', { class: r.dot }), bdi(r.name)),
    r.strip, h('span', { class: 'value' }, r.value), h('span', { class: 'share' }, r.share),
    !r.plain && h('span', { class: 'bar-fill' }, h('i', { class: r.dot || 's0', 'width%': r.amount / highest * 100 }))))));
    if (!rows.length) $(id).append(h('li', { class: 'muted' }, '-'));
    if (rows.length > visible.length) {
      $(id).append(h('li', {}, h('button', { type: 'button', class: 'control plain small all', 'data-key': 'all', on: () => { view.expanded.add(id); render(); } },
        T.ShowMore, h('span', { class: 'mono' }, isolate(`+${number(rows.length - visible.length)}`)))));
    }
  };

  // Each figure of the headline is also a metric of the chart and the rankings.
  const METRICS = {
    tokens: { of: t => t.tokens, text: t => short(t.tokens), tick, least: 1 },
    cost: { of: t => t.cost, text: cost, tick: v => isolate(money(v)), least: 0 },
    saved: { of: t => t.saved, text: saved, tick: v => isolate(money(v)), least: 0 },
    hit: { of: t => t.tokens, text: t => percent(t.hit) },
    turns: { of: () => 1, text: t => number(t.turns), tick, least: 1 },
  };
  const amount = (metric, turns) => turns.reduce((n, t) => n + METRICS[metric].of(t), 0);

  // before returns the turns of the period of the same length before the
  // selected one, if the logs reach back that far.
  const before = () => {
    if (!filters.from) return null;
    const from = parseDay(filters.from);
    const to = filters.to ? parseDay(filters.to) : Math.max(today, from);
    const [start, end] = [from - (to - from + 1), from - 1];
    if (start < firstDay) return null;
    const turns = allTurns.filter(t => matches(t, { ...filters, from: isoDay(start), to: isoDay(end) }));
    const t = sum(turns);
    return t.tokens ? { ...t, list: turns, length: to - from + 1, name: isolate(start === end ? isoDay(start) : `${isoDay(start)} – ${isoDay(end)}`) } : null;
  };
  const renderHeadline = (turns, t) => {
    $('tokens').textContent = short(t.tokens);
    $('total').textContent = number(t.tokens);
    $('cost').textContent = cost(t);
    $('cost-sub').textContent = t.tokens ? `${T.CostPerMillion}: ${estimate(t.cost / t.tokens * 1e6, t.partial, t.cost === 0)}` : '';
    $('saved').textContent = saved(t);
    $('saved-label').textContent = t.saved < 0 ? T.CacheSurcharge : T.CacheSaved;
    $('saved-sub').textContent = t.saved > 0 && t.cost > 0 ? $('saved-sub').dataset.format.replace('%s', isolate(decimal(t.saved / t.cost, 1))) : '';
    $('hit').textContent = percent(t.hit);
    $('hit-sub').textContent = `${T.CacheMisses}: ${number(t.misses)}`;
    $('turns-total').textContent = number(t.turns);
    $('turns-sub').textContent = count(new Set(turns.map(turn => turn.session)).size, T.Session);

    const old = before();
    const good = { cost: -1, saved: 1, hit: 1 }; // more tokens or turns are neither good nor bad
    for (const metric of Object.keys(METRICS)) {
      const e = $(`${metric}-delta`);
      const of = x => metric === 'hit' ? x.hit : x[metric];
      let text = '', sign = 0;
      // A change of the hit rate is the difference of two percentages.
      if (old && (metric === 'hit' || of(old) > 0 && of(t) >= 0) && !(metric === 'cost' && (old.partial || t.partial) && !old.cost)) {
        const change = metric === 'hit' ? of(t) - of(old) : (of(t) / of(old) - 1) * 100;
        sign = Math.abs(change) < 0.05 ? 0 : Math.sign(change);
        const size = Math.min(999, Math.abs(change));
        const digits = decimal(size, size < 10 ? 1 : 0);
        text = isolate(`${sign > 0 ? '↑' : sign < 0 ? '↓' : ''}${metric === 'hit' || !F.PercentLeading ? digits : `%${digits}`}${metric === 'hit' || F.PercentLeading ? '' : '%'}${Math.abs(change) > 999 ? '+' : ''}`);
      }
      e.textContent = text;
      e.className = `delta ${sign * (good[metric] || 0) > 0 ? 'good' : sign * (good[metric] || 0) < 0 ? 'bad' : ''}`;
      if (text) e.dataset.tip = tips(old.name, pair(metric === 'turns' ? T.Turn.Other : { tokens: T.Tokens, cost: T.Cost, saved: T.CacheSaved, hit: T.CacheHit }[metric], METRICS[metric].text(old)));
      else delete e.dataset.tip;
    }
  };

  const renderHighlights = (turns, t) => {
    const card = (name, value, where, on, style) => h('button', { type: 'button', class: 'highlight', 'data-key': name, on },
      h('span', { class: 'label' }, name), h('b', { class: style }, value), h('span', { class: 'where' }, where));
    const days = ranked(turns, turn => turn.day);
    const session = rows.reduce((a, b) => b.cost > a.cost ? b : a);
    const [turn] = costliest([...turns], 1);
    const peak = turns.reduce((a, b) => b.context > a.context ? b : a);
    const at = x => [bdi(folder(x.session.project)), ' · ', isolate(`#${number(x.number)}`)];
    $('highlights').replaceChildren(
      card($('highlights').dataset.day, short(days[0].tokens), longDay(days[0].name), () => toggleDays(days[0].name, days[0].name)),
      card(T.TopSession, cost(session), [bdi(folder(session.project)), ' · ', count(session.turns, T.Turn)], () => openSession(session.session)),
      card(T.TopTurn, turn ? cost({ cost: turn.cost }) : '-', turn ? at(turn) : '', () => openSession((turn || peak).session)),
      card(T.PeakContext, short(t.peak), at(peak), () => openSession(peak.session), t.peak >= K150 ? 'amber' : ''));
  };

  const renderComparison = () => {
    if (!$('comparison')) return;
    const turns = allTurns.filter(t => matches(t, { ...filters, provider: '' }));
    $('comparison').replaceChildren(h('table', { class: 'openable' },
      h('thead', {}, h('tr', {}, h('th', {}, T.Source), [T.Tokens, T.Cost, T.CostPerMillion, T.CacheHit, T.PeakContext, T.Session.Other, T.Turn.Other].map(name => h('th', { class: 'num' }, name)))),
      h('tbody', {}, data.Providers.map(p => {
        const list = turns.filter(t => t.session.provider === p.Name);
        const t = sum(list);
        return h('tr', { class: filters.provider === p.Name && 'current', on: () => toggle('provider', p.Name) },
          h('td', {}, h('button', { type: 'button', class: 'link', 'data-key': p.Name, 'aria-pressed': String(filters.provider === p.Name) }, p.Title)),
          h('td', { class: 'num' }, short(t.tokens)), h('td', { class: 'num amber' }, cost(t)),
          [t.tokens ? estimate(t.cost / t.tokens * 1e6, t.partial, t.cost === 0) : '-', t.tokens ? percent(t.hit) : '-', short(t.peak), number(new Set(list.map(turn => turn.session)).size), number(t.turns)].map(v => h('td', { class: 'num' }, v)));
      }))));
  };
  const extraCompactions = turns => whole() ? [...new Set(turns.map(t => t.session))].reduce((n, session) => n + session.compactions, 0) : 0;

  const heatLevel = (value, highest) => value > 0 ? Math.max(1, Math.ceil(value / highest * 4)) : 0;

  const renderActivity = (turns, active) => {
    let [run, longest, current] = [0, 0, 0];
    active.forEach((day, i) => {
      run = i && active[i - 1] === day - 1 ? run + 1 : 1;
      longest = Math.max(longest, run);
    });
    if (active.length && active[active.length - 1] >= today - 1) current = run;
    $('activity').replaceChildren(...stats([
      [T.ActiveDays, number(active.length)], [T.CurrentStreak, count(current, T.Day)], [T.LongestStreak, count(longest, T.Day)],
      [T.Session.Other, number(new Set(turns.map(t => t.session)).size)],
    ]));

    // One column per week, starting on Monday, for a year. The calendar also
    // selects days, so it shows the ones outside of the period as well, dimmed.
    const [from, to] = [filters.from ? parseDay(filters.from) : 0, filters.to ? parseDay(filters.to) : Number.MAX_SAFE_INTEGER];
    const year = allTurns.filter(t => t.tokens > 0 && matches(t, { ...filters, from: '', to: '' }));
    const [size, pitch, left, top] = [12, 15, Math.max(46, 12 + Math.ceil(5.5 * weekdayLength)), 20];
    const last = Math.max(today, lastDay);
    const monday = day => day - weekday(day);
    const weeks = 53;
    const start = monday(last) - 7 * (weeks - 1);
    const byDay = group(year, t => t.day);
    const totals = new Map([...byDay].map(([day, list]) => [day, sum(list)]));
    const highest = Math.max(...[...totals].filter(([day]) => day >= start).map(([, t]) => t.tokens));
    const parts = [0, 2, 4].map(row => label(left - 8, top + row * pitch + 10, F.Weekdays[row + 1], { 'text-anchor': 'end' }));
    let labelled = -10;
    for (let day = start; day <= last; day++) {
      const week = Math.floor((day - start) / 7);
      const [x, y] = [left + week * pitch, top + (day - start) % 7 * pitch];
      const date = new Date(day * 864e5);
      if (date.getUTCDate() === 1 && week - labelled >= 4 && week < weeks - 1) {
        parts.push(label(x, 12, F.ShortMonths[date.getUTCMonth()]));
        labelled = week;
      }
      const t = totals.get(day);
      const level = t ? heatLevel(t.tokens, highest) : 0;
      parts.push(s('rect', {
        class: `h${level} slot${level ? ' act' : ''}${day < from || day > to ? ' outside' : ''}`, x, y, width: size, height: size, rx: 3, on: level ? () => toggleDays(day, day) : null,
        'data-tip': level ? tips(longDay(day), pair(T.Tokens, short(t.tokens)), pair(T.Cost, cost(t)), pair(T.Turn.Other, number(t.turns))) : null,
      }));
    }
    $('calendar').replaceChildren(drawing(left + weeks * pitch, top + 7 * pitch, { class: 'calendar', 'aria-label': T.Activity }, parts));
  };

  // The footer ends with the last active days, one groove per day, like the
  // milled edge of a coin. Like the calendar, it follows the filters but the
  // period, as it always covers the same number of days. Under the pointer the
  // grooves swell, and a card tells of the day.
  const renderEdge = (() => {
    const DAYS = 120;
    const RADIUS = 64; // pixels on each side of the pointer that swell
    const row = $('edge');
    const card = h('div', { class: 'edge-card', 'aria-hidden': 'true' });
    document.body.append(card);
    const still = matchMedia('(prefers-reduced-motion: reduce)');
    let pointer = null; // from the left of the row
    let frame = 0;

    const grooves = () => [...row.children].filter(i => i.offsetWidth); // narrow screens hide some
    const distance = i => Math.abs(i.offsetLeft + i.offsetWidth / 2 - pointer);
    // Each groove covers a part of the way per frame, so the swell follows smoothly.
    const swell = () => {
      frame = 0;
      for (const i of grooves()) {
        const d = pointer === null ? RADIUS : distance(i);
        const target = d < RADIUS ? ((1 + Math.cos(Math.PI * d / RADIUS)) / 2) ** 1.4 : 0;
        let now = still.matches ? target : (i.swell || 0) + (target - (i.swell || 0)) * 0.26;
        if (Math.abs(target - now) < 0.004) now = target;
        else frame ||= requestAnimationFrame(swell);
        i.swell = now;
        i.style.setProperty('--swell', now.toFixed(3));
      }
    };

    // The card stands over its groove and glides on to the next one.
    const showCard = groove => {
      const t = sum(groove.turns);
      card.replaceChildren(h('div', { class: 'edge-day' }, longDay(groove.day)), ...(t.tokens ? [
        h('div', { class: 'edge-figures' }, h('b', {}, short(t.tokens)), h('span', {}, cost(t))),
        h('div', { class: 'edge-note' }, h('bdi', {}, cut(folder(ranked(groove.turns, turn => turn.session.project)[0].name), 24)), ` · ${count(t.turns, T.Turn)}`),
      ] : [h('div', { class: 'edge-note' }, `${number(0)} ${T.Tokens}`)]));
      const box = row.getBoundingClientRect();
      const center = box.left + groove.offsetLeft + groove.offsetWidth / 2;
      card.style.left = `${Math.max(8, Math.min(center - card.offsetWidth / 2, document.documentElement.clientWidth - card.offsetWidth - 8))}px`;
      const above = box.top - card.offsetHeight - 6;
      card.style.top = `${above >= 8 ? above : box.bottom + 6}px`;
      card.classList.add('shown');
    };

    // point swells the grooves around x, or lets them rest if it is null.
    const point = x => {
      pointer = x;
      row.querySelector('.on')?.classList.remove('on');
      const nearest = x === null ? undefined : grooves().sort((a, b) => distance(a) - distance(b))[0];
      if (nearest) {
        nearest.classList.add('on');
        showCard(nearest);
      } else card.classList.remove('shown');
      frame ||= requestAnimationFrame(swell);
    };
    const rest = () => { if (pointer !== null) point(null); };
    const aim = event => point(event.clientX - row.getBoundingClientRect().left);
    row.addEventListener('pointermove', aim);
    row.addEventListener('pointerdown', aim);
    row.addEventListener('pointerleave', rest);
    // After a scroll, the browser knows a frame later whether the pointer is still
    // on the row. A redraw of the page can scroll it too.
    const recheck = () => requestAnimationFrame(() => {
      if (pointer !== null) row.matches(':hover') ? point(pointer) : rest();
    });
    addEventListener('scroll', recheck, { passive: true });
    addEventListener('resize', rest);
    document.addEventListener('keydown', event => { if (event.key === 'Escape') rest(); });

    return () => {
      const turns = allTurns.filter(t => t.tokens > 0 && matches(t, { ...filters, from: '', to: '' }));
      const first = (turns.reduce((day, t) => Math.max(day, t.day), 0) || today) - DAYS + 1;
      const days = Array.from({ length: DAYS }, () => []);
      for (const t of turns) if (t.day >= first) days[t.day - first].push(t);
      const tokens = days.map(list => list.reduce((n, t) => n + t.tokens, 0));
      const highest = Math.max(1, ...tokens);
      // The grooves stay, so that a live update does not end the swell.
      if (!row.children.length) row.append(...days.map(() => h('i')));
      [...row.children].forEach((groove, i) => Object.assign(groove, { className: `h${heatLevel(tokens[i], highest)}`, day: first + i, turns: days[i] }));
      if (pointer !== null) recheck(); // once the rest of the page is drawn
    };
  })();

  const niceStep = v => {
    const power = 10 ** Math.floor(Math.log10(v));
    return [1, 2, 5, 10].map(f => f * power).find(step => v <= step * 1.000001);
  };

  // bars with rounded upper corners
  const barPath = (x, top, bottom, width, r) => {
    const f = v => v.toFixed(1);
    return `M${f(x)} ${f(bottom)}V${f(top + r)}q0 ${f(-r)} ${f(r)} ${f(-r)}h${f(width - 2 * r)}q${f(r)} 0 ${f(r)} ${f(r)}V${f(bottom)}z`;
  };

  // The chart covers the whole selected period, also where nothing was used.
  // Single days are shown by hour, and long periods by week.
  const buckets = (turns, active) => {
    const first = filters.from ? parseDay(filters.from) : active[0];
    const last = Math.max(filters.to ? parseDay(filters.to) : filters.from ? today : active[active.length - 1], first);
    const list = [];
    if (first === last && !turns.some(t => t.flags & UNDATED)) {
      for (let hour = 0; hour < 24; hour++) list.push({ day: first, end: first, name: `${two(hour)}:00–${two(hour + 1)}:00`, label: `${two(hour)}:00`, turns: [] });
      for (const turn of turns) list[Math.floor((turn.at - first * DAY) / 60)].turns.push(turn);
    } else {
      const span = last - first >= 120 ? 7 : 1;
      for (let day = first; day <= last; day += span) {
        const end = Math.min(day + span - 1, last);
        list.push({ day, end, name: span > 1 && end > day ? `${isoDay(day)} – ${isoDay(end)}` : isoDay(day), label: shortDay(day), turns: [] });
      }
      for (const turn of turns) list[Math.floor((turn.day - first) / span)]?.turns.push(turn);
    }
    return list.map(b => ({ ...sum(b.turns), ...b, n: b.turns.length }));
  };

  // Charts have the width of their container, so that texts keep their size.
  const widthOf = (id, least) => {
    const style = getComputedStyle($(id));
    return Math.max(least, $(id).clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight));
  };
  const plot = (id, attributes, width, height, ...children) => $(id).replaceChildren(drawing(width, height, { width, height, ...attributes }, ...children));
  const dayLabels = (list, x, y, width) => {
    const every = Math.ceil(list.length / Math.max(2, Math.floor(width / 80)));
    const room = width / list.length > 48; // for the centered last label
    return list.map((b, i) => (list.length - 1 - i) % every === 0 && (i < list.length - 1 || room
      ? label(x(i), y, b.label, { 'text-anchor': 'middle' }) : label(x(i) + width / list.length / 2, y, b.label, { 'text-anchor': 'end' })));
  };
  // rate draws the hit rate of each period as a line.
  const rate = (id, list, height) => {
    const width = widthOf(id, 260);
    const [left, right, top, bottom] = [44, width - 12, 12, height - 28];
    const slot = (right - left) / list.length;
    const y = v => bottom - v / 100 * (bottom - top);
    const points = list.map((b, i) => ({ ...b, x: left + slot * (i + 0.5) })).filter(b => b.context > 0);
    const line = `M${points.map(b => `${b.x.toFixed(1)} ${y(b.hit).toFixed(1)}`).join('L')}`;
    plot(id, { 'aria-label': T.CacheTrend }, width, height,
      [0, 25, 50, 75, 100].map(v => [s('path', { class: 'gridline', d: `M${left} ${y(v)}H${right}` }), label(left - 8, y(v) + 4, isolate(F.PercentLeading ? `%${v}` : `${v}%`), { 'text-anchor': 'end' })]),
      points.length > 1 && [s('path', { class: 'area', d: `${line}V${bottom}H${points[0].x.toFixed(1)}Z` }), s('path', { class: 'line', d: line })],
      points.map(b => s('g', {
        class: 'slot', 'data-tip': tips(isolate(b.name), pair(T.CacheHit, percent(b.hit)), pair(b.saved < 0 ? T.CacheSurcharge : T.CacheSaved, saved(b)), pair(T.CacheMisses, number(b.misses))),
      }, s('rect', { class: 'hover', x: b.x - slot / 2, y: top, width: slot, height: bottom - top }), s('circle', { class: points.length < 32 ? 'point shown' : 'point', cx: b.x, cy: y(b.hit), r: 4 }))),
      dayLabels(list, i => left + slot * (i + 0.5), height - 8, right - left));
  };

  const renderUsage = (list, modelSeries) => {
    const metric = METRICS[view.metric];
    const single = view.metric === 'saved' || view.metric === 'hit';
    const byProvider = view.stack === 'provider' && data.Providers.length > 1;
    const names = byProvider ? data.Providers.map(p => p.Name) : [...modelSeries.keys()];
    const seriesOf = single ? () => 0 : byProvider ? t => Math.min(names.indexOf(t.session.provider), COLORS - 1) : t => modelSeries.get(t.model) ?? COLORS - 1;
    if ($('stack')) $('stack').hidden = single;
    const height = 280;
    $('usage-title').textContent = { tokens: T.Tokens, cost: T.APICost, saved: $('saved-label').textContent, hit: T.CacheHit, turns: T.Turn.Other }[view.metric];
    // The period before lies behind the bars, if it has days as well.
    const old = view.metric === 'hit' || list.some(b => b.name.includes(':')) ? null : before();
    const span = list[0].end - list[0].day + 1;
    const ghosts = list.map(() => []);
    for (const t of old ? old.list : []) ghosts[Math.floor((t.day + old.length - list[0].day) / span)]?.push(t);
    if (view.metric === 'hit') {
      rate('usage', list, height);
    } else {
      const total = turns => Math.abs(amount(view.metric, turns));
      const width = widthOf('usage', 260);
      const [left, right, top, bottom] = [56, width, 12, height - 28];
      const values = list.map(b => total(b.turns));
      const highest = Math.max(...values, ...ghosts.map(total));
      const step = highest > 0 ? Math.max(metric.least, niceStep(highest / 3)) : 1;
      const limit = step * Math.max(1, Math.ceil(highest / step - 1e-9));
      const y = v => bottom - v / limit * (bottom - top);
      const slot = (right - left) / list.length;
      const bar = Math.min(36, Math.max(1, slot * 0.62));
      const wide = Math.min(48, slot * 0.86);
      const parts = [];
      for (let i = 0; i <= Math.round(limit / step); i++) {
        const v = Number((i * step).toPrecision(12));
        parts.push(s('path', { class: 'gridline', d: `M${left} ${y(v).toFixed(1)}H${right}` }), label(left - 10, y(v) + 4, metric.tick(v), { 'text-anchor': 'end' }));
      }
      list.forEach((b, i) => {
        const x = left + slot * i;
        const center = x + slot / 2;
        const stacked = group(b.turns, seriesOf);
        const used = [...stacked.keys()].filter(k => total(stacked.get(k)) > 0).sort();
        const previous = total(ghosts[i]);
        const segments = [previous > 0 && s('path', { class: 'ghost', d: barPath(center - wide / 2, Math.min(y(previous), bottom - 2), bottom, wide, Math.min(4, wide / 2, bottom - y(previous))) }),
          !used.length && !previous && s('rect', { class: 'stub', x: center - bar / 2, y: bottom - 2, width: bar, height: 2 })];
        let [sofar, base] = [0, bottom];
        for (const series of used) {
          sofar += total(stacked.get(series));
          const edge = Math.min(y(sofar), base - 1); // keep small values visible
          const radius = series === used[used.length - 1] ? Math.min(5, bar / 2, base - edge) : 0;
          segments.push(s('path', { class: single && b.saved < 0 ? 's1' : `s${series}`, d: barPath(center - bar / 2, edge, base, bar, radius) }));
          base = bar > 6 ? edge - 2 : edge;
        }
        const details = !single && names.length > 1 ? names.map(name => {
          const part = b.turns.filter(t => (byProvider ? t.session.provider : t.model) === name);
          const series = byProvider ? Math.min(names.indexOf(name), COLORS - 1) : modelSeries.get(name);
          return total(part) > 0 && pair(isolate(byProvider ? providerTitle[name] : name), metric.text(sum(part)), `s${series}`);
        }).filter(Boolean).slice(0, 6) : [];
        const narrows = b.tokens && list.length > 1 && !b.name.includes(':');
        parts.push(s('g', {
          class: narrows ? 'slot day act' : 'slot day', on: narrows ? () => toggleDays(b.day, b.end) : null,
          'data-tip': b.tokens || previous ? tips(isolate(b.name), pair(T.Tokens, short(b.tokens)), pair(T.Cost, cost(b)), pair(T.Turn.Other, number(b.n)), pair(T.CacheHit, percent(b.hit)), ...details,
            previous && pair(isolate(isoDay(b.day - old.length)), metric.text(sum(ghosts[i])), 'ghost')) : null,
        }, s('rect', { class: 'hover', x, y: top, width: slot, height: bottom - top }), segments));
      });
      parts.push(dayLabels(list, i => left + slot * (i + 0.5), height - 8, right - left));
      plot('usage', { 'aria-label': T.DailyUsage }, width, height, parts);
    }

    const present = single ? [] : names.filter(name => list.some(b => b.turns.some(t => t.tokens > 0 && (byProvider ? t.session.provider : t.model) === name)));
    const seriesName = name => byProvider ? Math.min(names.indexOf(name), COLORS - 1) : modelSeries.get(name);
    const legend = present.filter(name => seriesName(name) < COLORS - 1 || byProvider).map(name => [seriesName(name), byProvider ? providerTitle[name] : name]);
    const others = byProvider ? [] : present.filter(name => seriesName(name) === COLORS - 1);
    $('usage-legend').replaceChildren(...legend.flatMap(([series, name]) => [h('span', {}, h('i', { class: `s${series}` }), bdi(name))]),
      ...(others.length ? [h('span', { 'data-tip': others.length > 1 ? tips(...others.map(isolate)) : null }, h('i', { class: `s${COLORS - 1}` }), others.length > 1 ? $('usage-legend').dataset.others : bdi(others[0]))] : []),
      ...(old ? [h('span', {}, h('i', { class: 'ghost' }), rangeName(list[0].day - old.length, list[0].day - 1))] : []));

    if (!$('usage-table').hidden) {
      $('usage-table').replaceChildren(h('table', {},
        h('thead', {}, h('tr', {}, h('th', {}, T.Date), [T.Turn.Other, T.CacheHit, T.Tokens, T.Cost].map(name => h('th', { class: 'num' }, name)))),
        h('tbody', {}, list.filter(b => b.tokens).reverse().map(b => h('tr', {}, h('td', { class: 'mono' }, isolate(b.name)),
          [number(b.n), percent(b.hit), short(b.tokens)].map(v => h('td', { class: 'num' }, v)), h('td', { class: 'num amber' }, cost(b)))))));
    }
  };

  const renderRankings = (turns, t, modelSeries, periods) => {
    // Shares of a hit rate make no sense, so its rankings are by tokens.
    const metric = view.metric === 'hit' ? 'tokens' : view.metric;
    const all = Math.abs(amount(metric, turns)) || 1;
    const list = (id, of, row) => ranking(id, ranked(turns, of).filter(g => g.tokens > 0).map(g => ({ ...g, amount: Math.abs(amount(metric, g.list)) }))
      .sort((a, b) => b.amount - a.amount).map(g => ({
        value: METRICS[view.metric].text(g), amount: g.amount, share: percent(g.amount / all * 100),
        tip: tips(isolate(g.name), pair(T.Tokens, short(g.tokens)), pair(T.Cost, cost(g)), pair(T.CacheHit, percent(g.hit)), pair(T.Turn.Other, number(g.turns))), ...row(g),
      })));
    // Each project has its own small timeline, of at most 30 bars.
    const size = Math.ceil(periods.length / 30);
    const strips = new Map();
    periods.forEach((b, i) => {
      for (const turn of b.turns) {
        const { project } = turn.session;
        if (!strips.has(project)) strips.set(project, new Array(Math.ceil(periods.length / size)).fill(0));
        strips.get(project)[Math.floor(i / size)] += METRICS[metric].of(turn);
      }
    });
    const strip = values => {
      const highest = Math.max(Number.MIN_VALUE, ...values.map(Math.abs));
      return h('span', { class: 'strip', 'aria-hidden': 'true' }, values.map(v => { const e = h('i', { class: v && 's0' }); e.style.height = `${Math.abs(v) / highest * 100}%`; return e; }));
    };
    list('projects', x => x.session.project, g => ({ name: folder(g.name), full: g.name, strip: strip(strips.get(g.name) || []), pressed: filters.project === g.name, on: () => toggle('project', g.name) }));
    const bySource = view.stack === 'provider' && data.Providers.length > 1;
    const source = name => `s${Math.min(data.Providers.findIndex(p => p.Name === name), COLORS - 1)}`;
    const [of, key, dot] = bySource ? [x => x.session.provider, 'provider', source] : [x => x.model, 'model', name => `s${modelSeries.get(name)}`];
    $('share-title').textContent = $('share-title').dataset[bySource ? 'sources' : 'models'];
    list('models', of, g => ({ name: bySource ? providerTitle[g.name] : g.name, full: g.name, plain: true, dot: dot(g.name), pressed: filters[key] === g.name, on: () => toggle(key, g.name) }));
    $('model-share').replaceChildren(...ranked(turns, of).map(g => ({ ...g, amount: Math.abs(amount(metric, g.list)) })).filter(g => g.amount > 0)
      .sort((a, b) => b.amount - a.amount).map(g => h('i', { class: dot(g.name), grow: g.amount / all })));
    const tools = countTools(turns);
    const calls = tools.reduce((n, tool) => n + tool[1], 0);
    ranking('tools', tools.map(([name, n]) => ({ name, value: number(n), share: percent(n / calls * 100), amount: n })));
  };

  /* ---------- Activity, cache, and context ---------- */

  const renderTrend = (turns, projects, last) => {
    const [days, size, pitch] = [30, 24, 30];
    const start = last - days + 1;
    const rows = ranked(turns.filter(t => t.day >= start), t => t.session.project).filter(p => p.tokens > 0).slice(0, 8);
    const cells = rows.map(p => new Map([...group(p.list, t => t.day)].map(([day, list]) => [day, sum(list)])));
    const highest = Math.max(...cells.flatMap(row => [...row.values()].map(t => t.tokens)));
    const left = 20 + Math.ceil(6.7 * Math.max(...rows.map(p => [...cut(folder(p.name), 24)].length)));
    const height = rows.length * pitch + 24;
    const parts = rows.flatMap((p, row) => [
      label(left - 12, row * pitch + 16, cut(folder(p.name), 24), { 'text-anchor': 'end' }),
      ...Array.from({ length: days }, (_, i) => {
        const t = cells[row].get(start + i);
        return s('rect', {
          class: `h${t ? heatLevel(t.tokens, highest) : 0} slot${t ? ' act' : ''}`, x: left + i * pitch, y: row * pitch, width: size, height: size, rx: 4,
          on: t ? () => toggleDays(start + i, start + i) : null,
          'data-tip': t && t.tokens ? tips(isolate(folder(p.name)), longDay(start + i), pair(T.Tokens, short(t.tokens)), pair(T.Cost, cost(t))) : null,
        });
      }),
    ]);
    for (let i = days - 1; i >= 0; i -= 7) parts.push(label(left + i * pitch + size / 2, height - 6, isoDay(start + i).slice(5), { 'text-anchor': 'middle' }));
    $('trend').replaceChildren(drawing(left + days * pitch, height, { 'aria-label': T.ProjectTrend }, parts));
  };

  const renderHours = turns => {
    const [left, pitch, row, size] = [Math.max(56, 16 + Math.ceil(6.7 * weekdayLength)), 43, 28, 24];
    const cells = group(turns.filter(t => !(t.flags & UNDATED)), t => weekday(t.day) * 24 + Math.floor((t.at - t.day * DAY) / 60));
    const highest = Math.max(1, ...[...cells.values()].map(list => list.length));
    const parts = [];
    for (let day = 0; day < 7; day++) {
      parts.push(label(left - 12, day * row + 16, F.Weekdays[(day + 1) % 7], { 'text-anchor': 'end' }));
      for (let hour = 0; hour < 24; hour++) {
        const t = sum(cells.get(day * 24 + hour) || []);
        parts.push(s('rect', {
          class: `h${heatLevel(t.turns, highest)}${t.turns ? ' slot' : ''}`, x: left + hour * pitch, y: day * row, width: pitch - 4, height: size, rx: 4,
          'data-tip': t.turns ? tips(`${F.Weekdays[(day + 1) % 7]} ${isolate(`${two(hour)}:00–${two(hour + 1)}:00`)}`, count(t.turns, T.Turn), pair(T.Tokens, short(t.tokens)), pair(T.Cost, cost(t))) : null,
        }));
      }
    }
    for (let hour = 0; hour < 24; hour += 2) parts.push(label(left + hour * pitch + (pitch - 4) / 2, 7 * row + 14, `${two(hour)}:00`, { 'text-anchor': 'middle' }));
    $('hours').replaceChildren(drawing(left + 24 * pitch, 7 * row + 20, { 'aria-label': T.HourlyActivity }, parts));
  };

  const renderMix = t => {
    const rows = [[T.CacheRead, t.read, 's0'], [T.CacheWrite, t.write, 's1'], [T.Input, t.input, 's2'], [T.Output, t.output, 's3']];
    $('mix').replaceChildren(
      h('div', { class: 'mix', 'aria-hidden': 'true' }, rows.filter(r => r[1] > 0).map(([, n, style]) => h('i', { class: style, grow: n / t.tokens }))),
      h('div', { class: 'mix-list' }, rows.map(([name, n, style]) => h('div', {},
        h('i', { class: style }), h('span', {}, name), h('b', {}, short(n)), h('small', {}, percent(n / Math.max(1, t.tokens) * 100))))));
  };

  const renderContext = (turns, t) => {
    $('context-stats').replaceChildren(...stats([
      [isolate('150k+'), number(t.over150), t.over150 ? 'amber' : ''], [isolate('200k+'), number(t.over200), t.over200 ? 'amber' : ''],
      [T.Compactions, number(t.compactions + extraCompactions(turns))], [T.CacheMisses, number(t.misses)],
    ]));
    const bins = [
      [0, '<50k', 'dim'], [50000, '50–100k', 'dim'], [100000, '100–150k', 's0'], [K150, '150–200k', 's1'], [K200, '200–300k', 's1'], [K300, '300k+', 'danger'],
    ].map(([from, name, style], i, all) => ({ name, style, n: turns.filter(x => x.tokens > 0 && x.context >= from && (i === all.length - 1 || x.context < all[i + 1][0])).length }));
    const highest = Math.max(1, ...bins.map(b => b.n));
    const [width, height] = [widthOf('context-sizes', 300), 240];
    const [slot, bottom] = [width / bins.length, height - 28];
    plot('context-sizes', { 'aria-label': T.ContextSizes }, width, height,
      s('path', { class: 'gridline', d: `M0 ${bottom}H${width}` }),
      bins.map((b, i) => {
        const [x, top] = [slot * (i + 0.5), bottom - b.n / highest * (bottom - 30)];
        const bar = Math.min(64, slot * 0.7);
        return s('g', { class: 'slot', 'data-tip': tips(isolate(b.name), count(b.n, T.Turn), percent(b.n / Math.max(1, t.turns) * 100)) },
          s('rect', { class: 'hover', x: x - slot / 2, y: 10, width: slot, height: bottom - 10 }),
          b.n > 0 && s('path', { class: b.style, d: barPath(x - bar / 2, Math.min(top, bottom - 1), bottom, bar, Math.min(3, Math.max(0, bottom - top))) }),
          s('text', { class: 'value', x, y: Math.min(top, bottom - 1) - 6, 'text-anchor': 'middle' }, number(b.n)),
          label(x, height - 8, isolate(b.name), { 'text-anchor': 'middle' }));
      }));
    ranking('contexts', [...rows].sort((a, b) => b.peak - a.peak).slice(0, 8).map(x => ({
      name: `${folder(x.project)} · ${x.id.slice(0, 8)}`, full: `${x.project} · ${x.id}`, value: short(x.peak), share: cost(x), amount: x.peak,
      dot: x.peak >= K300 ? 'danger' : x.peak >= K150 ? 's1' : 's0', on: () => openSession(x.session),
    })), 8);
  };

  const turnTable = (turns, linked) => h('table', { class: 'turns' },
    h('thead', {}, h('tr', {}, h('th', {}, T.Turn.One), h('th', {}, T.Date), linked && h('th', {}, T.Project), h('th', {}, T.Model),
      [T.Context, T.Output, T.CacheWrite, T.CacheRead, T.Cost].map(name => h('th', { class: 'num' }, name)))),
    h('tbody', {}, turns.map(t => h('tr', {},
      h('td', { class: 'mono' }, isolate(`#${number(t.number)}`), t.flags & MISSED_CACHE ? h('span', { class: 'miss', role: 'img', 'data-tip': T.CacheMisses, 'aria-label': T.CacheMisses }) : null),
      h('td', { class: 'mono' }, t.flags & UNDATED ? '-' : dateTime(t.at)),
      linked && h('td', {}, h('button', { type: 'button', class: 'link', 'data-key': `${t.session.id}#${t.number}`, 'data-tip': tips(isolate(t.session.project), isolate(t.session.id)), on: () => openSession(t.session) }, bdi(cut(folder(t.session.project), 24)))),
      h('td', { class: 'mono' }, bdi(t.model)),
      [t.context, t.output, t.write, t.read].map(n => h('td', { class: 'num' }, short(n))),
      h('td', { class: 'num amber' }, cost({ cost: t.cost, partial: t.unpriced }))))));
  const costliest = (turns, n) => turns.filter(t => t.cost > 0).sort((a, b) => b.cost - a.cost || a.at - b.at).slice(0, n);

  /* ---------- Sessions ---------- */

  const columns = [
    { key: 'project', name: T.Project, cell: x => h('td', {}, h('button', { type: 'button', class: 'link', 'data-key': x.id, 'data-tip': tips(isolate(x.project), isolate(x.id)) }, bdi(cut(folder(x.project), 32))), h('span', { class: 'id' }, bdi(x.id.slice(0, 8)))) },
    { key: 'last', name: T.Date, cell: x => h('td', { class: 'mono muted' }, dateTime(x.last)) },
    data.Providers.length > 1 && { key: 'provider', name: T.Source, cell: x => h('td', { class: 'optional' }, h('span', { class: 'tag' }, providerTitle[x.provider])), optional: true },
    { key: 'model', name: T.Model, cell: x => h('td', { class: 'mono muted optional' }, bdi(x.model)), optional: true },
    { key: 'turns', name: T.Turn.Other, text: x => number(x.turns), optional: true },
    { key: 'peak', name: T.PeakContext, text: x => short(x.peak), optional: true, style: x => x.peak >= K300 ? 'bad' : x.peak >= K150 ? 'amber' : '' },
    { key: 'hit', name: T.CacheHit, text: x => percent(x.hit), optional: true },
    { key: 'tokens', name: T.Tokens, text: x => short(x.tokens) },
    { key: 'cost', name: T.Cost, text: x => cost(x), style: () => 'amber' },
  ].filter(Boolean);
  const sessionTable = (list, sortable) => h('table', { class: 'openable' },
    h('thead', {}, h('tr', {}, columns.map(c => h('th', {
      class: `${c.text ? 'num' : ''} ${c.optional ? 'optional' : ''}`, 'aria-sort': sortable && c.key === view.sort ? (view.ascending ? 'ascending' : 'descending') : null,
    }, sortable ? h('button', {
      type: 'button', on: () => {
        view.ascending = c.key === view.sort ? !view.ascending : ['provider', 'project', 'model'].includes(c.key);
        view.sort = c.key;
        renderSessions();
        $('session-list').querySelector('[aria-sort] button').focus();
      },
    }, c.name) : c.name)))),
    h('tbody', {}, list.map(x => {
      const row = h('tr', { 'data-session': x.index }, columns.map(c => c.cell ? c.cell(x) : h('td', { class: `num ${c.optional ? 'optional' : ''} ${c.style ? c.style(x) : ''}` }, c.text(x))));
      // The whole row reacts, unless the click ends a selection of its text.
      row.addEventListener('click', () => { if (getSelection().isCollapsed) openSession(x.session); });
      return row;
    })));
  const contextChart = turns => {
    const width = Math.max(300, $('drawer-body').clientWidth - 48);
    const [height, left, right, top, bottom] = [190, 60, width - 8, 14, 164];
    const highest = Math.max(1, ...turns.map(t => t.context));
    const step = Math.max(1, niceStep(highest / 3));
    const limit = step * Math.ceil(highest / step - 1e-9);
    const y = v => bottom - v / limit * (bottom - top);
    const x = i => turns.length < 2 ? (left + right) / 2 : left + i / (turns.length - 1) * (right - left);
    const line = `M${turns.map((t, i) => `${x(i).toFixed(1)} ${y(t.context).toFixed(1)}`).join('L')}`;
    const parts = Array.from({ length: Math.round(limit / step) + 1 }, (_, i) => i * step).flatMap(v => [
      s('path', { class: 'gridline', d: `M${left} ${y(v)}H${right}` }), label(left - 8, y(v) + 4, tick(v), { 'text-anchor': 'end' }),
    ]);
    for (const [value, style] of [[K150, 'limit'], [K300, 'limit high']]) {
      if (highest >= value) parts.push(s('path', { class: style, d: `M${left} ${y(value)}H${right}` }));
    }
    parts.push(s('path', { class: 'area', d: `${line}V${bottom}H${x(0).toFixed(1)}Z` }), s('path', { class: 'line', d: line }));
    turns.forEach((t, i) => {
      if (t.flags & AFTER_COMPACTION) parts.push(s('path', { class: 'compaction', d: `M${x(i).toFixed(1)} ${top}V${bottom}` }));
      if (t.flags & MISSED_CACHE) parts.push(s('rect', { class: 'missed', x: x(i) - 4, y: y(t.context) - 4, width: 8, height: 8, rx: 2 }));
    });
    const point = s('circle', { class: 'point shown', r: 4, cx: -10, cy: -10 });
    const target = s('rect', { class: 'hover slot', x: left, y: top, width: right - left, height: bottom - top, 'data-tip': ' ' });
    target.addEventListener('pointermove', event => {
      const box = target.getBoundingClientRect();
      const i = Math.max(0, Math.min(turns.length - 1, Math.round((event.clientX - box.left) / box.width * (turns.length - 1))));
      const t = turns[i];
      point.setAttribute('cx', x(i));
      point.setAttribute('cy', y(t.context));
      target.dataset.tip = tips(`${isolate(`#${number(t.number)}`)} · ${dateTime(t.at)}`, isolate(t.model), pair(T.Context, short(t.context)), pair(T.Cost, cost({ cost: t.cost, partial: t.unpriced })),
        t.flags & MISSED_CACHE && T.CacheMisses, t.flags & AFTER_COMPACTION && T.Compactions);
    });
    parts.push(label(left, 184, isolate(`#${number(turns[0].number)}`)), label(right, 184, isolate(`#${number(turns[turns.length - 1].number)}`), { 'text-anchor': 'end' }));
    return drawing(width, height, { width, height, 'aria-label': T.ContextHistory }, parts, point, target);
  };

  let rows = []; // sessions that match the filters
  const rowIndex = session => session.key ?? sessions.indexOf(session); // stable in a live report
  const visibleRows = () => {
    const query = view.query.trim().toLowerCase();
    const sign = view.ascending ? 1 : -1;
    const compare = (a, b) => typeof a === 'number' ? a - b : a.localeCompare(b);
    const of = x => view.sort === 'project' ? folder(x.project) : x[view.sort];
    return rows.filter(x => `${x.project} ${x.id} ${x.model} ${providerTitle[x.provider]}`.toLowerCase().includes(query))
      .sort((a, b) => sign * compare(of(a), of(b)) || compare(b.last, a.last) || compare(a.id, b.id));
  };
  const renderSessions = () => {
    const visible = visibleRows();
    $('session-list').replaceChildren(visible.length ? sessionTable(visible.slice(0, view.limit), true) : h('p', { class: 'empty' }, T.NoMatches));
    $('session-count').textContent = number(visible.length);
    $('more').hidden = visible.length <= view.limit;
  };

  // The drawer shows one session and steps through the list in its order.
  const drawer = $('drawer');
  const openSession = session => {
    view.session = session;
    if (!drawer.open) drawer.showModal();
    renderDrawer();
    $('drawer-body').scrollTop = 0;
  };
  const neighbor = step => { const list = visibleRows(); return list[list.findIndex(x => x.session === view.session) + step]; };
  const step = by => { const x = neighbor(by); if (x) openSession(x.session); };
  let drawn = null;
  const renderDrawer = () => {
    if (!drawer.open) return;
    const list = visibleRows();
    const x = rows.find(row => row.session === view.session);
    if (!x) { drawer.close(); return; }
    const at = list.indexOf(x);
    $('drawer-position').textContent = at < 0 ? '' : isolate(`${number(at + 1)} / ${number(list.length)}`);
    for (const [id, by] of [['drawer-previous', -1], ['drawer-next', 1]]) {
      const other = at < 0 ? null : list[at + by];
      $(id).disabled = !other;
      $(id).setAttribute('aria-label', other ? `${folder(other.project)} ${other.id.slice(0, 8)}` : by < 0 ? '←' : '→');
    }
    // Updates of other sessions leave the page alone.
    const state = `${x.index} ${x.list.length} ${x.tokens} ${filters.from} ${filters.to} ${filters.model}`;
    if (state === drawn && $('drawer-body').firstChild) return;
    drawn = state;
    const missed = x.list.filter(t => t.flags & MISSED_CACHE);
    const tools = countTools(x.list);
    const top = costliest([...x.list], 5);
    const models = ranked(x.list, t => t.model).filter(m => m.tokens > 0);
    const pairs = entries => h('p', { class: 'pairs' }, entries.map(([name, value]) => h('span', {}, bdi(name), h('span', { class: 'mono' }, value))));
    const { scrollTop } = $('drawer-body');
    $('drawer-body').replaceChildren(
      h('h2', { id: 'drawer-title' }, bdi(folder(x.project))),
      h('p', { class: 'where' }, bdi(x.project)),
      h('p', { class: 'where' }, h('span', { class: 'tag' }, providerTitle[x.provider]), ' ', h('span', { class: 'mono' }, dateTime(x.last)), ' · ', h('bdi', { class: 'mono' }, x.id)),
      h('dl', { class: 'stats' }, stats([
        [T.Cost, cost(x), 'amber'], [T.Tokens, short(x.tokens)], [T.CacheHit, percent(x.hit)], [T.Turn.Other, number(x.turns)],
        [T.PeakContext, short(x.peak)], [T.Output, short(x.output)], [T.CacheMisses, number(x.misses)], [T.Compactions, number(x.compactions)],
      ])),
      h('h3', {}, T.ContextHistory), contextChart(x.list),
      h('h3', {}, T.Models), pairs(models.map(m => [m.name, `${short(m.tokens)} · ${cost(m)}`])),
      ...(tools.length ? [h('h3', {}, T.Tools), pairs(tools.slice(0, 16).map(([name, n]) => [name, number(n)]))] : []),
      ...(top.length ? [h('h3', {}, T.CostliestTurns), h('div', { class: 'table' }, turnTable(top))] : []),
      ...(missed.length ? [h('h3', {}, T.CacheMisses, h('span', { class: 'miss', 'aria-hidden': 'true' })), h('div', { class: 'table' }, turnTable(missed))] : []));
    $('drawer-body').scrollTop = scrollTop;
  };

  // countTools includes calls that the log does not link to a turn, unless the
  // filters select single turns.
  const countTools = turns => {
    const counts = new Map();
    const add = (tool, n) => counts.set(tool, (counts.get(tool) || 0) + n);
    for (const t of turns) for (const tool of t.tools) add(tool, 1);
    if (whole()) {
      for (const session of new Set(turns.map(t => t.session))) {
        for (let i = 0; i < session.tools.length; i += 2) add(session.tools[i], session.tools[i + 1]);
      }
    }
    return [...counts].sort((a, b) => b[1] - a[1] || (a[0] < b[0] ? -1 : 1));
  };

  const renderBadges = () => {
    const earned = badges[filters.provider] || [];
    for (const item of document.querySelectorAll('[data-badge]')) item.classList.toggle('earned', earned.includes(item.dataset.badge));
    $('no-badges').hidden = earned.length > 0;
  };

  /* ---------- Page ---------- */

  let shown = []; // the turns on the page and their sum
  const render = () => {
    const turns = allTurns.filter(t => matches(t, filters));
    const t = sum(turns);
    shown = [turns, t];
    renderControls();
    renderEdge();
    $('no-matches').hidden = t.tokens > 0;
    for (const id of ['overview', 'sessions-view', 'activity-view', 'cache-view']) $(id).hidden = !t.tokens || id.replace('-view', '') !== view.name;
    if (!t.tokens) { drawer.close(); return; }

    const active = [...new Set(turns.filter(turn => turn.tokens > 0).map(turn => turn.day))].sort((a, b) => a - b);
    rows = [...group(turns, turn => turn.session)].map(([session, list]) => {
      const total = sum(list);
      return {
        ...total, session, list, index: rowIndex(session), id: session.id, provider: session.provider, project: session.project, model: ranked(list, turn => turn.model)[0].name,
        compactions: total.compactions + extraCompactions(list), last: whole() ? session.last : total.last,
      };
    }).filter(x => x.tokens > 0);

    // Only the open view is drawn.
    chartStart.clear();
    const tone = view.metric === 'cost' || view.metric === 'saved' && t.saved < 0 ? 'amber' : 'mint';
    if (view.name === 'overview') document.documentElement.dataset.tone = tone; else delete document.documentElement.dataset.tone;
    if (view.name === 'overview') {
      // Models keep their colors while the period or project changes.
      const scope = allTurns.filter(turn => matches(turn, { ...none, provider: filters.provider }));
      const modelSeries = new Map(ranked(scope, turn => turn.model).filter(m => m.tokens > 0).map((m, i) => [m.name, Math.min(i, COLORS - 1)]));
      renderHeadline(turns, t);
      const periods = buckets(turns, active);
      renderUsage(periods, modelSeries);
      renderHighlights(turns, t);
      renderRankings(turns, t, modelSeries, periods);
      $('latest').replaceChildren(...[...rows].sort((a, b) => b.last - a.last).slice(0, 6).map(x => h('li', { 'data-session': x.index },
        h('button', { type: 'button', 'data-key': x.id, 'data-tip': tips(isolate(x.project), isolate(x.id)), on: () => openSession(x.session) },
          h('b', {}, bdi(folder(x.project))), h('span', { class: 'value' }, cost(x)),
          h('small', {}, isolate(`${shortDay(dayOf(x.last))} ${clock(x.last)}`), ' · ', bdi(x.model)), h('small', {}, short(x.tokens))))));
    } else if (view.name === 'sessions') {
      renderSessions();
      const top = costliest([...turns], 10);
      $('turns').replaceChildren(top.length ? turnTable(top, true) : h('p', { class: 'empty' }, '-'));
    } else if (view.name === 'activity') {
      renderActivity(turns, active);
      renderTrend(turns, ranked(turns, turn => turn.session.project), active[active.length - 1]);
      renderHours(turns);
      renderBadges();
    } else {
      renderMix(t);
      renderComparison();
      rate('cache-trend', buckets(turns, active), 240);
      renderContext(turns, t);
    }
    renderDrawer();
    // Charts wider than the screen start with the most recent days. The others
    // start with their axis, which right-to-left pages would scroll away.
    for (const svg of document.querySelectorAll('.view:not([hidden]) .scroll > svg')) {
      const chart = svg.parentElement;
      if (chart.classList.contains('recent')) chart.scrollLeft = chart.scrollWidth;
      else if (F.RTL) chart.scrollLeft = -chart.scrollWidth;
      chartStart.set(chart, chart.scrollLeft);
    }
  };
  const chartStart = new Map(); // scroll position of each chart after drawing

  // redraw renders new data in place: what the reader scrolled stays where it
  // is, and the focus returns to the same control. Filters follow the data:
  // periods up to today move on with the day, and missing projects are dropped.
  let drawnDay = today;
  const redraw = () => {
    const days = [...document.querySelectorAll('#controls [data-days]')].map(b => Number(b.dataset.days));
    const period = !filters.to && days.find(n => n && filters.from === isoDay(drawnDay - n + 1));
    if (period) filters.from = isoDay(today - period + 1);
    drawnDay = today;
    const old = JSON.stringify(filters);
    dropMissing();
    if (period || JSON.stringify(filters) !== old) writeHash();

    const moved = [...chartStart].filter(([chart, start]) => chart.scrollLeft !== start).map(([chart]) => [chart, chart.scrollLeft]);
    const focused = document.activeElement;
    const area = focused.parentElement?.closest('[id]')?.id;
    const controlsOf = id => [...$(id)?.querySelectorAll('button, a, input') || []];
    const position = area ? controlsOf(area).indexOf(focused) : -1;
    const { key } = focused.dataset; // of controls in lists whose order changes
    render();
    for (const [chart, left] of moved) chart.scrollLeft = left;
    if (position >= 0 && !focused.isConnected) {
      const list = controlsOf(area);
      (key === undefined ? list[position] : list.find(c => c.dataset.key === key))?.focus({ preventScroll: true });
    }
    $('partial').hidden = !allTurns.some(t => t.unpriced);
  };

  /* ---------- Live updates ---------- */

  // follow asks the server for changes while the switch is on and the page is
  // visible. The server does nothing in between.
  const follow = () => {
    const button = $('live');
    const OTHER_RUN = 409; // burnmint was started again on the same port
    let [version, cardsVersion] = [data.Version, data.Version];
    let [on, busy, timer] = [true, false, 0];
    let [received, receivedAt] = [now, Date.now()];

    const show = lost => {
      button.setAttribute('aria-pressed', String(on));
      button.classList.toggle('lost', on && lost);
      const text = on && lost ? T.Disconnected : T.Live;
      const caption = button.querySelector('[role="status"]');
      if (caption.textContent !== text) caption.textContent = text;
      $('generated').textContent = T.UpdatedFormat.replace('%s', dateTime(now));
    };
    const schedule = () => {
      clearTimeout(timer);
      if (on && !document.hidden) timer = setTimeout(poll, data.Interval);
    };
    const poll = async () => {
      clearTimeout(timer);
      if (busy || !on || document.hidden) return;
      // Redrawing would replace the options of an open menu.
      const choosing = () => document.querySelector('.popover:popover-open');
      if (choosing()) { schedule(); return; }
      busy = true;
      let changes = null, lost = false, stale = false;
      try {
        const response = await fetch(`data?run=${data.Run}&since=${version}`);
        stale = response.status === OTHER_RUN;
        if (!response.ok && !stale) throw new Error(response.statusText);
        if (response.status === 200) changes = await response.json();
      } catch { lost = true; }
      busy = false;
      schedule();
      if (!on || choosing()) return; // the next request gets the same changes
      if (stale) { location.reload(); return; }
      if (changes) {
        // The page has parts that exist only for certain sources.
        const names = list => (list || []).map(p => p.Name).join();
        if (changes.Providers && names(changes.Providers) !== names(data.Providers)) { location.reload(); return; }
        version = changes.Version;
        load(changes);
        [received, receivedAt] = [now, Date.now()];
        redraw();
      } else if (!lost) {
        // Time passes without new usage as well.
        const before = [now, today];
        now = received + Math.floor((Date.now() - receivedAt) / 60000);
        today = dayOf(now);
        if (today !== before[1]) redraw(); else if (now !== before[0]) renderHeadline(...shown);
      }
      show(lost);
    };
    button.addEventListener('click', () => { on = !on; show(false); if (on) poll(); else clearTimeout(timer); });
    document.addEventListener('visibilitychange', () => { if (document.hidden) clearTimeout(timer); else poll(); });
    // The cards are large, so they are updated only when they are opened.
    $('share').addEventListener('click', async () => {
      if (cardsVersion === version) return;
      try {
        const response = await fetch(`cards?run=${data.Run}`);
        if (response.status === OTHER_RUN) { location.reload(); return; }
        if (!response.ok) return;
        const cards = await response.json();
        const images = [...document.querySelectorAll('#cards img')];
        if (cards.Images.length !== images.length) { location.reload(); return; } // other sources
        images.forEach((image, i) => { [image.src, image.alt] = [cards.Images[i], cards.Titles[i]]; });
        document.querySelectorAll('.dots button').forEach((dot, i) => dot.setAttribute('aria-label', cards.Titles[i]));
        $('card-name').textContent = document.querySelector('#cards .current img').alt;
        document.querySelector('.gallery-title bdi').textContent = cards.Period;
        cardsVersion = cards.Version;
      } catch { /* the page shows that the connection is lost */ }
    });
    schedule();
  };

  /* ---------- Events ---------- */

  const show = name => {
    if (name === view.name) return;
    view.name = name;
    writeHash(true); // the back button returns to the previous view
    render();
    scrollTo(0, 0);
  };
  // The calendar takes other clicks in its popover for days.
  $('presets').addEventListener('click', event => {
    event.stopPropagation();
    const { days } = event.target.closest('button')?.dataset || {};
    if (days === undefined) return;
    $('range-popover').hidePopover();
    $('range').focus();
    update({ from: days === '0' ? '' : isoDay(today - days + 1), to: '' });
  });
  const filterPanel = $('filters-popover');
  $('filters').popoverTargetElement = filterPanel;
  const placeFilters = () => {
    const box = $('filters').getBoundingClientRect();
    const left = F.RTL ? box.left : box.right - filterPanel.offsetWidth;
    filterPanel.style.left = `${Math.max(8, Math.min(left, innerWidth - filterPanel.offsetWidth - 8))}px`;
    filterPanel.style.top = `${box.bottom + 4}px`;
  };
  filterPanel.addEventListener('toggle', event => {
    if (event.target !== filterPanel) return;
    $('filters').setAttribute('aria-expanded', String(event.newState === 'open'));
    if (event.newState === 'open') placeFilters();
  });
  addEventListener('resize', () => { if (filterPanel.matches(':popover-open')) placeFilters(); });
  const reset = () => update({ ...none, from: defaultFrom() });
  $('controls').addEventListener('reset', event => { event.preventDefault(); reset(); });
  $('controls').addEventListener('submit', event => event.preventDefault());
  $('reset-empty').addEventListener('click', reset);
  const tabs = [...document.querySelectorAll('[data-view]')];
  for (const tab of tabs) {
    tab.addEventListener('click', () => show(tab.dataset.view));
    tab.addEventListener('keydown', event => {
      const by = { ArrowLeft: F.RTL ? 1 : -1, ArrowRight: F.RTL ? -1 : 1 }[event.key];
      if (!by) return;
      event.preventDefault();
      const next = tabs[(tabs.indexOf(tab) + by + tabs.length) % tabs.length];
      show(next.dataset.view);
      next.focus();
    });
  }
  for (const button of document.querySelectorAll('[data-metric], [data-stack]')) {
    button.addEventListener('click', () => { Object.assign(view, button.dataset); render(); });
  }
  $('as-table').addEventListener('click', () => {
    $('usage-table').hidden = !$('usage-table').hidden;
    $('as-table').setAttribute('aria-expanded', String(!$('usage-table').hidden));
    render();
  });
  $('all-sessions').addEventListener('click', () => show('sessions'));
  $('filter').addEventListener('input', event => { view.query = event.target.value; view.limit = 25; renderSessions(); });
  $('more').addEventListener('click', () => { view.limit += 50; renderSessions(); });

  $('drawer-previous').addEventListener('click', () => step(-1));
  $('drawer-next').addEventListener('click', () => step(1));
  $('drawer-close').addEventListener('click', () => drawer.close());
  drawer.addEventListener('click', event => { if (event.target === drawer) drawer.close(); }); // the backdrop
  drawer.addEventListener('close', () => {
    // The row of the last session gets the focus, also after stepping.
    const x = rows.find(row => row.session === view.session);
    if (x) document.querySelector(`.view:not([hidden]) [data-session="${x.index}"] button`)?.focus({ preventScroll: true });
    view.session = drawn = null;
  });
  drawer.addEventListener('keydown', event => {
    const by = { ArrowUp: -1, ArrowDown: 1, k: -1, j: 1 }[event.key];
    if (!by || event.ctrlKey || event.metaKey || event.altKey) return;
    event.preventDefault();
    step(by);
  });
  document.addEventListener('keydown', event => {
    if (event.key !== '/' || event.ctrlKey || event.metaKey || event.altKey || event.target.closest('input, dialog') || document.querySelector('.popover:popover-open')) return;
    event.preventDefault();
    show('sessions');
    $('filter').focus();
  });
  addEventListener('hashchange', () => { readHash(); render(); });
  let width = innerWidth, resizing = 0;
  addEventListener('resize', () => {
    clearTimeout(resizing);
    resizing = setTimeout(() => { if (innerWidth !== width) { width = innerWidth; redraw(); } }, 120);
  });

  readHash();
  render();
  if ($('live')) follow();
  // The meter of the usage limits exists only in a live report that asks for them.
  if ($('limits')) {
    followLimits({
      data, T, F, h, s, isolate, number, folder, isoDay, dayOf, clock,
      turns: () => allTurns, // all of them, whatever the filters
    });
  }
})();
