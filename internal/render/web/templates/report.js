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
  const weekdayLength = Math.max(...F.Weekdays.map(name => name.length));
  const isoDay = day => new Date(day * 864e5).toISOString().slice(0, 10);
  const parseDay = iso => Math.round(Date.parse(iso) / 864e5);
  const longDay = day => {
    const d = new Date(day * 864e5);
    const [month, date, year] = [F.Months[d.getUTCMonth()], d.getUTCDate(), d.getUTCFullYear()];
    return F.MonthFirst ? `${month} ${date}, ${year}` : `${date} ${month} ${year}`;
  };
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

  const none = { provider: '', project: '', model: '', from: '', to: '' };
  const filters = { ...none };
  const view = { metric: 'tokens', stack: 'model', sort: 'last', ascending: false, query: '', limit: 25, open: new Set() };

  const matches = (turn, f) =>
    (!f.provider || turn.session.provider === f.provider) && (!f.project || turn.session.project === f.project) &&
    (!f.model || turn.model === f.model) && (!f.from || turn.day >= parseDay(f.from)) && (!f.to || turn.day <= parseDay(f.to));
  // Whole sessions match, so that facts recorded without a turn count as well.
  const whole = () => !filters.model && !filters.from && !filters.to;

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
  const writeHash = () => {
    const query = new URLSearchParams(Object.entries(filters).filter(([, value]) => value)).toString();
    try {
      history.replaceState(null, '', query ? `#${query}` : location.pathname + location.search);
    } catch { /* some viewers do not allow this; the filters work without */ }
  };
  const toggle = (key, value) => update({ [key]: filters[key] === value ? '' : value });
  const toggleDays = (from, to) => {
    const same = filters.from === isoDay(from) && filters.to === isoDay(to);
    update(same ? { from: '', to: '' } : { from: isoDay(from), to: isoDay(to) });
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
    dropMissing();
    view.limit = 25;
  };

  const setRange = controls.dateRange($('range'), $('range-popover'), [$('from'), $('to')], {
    months: F.Months, weekdays: F.Weekdays, name: longDay, iso: isoDay, parse: value => validDay(value) ? parseDay(value) : undefined,
    used: day => usedDays.has(day), get first() { return firstDay; }, get last() { return Math.max(today, lastDay); },
    change: (from, to) => update({ from: from === null ? '' : isoDay(from), to: to === null ? '' : isoDay(to) }),
  });
  const setOptions = Object.fromEntries(['project', 'model'].map(key => [key, controls.dropdown($(key), value => update({ [key]: value }))]));

  const press = (selector, test) => {
    for (const button of document.querySelectorAll(selector)) button.setAttribute('aria-pressed', String(test(button.dataset)));
  };
  const renderControls = () => {
    press('#controls [data-provider]', d => d.provider === filters.provider);
    press('#controls [data-days]', d => !filters.to && filters.from === (d.days === '0' ? '' : isoDay(today - d.days + 1)));
    press('[data-metric]', d => d.metric === view.metric);
    press('[data-stack]', d => d.stack === view.stack);
    const [from, to] = [filters.from, filters.to].map(value => value ? parseDay(value) : null);
    setRange(from, to);
    $('range').querySelector('.value-label').textContent = isolate(`${isoDay(from ?? firstDay)} – ${isoDay(to ?? lastDay)}`);
    const scope = allTurns.filter(t => matches(t, { ...none, provider: filters.provider }));
    for (const [key, of, text, all] of [['project', t => t.session.project, folder, T.AllProjects], ['model', t => t.model, m => m, T.AllModels]]) {
      const options = ranked(scope, of).filter(g => g.tokens > 0).map(g => ({ value: g.name, label: text(g.name), note: short(g.tokens), title: g.name }));
      setOptions[key]([{ value: '', label: all }, ...options], filters[key]);
    }
    $('reset').hidden = Object.values(filters).every(value => !value);
  };

  /* ---------- Panels ---------- */

  const stats = (id, entries) => $(id).replaceChildren(...entries.map(([name, value, style]) =>
    h('div', {}, h('dt', {}, name), h('dd', { class: style }, value))));

  // tracks draws a ranking. Each row is {name, full, value, note, amount, series, pressed, on}.
  const tracks = (id, rows) => {
    const highest = Math.max(1, ...rows.map(r => r.amount));
    $(id).replaceChildren(...rows.map(r => {
      const content = [
        h('span', { class: 'name', 'data-tip': tips(isolate(r.full || r.name)) }, bdi(r.name)), h('span', { class: 'mono' }, r.value),
        h('span', { class: 'mono note' }, r.note),
        h('span', { class: 'track' }, h('i', { class: r.series || 's0', 'width%': r.amount / highest * 100 })),
      ];
      return h('li', {}, r.on ? h('button', { type: 'button', on: r.on, 'data-key': r.full || r.name, 'aria-pressed': r.pressed === undefined ? null : String(r.pressed) }, content) : content);
    }));
    if (!rows.length) $(id).append(h('li', {}, '-'));
  };

  const renderHeadline = (turns, t) => {
    $('source').textContent = filters.provider ? providerTitle[filters.provider] : data.Providers.map(p => p.Title).join(' + ');
    $('total').textContent = number(t.tokens);
    const days = turns.map(turn => turn.day);
    const [first, last] = [days.reduce((a, b) => Math.min(a, b), today + 1e5), days.reduce((a, b) => Math.max(a, b), 0)];
    $('period').textContent = !turns.length ? '-' : isolate(first === last ? isoDay(first) : `${isoDay(first)} – ${isoDay(last)}`);
    $('cost').textContent = cost(t);
    $('saved').textContent = saved(t);
    $('saved').className = t.saved < 0 ? 'amber' : 'mint';
    $('saved-label').textContent = t.saved < 0 ? T.CacheSurcharge : T.CacheSaved;
    $('hit').textContent = percent(t.hit);
    const recent = sum(turns.filter(turn => !(turn.flags & UNDATED) && turn.at > now - DAY)).tokens;
    $('recent').hidden = !recent;
    $('recent').querySelector('dd').textContent = short(recent);
  };

  const renderComparison = () => {
    if (!$('comparison')) return;
    const turns = allTurns.filter(t => matches(t, { ...filters, provider: '' }));
    const total = Math.max(1, sum(turns).tokens);
    $('comparison').replaceChildren(...data.Providers.map((p, i) => {
      const list = turns.filter(t => t.session.provider === p.Name);
      const t = sum(list);
      return h('button', {
        type: 'button', class: 'panel compared', 'aria-pressed': String(filters.provider === p.Name), on: () => toggle('provider', p.Name),
      },
      h('span', { class: 'top' }, h('b', {}, p.Title), h('span', { class: 'mono' }, short(t.tokens))),
      h('span', { class: 'track' }, h('i', { class: `s${Math.min(i, COLORS - 1)}`, 'width%': t.tokens / total * 100 })),
      h('dl', { class: 'stats' }, [
        [T.Cost, cost(t), 'amber'], [T.CostPerMillion, t.tokens ? estimate(t.cost / t.tokens * 1e6, t.partial, t.cost === 0) : '-', 'amber'],
        [T.CacheHit, percent(t.hit), 'mint'], [T.PeakContext, short(t.peak)],
        [T.Session.Other, number(new Set(list.map(turn => turn.session)).size)], [T.Turn.Other, number(t.turns)],
        [T.CacheMisses, number(t.misses)], [T.Compactions, number(t.compactions + extraCompactions(list))],
      ].map(([name, value, style]) => h('div', {}, h('dt', {}, name), h('dd', { class: style }, value)))));
    }));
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
    stats('activity', [
      [T.ActiveDays, number(active.length)], [T.CurrentStreak, count(current, T.Day)], [T.LongestStreak, count(longest, T.Day)],
      [T.Session.Other, number(new Set(turns.map(t => t.session)).size)],
    ]);

    // One column per week, starting on Monday, for at most a year.
    const [size, pitch, left, top] = [12, 15, Math.max(46, 12 + Math.ceil(5.5 * weekdayLength)), 20];
    const last = active[active.length - 1];
    const monday = day => day - weekday(day);
    const weeks = Math.min(53, Math.max(30, (monday(last) - monday(active[0])) / 7 + 1));
    const start = monday(last) - 7 * (weeks - 1);
    const byDay = group(turns, t => t.day);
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
        class: `h${level} slot${level ? ' act' : ''}`, x, y, width: size, height: size, rx: 3, on: level ? () => toggleDays(day, day) : null,
        'data-tip': level ? tips(longDay(day), pair(T.Tokens, short(t.tokens)), pair(T.Cost, cost(t)), pair(T.Turn.Other, number(t.turns))) : null,
      }));
    }
    $('calendar').replaceChildren(drawing(left + weeks * pitch, top + 7 * pitch, { class: 'calendar', 'aria-label': T.Activity }, parts));
  };

  // The footer ends with the last active days, without numbers or tooltips,
  // because the activity calendar has them.
  const renderEdge = (turns, last) => {
    const days = 120;
    const tokens = new Array(days).fill(0);
    for (const t of turns) {
      const i = t.day - last + days - 1;
      if (i >= 0 && i < days) tokens[i] += t.tokens;
    }
    const highest = Math.max(1, ...tokens);
    $('edge').replaceChildren(...tokens.map(n => h('i', { class: `h${heatLevel(n, highest)}` })));
  };

  const niceStep = v => {
    const power = 10 ** Math.floor(Math.log10(v));
    return [1, 2, 5, 10].map(f => f * power).find(step => v <= step * 1.000001);
  };

  // bars with rounded upper corners
  const barPath = (x, top, bottom, width, r) => {
    const f = v => v.toFixed(1);
    return `M${f(x)} ${f(bottom)}V${f(top + r)}q0 ${f(-r)} ${f(r)} ${f(-r)}h${f(width - 2 * r)}q${f(r)} 0 ${f(r)} ${f(r)}V${f(bottom)}z`;
  };

  // Periods without usage in between are included. Long ones become weeks.
  const buckets = (turns, active) => {
    const [first, last] = [active[0], active[active.length - 1]];
    const span = last - first >= 120 ? 7 : 1;
    const list = [];
    for (let day = first; day <= last; day += span) list.push({ day, end: Math.min(day + span - 1, last), turns: [] });
    for (const turn of turns) list[Math.floor((turn.day - first) / span)].turns.push(turn);
    return { span, list: list.map(b => ({ ...b, ...sum(b.turns), name: isoDay(b.day), turns: b.turns })) };
  };

  const renderUsage = (turns, active, modelSeries) => {
    const metric = {
      tokens: { of: t => t.tokens, text: t => short(t.tokens), tick, least: 1 },
      cost: { of: t => t.cost, text: cost, tick: v => isolate(money(v)), least: 0 },
      turns: { of: () => 1, text: t => number(t.turns), tick, least: 1 },
    }[view.metric];
    const byProvider = view.stack === 'provider' && data.Providers.length > 1;
    const names = byProvider ? data.Providers.map(p => p.Name) : [...modelSeries.keys()];
    const seriesOf = byProvider ? t => Math.min(names.indexOf(t.session.provider), COLORS - 1) : t => modelSeries.get(t.model) ?? COLORS - 1;
    const total = list => list.reduce((n, t) => n + metric.of(t), 0);
    const { span, list } = buckets(turns, active);
    $('usage-title').textContent = span > 1 ? T.WeeklyUsage : T.DailyUsage;

    const [width, height, left, right, top, bottom] = [1100, 300, 70, 1092, 24, 268];
    const values = list.map(b => total(b.turns));
    const highest = Math.max(...values);
    const step = highest > 0 ? Math.max(metric.least, niceStep(highest / 4)) : 1;
    const limit = step * Math.max(1, Math.ceil(highest / step - 1e-9));
    const y = v => bottom - v / limit * (bottom - top);
    const parts = [];
    for (let i = 0; i <= Math.round(limit / step); i++) {
      const v = Number((i * step).toPrecision(12));
      parts.push(s('path', { class: 'gridline', d: `M${left} ${y(v).toFixed(1)}H${right}` }), label(left - 10, y(v) + 4, metric.tick(v), { 'text-anchor': 'end' }));
    }
    const slot = (right - left) / list.length;
    const bar = Math.min(28, Math.max(1, slot - 2));
    const every = Math.ceil(list.length / 12);
    const peak = values.indexOf(highest);
    list.forEach((b, i) => {
      const x = left + slot * i;
      const center = x + slot / 2;
      const stacked = group(b.turns, seriesOf);
      const segments = [];
      let [sofar, base] = [0, bottom];
      const used = [...stacked.keys()].filter(k => total(stacked.get(k)) > 0).sort();
      for (const series of used) {
        sofar += total(stacked.get(series));
        const edge = Math.min(y(sofar), base - 1); // keep small values visible
        const radius = series === used[used.length - 1] ? Math.min(4, bar / 2, base - edge) : 0;
        segments.push(s('path', { class: `s${series}`, d: barPath(center - bar / 2, edge, base, bar, radius) }));
        base = bar > 6 ? edge - 2 : edge;
      }
      const details = byProvider || names.length > 1 ? names.map(name => {
        const part = b.turns.filter(t => (byProvider ? t.session.provider : t.model) === name);
        const series = byProvider ? Math.min(names.indexOf(name), COLORS - 1) : modelSeries.get(name);
        return total(part) > 0 && pair(isolate(byProvider ? providerTitle[name] : name), metric.text(sum(part)), `s${series}`);
      }).filter(Boolean).slice(0, 6) : [];
      parts.push(s('g', {
        class: b.tokens ? 'slot day act' : 'slot day', on: b.tokens ? () => toggleDays(b.day, b.end) : null,
        'data-tip': b.tokens ? tips(isolate(b.name), pair(T.Tokens, short(b.tokens)), pair(T.Cost, cost(b)), pair(T.Turn.Other, number(b.turns.length)),
          pair(T.CacheHit, percent(b.hit)), ...details) : null,
      },
      s('rect', { class: 'hover', x, y: top, width: slot, height: bottom - top }), segments,
      i === peak && highest > 0 && s('text', { class: 'value', x: center, y: y(highest) - 6, 'text-anchor': 'middle' }, metric.text(sum(list[peak].turns))),
      i % every === 0 && label(center, 288, b.name.slice(5), { 'text-anchor': 'middle' })));
    });
    $('usage').replaceChildren(drawing(width, height, { 'aria-label': $('usage-title').textContent }, parts));

    const shown = names.filter(name => byProvider ? turns.some(t => t.session.provider === name) : modelSeries.get(name) < COLORS - 1);
    const legend = shown.map(name => [byProvider ? Math.min(names.indexOf(name), COLORS - 1) : modelSeries.get(name), byProvider ? providerTitle[name] : name]);
    if (!byProvider && names.length > shown.length) legend.push([COLORS - 1, names.slice(shown.length).join(', ')]);
    $('usage-legend').replaceChildren(...legend.flatMap(([series, name]) => [h('i', { class: `s${series}` }), h('span', {}, bdi(name))]));

    $('usage-table').replaceChildren(h('table', {},
      h('thead', {}, h('tr', {}, h('th', {}, T.Date), [T.Turn.Other, T.CacheHit, T.Tokens, T.Cost].map(name => h('th', { class: 'num' }, name)))),
      h('tbody', {}, list.filter(b => b.tokens).map(b => h('tr', {}, h('td', { class: 'mono' }, isolate(b.name)),
        [number(b.turns.length), percent(b.hit), short(b.tokens)].map(v => h('td', { class: 'num' }, v)), h('td', { class: 'num amber' }, cost(b)))))));
    return list;
  };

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
      h('div', { class: 'mix-list' }, rows.map(([name, n, style]) => [
        h('i', { class: style }), h('span', {}, name), h('span', { class: 'mono' }, short(n)), h('span', { class: 'mono muted' }, percent(n / Math.max(1, t.tokens) * 100)),
      ])));
  };

  const renderCacheTrend = list => {
    const [left, right, top, bottom] = [52, 632, 16, 236];
    const slot = (right - left) / list.length;
    const y = v => bottom - v / 100 * (bottom - top);
    const parts = [0, 25, 50, 75, 100].flatMap(v => [
      s('path', { class: 'gridline', d: `M${left} ${y(v)}H${right}` }),
      label(left - 8, y(v) + 4, isolate(F.PercentLeading ? `%${v}` : `${v}%`), { 'text-anchor': 'end' }),
    ]);
    const points = list.map((b, i) => ({ ...b, x: left + slot * (i + 0.5) })).filter(b => b.context > 0);
    if (points.length > 1) {
      const line = `M${points.map(b => `${b.x.toFixed(1)} ${y(b.hit).toFixed(1)}`).join('L')}`;
      parts.push(s('path', { class: 'area', d: `${line}V${bottom}H${points[0].x.toFixed(1)}Z` }), s('path', { class: 'line', d: line }));
    }
    for (const b of points) {
      parts.push(s('g', {
        class: 'slot',
        'data-tip': tips(isolate(b.name), pair(T.CacheHit, percent(b.hit)), pair(b.saved < 0 ? T.CacheSurcharge : T.CacheSaved, saved(b)), pair(T.CacheMisses, number(b.misses))),
      },
      s('rect', { class: 'hover', x: b.x - slot / 2, y: top, width: slot, height: bottom - top }),
      s('circle', { class: points.length < 2 ? 'point shown' : 'point', cx: b.x, cy: y(b.hit), r: 4 })));
    }
    const every = Math.ceil(list.length / 7);
    list.forEach((b, i) => { if (i % every === 0) parts.push(label(left + slot * (i + 0.5), 256, b.name.slice(5), { 'text-anchor': 'middle' })); });
    $('cache-trend').replaceChildren(drawing(640, 262, { 'aria-label': T.CacheTrend }, parts));
  };

  const renderContext = (turns, t) => {
    stats('context-stats', [
      [isolate('150k+'), number(t.over150), t.over150 ? 'amber' : ''], [isolate('200k+'), number(t.over200), t.over200 ? 'amber' : ''],
      [T.Compactions, number(t.compactions + extraCompactions(turns))], [T.CacheMisses, number(t.misses)],
    ]);
    const bins = [
      [0, '<50k', 'dim'], [50000, '50–100k', 'dim'], [100000, '100–150k', 's0'], [K150, '150–200k', 's1'], [K200, '200–300k', 's1'], [K300, '300k+', 'danger'],
    ].map(([from, name, style], i, all) => ({ name, style, n: turns.filter(x => x.tokens > 0 && x.context >= from && (i === all.length - 1 || x.context < all[i + 1][0])).length }));
    const highest = Math.max(1, ...bins.map(b => b.n));
    const bottom = 170;
    $('context-sizes').replaceChildren(drawing(640, 196, { 'aria-label': T.ContextSizes },
      s('path', { class: 'gridline', d: `M20 ${bottom}H620` }),
      bins.map((b, i) => {
        const [x, top] = [70 + i * 100, bottom - b.n / highest * 140];
        return s('g', { class: 'slot', 'data-tip': tips(isolate(b.name), count(b.n, T.Turn), percent(b.n / Math.max(1, t.turns) * 100)) },
          s('rect', { class: 'hover', x: x - 50, y: 10, width: 100, height: bottom - 10 }),
          b.n > 0 && s('path', { class: b.style, d: barPath(x - 30, Math.min(top, bottom - 1), bottom, 60, Math.min(4, Math.max(0, bottom - top))) }),
          s('text', { class: 'value', x, y: Math.min(top, bottom - 1) - 6, 'text-anchor': 'middle' }, number(b.n)),
          label(x, 190, isolate(b.name), { 'text-anchor': 'middle' }));
      })));

    const largest = [...group(turns, x => x.session)].map(([session, list]) => ({ session, ...sum(list) })).sort((a, b) => b.peak - a.peak).slice(0, 6);
    tracks('contexts', largest.map(x => ({
      name: `${folder(x.session.project)} · ${x.session.id.slice(0, 8)}`, full: `${x.session.project} · ${x.session.id}`, value: short(x.peak),
      note: cost(x), amount: x.peak, series: x.peak >= K300 ? 'danger' : x.peak >= K150 ? 's1' : 's0', on: () => reveal(x.session),
    })));
  };

  const turnTable = (turns, linked) => h('table', { class: 'turns' },
    h('thead', {}, h('tr', {}, h('th', {}, T.Turn.One), h('th', {}, T.Date), linked && h('th', {}, T.Project), h('th', {}, T.Model),
      [T.Context, T.Output, T.CacheWrite, T.CacheRead, T.Cost].map(name => h('th', { class: 'num' }, name)))),
    h('tbody', {}, turns.map(t => h('tr', {},
      h('td', { class: 'mono' }, isolate(`#${number(t.number)}`), t.flags & MISSED_CACHE ? h('span', { class: 'miss', role: 'img', 'data-tip': T.CacheMisses, 'aria-label': T.CacheMisses }) : null),
      h('td', { class: 'mono' }, t.flags & UNDATED ? '-' : dateTime(t.at)),
      linked && h('td', {}, h('button', { type: 'button', class: 'link', 'data-key': `${t.session.id}#${t.number}`, 'data-tip': tips(isolate(t.session.project), isolate(t.session.id)), on: () => reveal(t.session) }, bdi(cut(folder(t.session.project), 24)))),
      h('td', { class: 'mono' }, bdi(t.model)),
      [t.context, t.output, t.write, t.read].map(n => h('td', { class: 'num' }, short(n))),
      h('td', { class: 'num amber' }, cost({ cost: t.cost, partial: t.unpriced }))))));
  const costliest = (turns, n) => turns.filter(t => t.cost > 0).sort((a, b) => b.cost - a.cost || a.at - b.at).slice(0, n);

  /* ---------- Sessions ---------- */

  const columns = [
    { key: 'last', name: T.Date, cell: x => h('td', { class: 'mono' }, dateTime(x.last)) },
    { key: 'id', name: T.Session.One, cell: x => h('td', { class: 'mono', 'data-tip': tips(isolate(x.id)) }, bdi(x.id.slice(0, 8))) },
    data.Providers.length > 1 && { key: 'provider', name: T.Source, cell: x => h('td', {}, h('span', { class: 'tag' }, providerTitle[x.provider])) },
    { key: 'project', name: T.Project, cell: x => h('td', { class: 'project', 'data-tip': tips(isolate(x.project)) }, bdi(x.project)) },
    { key: 'turns', name: T.Turn.Other, text: x => number(x.turns) },
    { key: 'peak', name: T.PeakContext, text: x => short(x.peak) },
    { key: 'hit', name: T.CacheHit, text: x => percent(x.hit) },
    { key: 'misses', name: T.CacheMisses, text: x => number(x.misses) },
    { key: 'compactions', name: T.Compactions, text: x => number(x.compactions) },
    { key: 'tokens', name: T.Tokens, text: x => short(x.tokens) },
    { key: 'cost', name: T.Cost, text: x => cost(x), style: 'amber' },
  ].filter(Boolean);

  const contextChart = turns => {
    const [width, height, left, right, top, bottom] = [1000, 190, 56, 992, 14, 164];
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
    return drawing(width, height, { 'aria-label': T.ContextHistory }, parts, point, target);
  };

  const sessionDetail = x => {
    const pairs = list => h('p', { class: 'pairs' }, list.map(([name, value]) => h('span', {}, bdi(name), h('span', { class: 'mono' }, value))));
    const missed = x.list.filter(t => t.flags & MISSED_CACHE);
    const tools = countTools(x.list);
    const top = costliest([...x.list], 5);
    return h('td', { colspan: columns.length + 1 },
      h('h3', {}, T.ContextHistory), contextChart(x.list),
      h('h3', {}, T.Models), pairs(ranked(x.list, t => t.model).filter(m => m.tokens > 0).map(m => [m.name, `${short(m.tokens)} · ${cost(m)}`])),
      tools.length > 0 && [h('h3', {}, T.Tools), pairs(tools.slice(0, 12).map(([name, n]) => [name, number(n)]))],
      top.length > 0 && [h('h3', {}, T.CostliestTurns), turnTable(top)],
      h('h3', {}, T.CacheMisses, missed.length > 0 && h('span', { class: 'miss', 'aria-hidden': 'true' })),
      missed.length ? turnTable(missed) : h('p', {}, T.NoCacheMisses));
  };

  let rows = []; // sessions that match the filters
  const rowIndex = session => session.key ?? sessions.indexOf(session); // stable in a live report
  const visibleRows = () => {
    const query = view.query.trim().toLowerCase();
    const sign = view.ascending ? 1 : -1;
    const compare = (a, b) => typeof a === 'number' ? a - b : a.localeCompare(b);
    return rows.filter(x => `${x.project} ${x.id} ${providerTitle[x.provider]}`.toLowerCase().includes(query))
      .sort((a, b) => sign * compare(a[view.sort], b[view.sort]) || compare(b.last, a.last) || compare(a.id, b.id));
  };
  const renderSessions = () => {
    const table = $('sessions');
    table.tHead.replaceChildren(h('tr', {}, h('th', {}), columns.map(c => h('th', {
      class: c.text && 'num', 'aria-sort': c.key === view.sort ? (view.ascending ? 'ascending' : 'descending') : null,
    }, h('button', {
      type: 'button', on: () => {
        view.ascending = c.key === view.sort ? !view.ascending : ['id', 'provider', 'project'].includes(c.key);
        view.sort = c.key;
        renderSessions();
        table.tHead.querySelector('[aria-sort] button').focus();
      },
    }, c.name)))));
    const visible = visibleRows();
    for (const body of [...table.tBodies]) body.remove();
    table.append(...visible.slice(0, view.limit).map(x => {
      const detail = h('tr', { class: 'detail', id: `detail-${x.index}`, hidden: true });
      const button = h('button', { class: 'toggle', type: 'button', 'aria-expanded': 'false', 'aria-controls': detail.id, 'aria-label': `${T.Details}: ${x.id.slice(0, 8)}` });
      const show = open => {
        if (open && !detail.firstChild) detail.append(sessionDetail(x));
        detail.hidden = !open;
        button.setAttribute('aria-expanded', String(open));
        view.open[open ? 'add' : 'delete'](x.session);
      };
      const row = h('tr', {}, h('td', {}, button), columns.map(c => c.cell ? c.cell(x) : h('td', { class: `num ${c.style || ''}` }, c.text(x))));
      // The whole row reacts, unless the click ends a selection of its text.
      row.addEventListener('click', event => { if (button.contains(event.target) || getSelection().isCollapsed) show(detail.hidden); });
      if (view.open.has(x.session)) show(true);
      return h('tbody', { id: `session-${x.index}` }, row, detail);
    }));
    $('session-count').textContent = number(visible.length);
    $('more').hidden = visible.length <= view.limit;
  };
  const reveal = session => {
    view.query = $('filter').value = '';
    view.open.add(session);
    view.limit = Math.max(view.limit, visibleRows().findIndex(x => x.session === session) + 1);
    renderSessions();
    const body = $(`session-${rowIndex(session)}`);
    const list = $('session-list');
    list.scrollIntoView({ block: 'start' });
    list.scrollTop += body.getBoundingClientRect().top - $('sessions').tHead.rows[0].cells[0].getBoundingClientRect().bottom;
    body.querySelector('.toggle').focus({ preventScroll: true });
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
    renderHeadline(turns, t);
    renderBadges();
    $('analysis').hidden = !t.tokens;
    $('no-matches').hidden = t.tokens > 0;
    if (!t.tokens) { renderEdge([], today); return; }

    const active = [...new Set(turns.filter(turn => turn.tokens > 0).map(turn => turn.day))].sort((a, b) => a - b);
    // Turns without tokens may lie outside of the active days.
    const dated = turns.filter(turn => turn.day >= active[0] && turn.day <= active[active.length - 1]);
    // Models keep their colors while the period or project changes.
    const scope = allTurns.filter(turn => matches(turn, { ...none, provider: filters.provider }));
    const modelSeries = new Map(ranked(scope, turn => turn.model).filter(m => m.tokens > 0).map((m, i) => [m.name, Math.min(i, COLORS - 1)]));

    renderComparison();
    const projects = ranked(turns, turn => turn.session.project).filter(p => p.tokens > 0);
    tracks('projects', projects.slice(0, 6).map(p => ({
      name: folder(p.name), full: p.name, value: short(p.tokens), note: cost(p), amount: p.tokens,
      pressed: filters.project === p.name, on: () => toggle('project', p.name),
    })));
    renderActivity(turns, active);
    renderEdge(turns, active[active.length - 1]);
    const periods = renderUsage(dated, active, modelSeries);
    const models = ranked(turns, turn => turn.model).filter(m => m.tokens > 0);
    tracks('models', models.map(m => ({
      name: m.name, value: short(m.tokens), note: cost(m), amount: m.tokens, series: `s${modelSeries.get(m.name)}`,
      pressed: filters.model === m.name, on: () => toggle('model', m.name),
    })));
    const tools = countTools(turns);
    const calls = tools.reduce((n, tool) => n + tool[1], 0);
    tracks('tools', tools.slice(0, 8).map(([name, n]) => ({ name, value: number(n), note: percent(n / calls * 100), amount: n })));
    renderTrend(turns, projects, active[active.length - 1]);
    renderHours(turns);
    renderMix(t);
    renderCacheTrend(periods);
    renderContext(turns, t);
    const top = costliest([...turns], 10);
    $('turns').replaceChildren(top.length ? turnTable(top, true) : h('p', { class: 'empty' }, '-'));

    rows = [...group(turns, turn => turn.session)].map(([session, list]) => {
      const total = sum(list);
      return {
        ...total, session, list, index: rowIndex(session), id: session.id, provider: session.provider, project: session.project,
        compactions: total.compactions + extraCompactions(list), last: whole() ? session.last : total.last,
      };
    }).filter(x => x.tokens > 0);
    renderSessions();
    const session = rows.reduce((a, b) => b.cost > a.cost ? b : a);
    stats('metrics', [
      [T.Turn.Other, number(t.turns)], [T.PeakContext, short(t.peak)], [T.CacheMisses, number(t.misses)], [T.Output, short(t.output)],
      [T.TopModel, bdi(models[0].name)], [T.TopTool, bdi(tools.length ? tools[0][0] : '-')],
      [T.TopSession, cost(session), 'amber'], [T.TopTurn, top.length ? cost({ cost: top[0].cost }) : '-', 'amber'],
    ]);
    // Charts wider than the screen start with the most recent days. The others
    // start with their axis, which right-to-left pages would scroll away.
    for (const svg of document.querySelectorAll('.scroll > svg')) {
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
    const before = JSON.stringify(filters);
    dropMissing();
    if (period || JSON.stringify(filters) !== before) writeHash();

    // Hidden charts have no scroll position.
    const moved = $('analysis').hidden ? [] : [...chartStart].filter(([chart, start]) => chart.scrollLeft !== start).map(([chart]) => [chart, chart.scrollLeft]);
    const { scrollTop } = $('session-list');
    const focused = document.activeElement;
    const area = focused.parentElement?.closest('[id]')?.id;
    const controlsOf = id => [...$(id)?.querySelectorAll('button, a, input, summary') || []];
    const position = area ? controlsOf(area).indexOf(focused) : -1;
    const { key } = focused.dataset; // of controls in lists whose order changes
    render();
    for (const [chart, left] of moved) chart.scrollLeft = left;
    $('session-list').scrollTop = scrollTop;
    if (position >= 0 && !focused.isConnected) {
      const controls = controlsOf(area);
      (key === undefined ? controls[position] : controls.find(c => c.dataset.key === key))?.focus({ preventScroll: true });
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

  $('controls').addEventListener('click', event => {
    const button = event.target.closest('button');
    if (!button) return;
    if ('provider' in button.dataset) update({ provider: button.dataset.provider });
    if ('days' in button.dataset) update({ from: button.dataset.days === '0' ? '' : isoDay(today - button.dataset.days + 1), to: '' });
  });
  $('controls').addEventListener('reset', event => { event.preventDefault(); update(none); });
  $('controls').addEventListener('submit', event => event.preventDefault());
  for (const button of document.querySelectorAll('[data-metric], [data-stack]')) {
    button.addEventListener('click', () => { Object.assign(view, button.dataset); render(); });
  }
  $('filter').addEventListener('input', event => { view.query = event.target.value; view.limit = 25; renderSessions(); });
  $('more').addEventListener('click', () => { view.limit += 50; renderSessions(); });
  addEventListener('hashchange', () => { readHash(); render(); });

  readHash();
  render();
  if ($('live')) follow();
})();
