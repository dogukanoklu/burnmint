package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dogukanoklu/burnmint/internal/analytics"
	"github.com/dogukanoklu/burnmint/internal/model"
	"github.com/dogukanoklu/burnmint/internal/pricing"
	"github.com/dogukanoklu/burnmint/internal/render/i18n"
	"github.com/dogukanoklu/burnmint/internal/render/web"
)

// loadPage opens the page at path in a browser and returns its content after
// the scripts ran.
func loadPage(t *testing.T, browser, path, hash string) string {
	t.Helper()
	address := url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(path), "/"), Fragment: hash}
	profile := filepath.Join(t.TempDir(), "profile")
	defer removeTemp(profile)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, browser, append(slices.Clone(browserFlags),
		"--window-size=1280,900", "--user-data-dir="+profile, "--dump-dom", address.String())...)
	cmd.WaitDelay = time.Second
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	// Some browsers take long to exit, so stop them once the page is complete.
	var page strings.Builder
	lines := bufio.NewReader(stdout)
	for !strings.HasSuffix(strings.TrimSpace(page.String()[max(0, page.Len()-20):]), "</html>") {
		line, err := lines.ReadString('\n')
		page.WriteString(line)
		if err != nil {
			break
		}
	}
	cancel()
	_ = cmd.Wait() // it was stopped
	if page.Len() == 0 {
		t.Fatal("the browser returned no page")
	}
	return page.String()
}

// runScript adds script to the page at path, opens it at hash, and decodes what
// the script reports.
func runScript(t *testing.T, browser, path, hash, script string, result any) {
	t.Helper()
	page, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	document := strings.Replace(string(page), "</body>", "<script>{"+script+"}</script></body>", 1)
	if err := os.WriteFile(path, []byte(document), 0o600); err != nil {
		t.Fatal(err)
	}
	_, out, found := strings.Cut(loadPage(t, browser, path, hash), `<pre id="result">`)
	out, _, _ = strings.Cut(out, "</pre>")
	if err := json.Unmarshal([]byte(html.UnescapeString(out)), result); !found || err != nil {
		t.Fatalf("no result (%v)", err)
	}
}

// figureScript reads the figures of all views. The names of the labels are the
// ones of the language of the page.
const figureScript = `
const $ = selector => document.querySelector(selector);
const out = {};
const pairs = (selector, name, value) => {
  for (const e of document.querySelectorAll(selector)) out[e.querySelector(name).textContent] ??= e.querySelector(value).textContent;
};
const start = location.hash;
const visit = view => { location.hash = start + '&view=' + view; dispatchEvent(new HashChangeEvent('hashchange')); };
for (const id of ['total', 'cost', 'saved', 'hit', 'turns-total']) out[id] = $('#' + id).textContent;
pairs('.highlight', '.label', 'b');
visit('sessions');
out['session-count'] = $('#session-count').textContent;
visit('activity');
pairs('#activity > div', 'dt', 'dd');
visit('cache');
pairs('#context-stats > div', 'dt', 'dd');
pairs('.mix-list > div', 'span', 'b');
const result = document.createElement('pre');
result.id = 'result';
result.textContent = JSON.stringify(out);
document.body.append(result);`

// The script of the report repeats the sums and number formats of the Go
// packages. This test compares its results with theirs.
func TestReportScript(t *testing.T) {
	if testing.Short() {
		t.Skip("starts a browser")
	}
	browser, err := findBrowser()
	if err != nil {
		t.Skip(err)
	}

	for _, tt := range []struct{ lang, args, hash string }{
		{"en", "", ""},
		{"tr", "", ""},
		{"ckb", "", ""},
		{"en", "--provider antigravity", "provider=antigravity"},
		{"tr", "--model sonnet-4-6", "model=claude-sonnet-4-6"},
		{"en", "--provider claude", "provider=claude"},
		{"en", "--since 2026-12-10", "from=2026-12-10"},
	} {
		t.Run(tt.lang+"#"+tt.hash, func(t *testing.T) {
			t.Parallel()
			// The report of all logs with filters must equal one of filtered logs.
			cfg, err := parseArgs(strings.Fields("report " + tt.args + " " + fixtureLogs))
			if err != nil {
				t.Fatal(err)
			}
			a := &app{config: cfg, providers: cfg.selectProviders(), stderr: io.Discard, prices: pricing.Default()}
			data, err := a.webData(time.Now())
			if err != nil {
				t.Fatal(err)
			}
			l, err := i18n.Get(tt.lang)
			if err != nil {
				t.Fatal(err)
			}
			sum := data.Summary
			want := map[string]string{
				"total": l.Number(sum.Usage.Total()), "cost": l.Cost(sum.Cost), "saved": l.Saved(sum.Cost),
				"hit": l.Percent(analytics.CacheHitPercent(sum.Usage)), "session-count": l.Number(int64(sum.Sessions)),
				"turns-total": l.Number(int64(sum.Turns)), l.Text.PeakContext: l.Short(sum.PeakContext),
				l.Text.CacheMisses: l.Number(int64(sum.CacheMisses)), l.Text.Output: l.Short(sum.Usage.OutputTokens),
				l.Text.ActiveDays: l.Number(int64(len(sum.Days))),
			}

			path := filepath.Join(t.TempDir(), "report.html")
			if code := run(t.Context(), strings.Fields("report --lang "+tt.lang+" "+fixtureLogs+" -o "+path), io.Discard, io.Discard); code != exitOK {
				t.Fatalf("report: exit code %d", code)
			}
			// The page opens with the last days; the command covers everything.
			hash := "period=all"
			if tt.hash != "" {
				hash += "&" + tt.hash
			}
			var got map[string]string
			runScript(t, browser, path, hash, figureScript, &got)
			for name, value := range want {
				if got[name] != value {
					t.Errorf("%s = %q, want %q", name, got[name], value)
				}
			}
		})
	}
}

const hostile = `/dev/<img src=x onerror="window.injected=1">'"&\u202e` + "\n</script>"

// pageData covers Sunday, March 1, to Saturday, March 7, 2026, with a gap on
// the 4th and 5th, and one day of the year before.
func pageData(t *testing.T, lang string) web.Data {
	t.Helper()
	locale, err := i18n.Get(lang)
	if err != nil {
		t.Fatal(err)
	}
	day := func(month time.Month, day int) time.Time { return time.Date(2026, month, day, 10, 30, 0, 0, time.UTC) }
	var sessions []model.Session
	add := func(provider, project string, at time.Time, name string, usages ...model.Usage) {
		s := model.Session{ID: fmt.Sprintf("s%02d-%s", len(sessions), project), Provider: provider, Project: project, LastActiveAt: at, ToolCounts: map[string]int{hostile: 1}}
		for _, u := range usages {
			s.AddTurn(model.Turn{Timestamp: at, Model: name, Usage: u, ToolNames: []string{hostile}})
		}
		sessions = append(sessions, s)
	}
	add("claude", "/dev/old", day(3, 7).AddDate(-1, 0, 0), "claude-opus-5-6", model.Usage{InputTokens: 10})
	add("claude", "/dev/app", day(3, 1), "claude-opus-5-6", model.Usage{InputTokens: 4_000_000})
	add("claude", hostile, day(3, 2), hostile, model.Usage{InputTokens: 1250})
	// Halves, which Go and JavaScript round differently.
	add("claude", "/dev/app", day(3, 3), "claude-sonnet-5-6", model.Usage{InputTokens: 2_125_000}, model.Usage{InputTokens: 1_000_000})
	add("claude", "/dev/app", day(3, 3), "claude-sonnet-5-6", model.Usage{InputTokens: 2_125_000})
	add("claude", "/dev/app", day(3, 3), "claude-sonnet-5-6", model.Usage{InputTokens: 351, CacheReadTokens: 49})
	add("claude", "/dev/app", day(3, 3), "claude-sonnet-5-6", model.Usage{InputTokens: 62_500})
	add("antigravity", "/dev/tide", day(3, 6), "gemini-3.1-pro", model.Usage{InputTokens: 60_000}, model.Usage{InputTokens: 1000, CacheReadTokens: 60_000}, model.Usage{InputTokens: 65_000})
	add("antigravity", "/dev/tide", day(3, 7), "gemini-3-pro", model.Usage{InputTokens: 3250})
	add("antigravity", "/dev/tide", day(3, 7), "gemini-3.8-flash", model.Usage{InputTokens: 700_000})

	prices := pricing.Default()
	stats := analytics.Sessions(sessions, prices, analytics.SortDate)
	return web.Data{
		Sessions: stats, Summary: analytics.Summarize(stats, prices, time.UTC), Tools: analytics.Tools(sessions), Prices: prices,
		Providers: []web.Provider{{Name: "antigravity", Title: "Antigravity"}, {Name: "claude", Title: "Claude Code"}},
		Generated: day(3, 8), Location: time.UTC, Locale: locale,
	}
}

// pageScript uses the report like a reader and records what it shows.
const pageScript = `
const $ = selector => document.querySelector(selector);
const all = selector => [...document.querySelectorAll(selector)];
const text = selector => all(selector).map(e => e.textContent);
const visit = hash => { location.hash = hash; dispatchEvent(new HashChangeEvent('hashchange')); };
const filters = () => [$('#provider').value, $('#project').value, $('#model').value, $('#from').value, $('#to').value].join('|')
  + ($('#chips').hidden ? '' : ' active') + ($('#no-matches').hidden ? '' : ' empty');
const click = selector => { const e = $(selector); e.dispatchEvent(new MouseEvent('click', { bubbles: true })); };
const lit = selector => all(selector + ' rect').filter(r => !r.classList.contains('h0')).length;
const choose = (id, option) => { $('#' + id).click(); $('#' + id + '-menu .option:nth-child(' + option + ')').click(); };
const out = { errors: [], overflow: [], unnamed: [] };
// check looks at the open view.
const check = () => {
  if (document.documentElement.scrollWidth > innerWidth) out.overflow.push(location.hash);
  // The drawer names its buttons when it opens.
  out.unnamed.push(...all('button, a, input, select').filter(e => !e.closest('#drawer:not([open])')).filter(e => !(e.textContent.trim() || e.getAttribute('aria-label') || e.labels?.length || e.querySelector('img[alt]'))).map(e => e.outerHTML.slice(0, 80)));
};
addEventListener('error', event => out.errors.push(event.message));
try {
  out.opened = [filters(), $('#total').textContent];
  visit('#period=all&view=sessions');
  check();
  out.rows = all('#session-list tbody tr').map(row => [...row.children].map(c => c.textContent));

  visit('#period=all');
  check();
  out.weeks = all('#usage .day').length;
  out.partial = $('#cost').textContent;

  visit('#from=2026-03-01');
  out.streaksDays = all('#usage .day').map(g => g.querySelectorAll('path').length);
  out.series = [...new Set(all('#usage .day path').map(p => p.getAttribute('class')))].sort();
  out.legend = text('#usage-legend > span');
  const grooves = all('#edge i').map(i => i.className);
  out.edge = [grooves.length, ...grooves.slice(-7)];

  // The footer covers the same days whatever the period, and tells of a day.
  visit('#from=2026-03-06&to=2026-03-07');
  out.edgeKept = all('#edge i').map(i => i.className).join() === grooves.join();
  const last = $('#edge').lastElementChild.getBoundingClientRect();
  $('#edge').dispatchEvent(new PointerEvent('pointermove', { clientX: last.x + 1, bubbles: true }));
  out.card = [$('.edge-card').classList.contains('shown'), $('.edge-card .edge-note').textContent];
  $('#edge').dispatchEvent(new PointerEvent('pointerleave'));
  out.cardLeft = $('.edge-card').classList.contains('shown');
  visit('#from=2026-03-01');
  visit('#from=2026-03-01&view=activity');
  check();
  out.streaks = text('#activity dd').slice(0, 3);
  const cells = all('#calendar rect');
  out.calendar = [cells.length, lit('#calendar')];
  out.levels = cells.slice(-7).map(c => c.classList[0]);
  out.trend = [all('#trend rect').length, lit('#trend')];
  out.hours = [all('#hours rect').length, lit('#hours')];

  visit('#from=2026-03-01&to=2026-03-02');
  click('[data-metric=turns]');
  out.turnTicks = text('#usage .tick').filter(v => /[.,]/.test(v));
  visit('#from=2026-03-01');
  click('[data-metric=tokens]');
  click('[data-stack=provider]');
  out.sources = text('#usage-legend bdi');
  click('[data-stack=model]');

  visit('#from=2026-03-01&to=2026-03-03&view=activity');
  out.pastStreaks = text('#activity dd').slice(0, 3);
  visit('#model=gemini-3-pro');
  click('[data-metric=cost]');
  out.unpriced = [$('#cost').textContent, $('#saved').textContent, $('#models .value').textContent];
  click('[data-metric=tokens]');
  visit('#model=gemini-3.1-pro&view=cache');
  check();
  out.misses = text('#context-stats dd')[3];

  out.filters = {};
  for (const hash of ['#provider=toString', '#from=2026-02-31&to=x', '#project=nope&model=nope', '#provider=claude&project=%2Fdev%2Ftide', '#provider=antigravity&project=%2Fdev%2Ftide', '#mintmark', '#']) {
    visit(hash);
    out.filters[hash] = filters();
  }
  out.hashless = $('#total').textContent;
  click('#projects button');
  out.clicked = [filters(), $('#projects button').getAttribute('aria-pressed'), decodeURIComponent(location.hash), text('#chip-list bdi')];
  click('#chip-list .chip');
  out.removed = [filters(), location.hash];
  choose('provider', 2);
  out.switched = filters();
  visit(location.hash + '&view=cache');
  click('#comparison [aria-pressed=true]');
  out.released = filters();
  visit('#');
  $('#project').click();
  out.options = text('#project-menu .label').length;
  $('#project-menu .option:nth-child(2)').click();
  out.chosen = [filters(), $('#project .value-label').textContent, $('#project-menu').matches(':popover-open')];
  $('#reset').click();
  $('#range').click();
  click('[data-days="7"]');
  out.preset = [filters(), $('#range-popover').matches(':popover-open')];
  $('#range').click();
  for (const day of ['2026-03-04', '2026-03-02']) $('[data-day="' + Date.parse(day) / 864e5 + '"]').click();
  out.picked = filters();
  for (const value of ['2026-02-31', '2026-03-06']) {
    $('#from').value = value;
    $('#from').dispatchEvent(new Event('change'));
    (out.typed ??= []).push(filters());
  }
  $('#reset').click();
  out.native = all('select, input[type=date], main [title]').length;
  out.dialog = [$('#mintmark').open];
  $('#share').click();
  out.dialog.push($('#mintmark').open, $('#card-name').textContent);
  $('#mintmark .close').click();
  out.dialog.push($('#mintmark').open);
  visit('#period=all&view=sessions');
  $('#filter').value = '<IMG';
  $('#filter').dispatchEvent(new Event('input'));
  out.found = $('#session-count').textContent;
  click('#session-list tbody tr');
  out.detail = text('#drawer .pairs bdi');
  check();
  for (const e of all('[data-tip]')) e.dispatchEvent(new PointerEvent('pointermove', { bubbles: true }));
  out.images = all('img').filter(i => !i.src.startsWith('data:')).length;
} catch (error) { out.errors.push(String(error)); }
setTimeout(() => {
  out.injected = window.injected || 0;
  const result = document.createElement('pre');
  result.id = 'result';
  result.textContent = JSON.stringify(out);
  document.body.append(result);
});`

// The charts, streaks, and filters exist only in the script of the report.
func TestReportPage(t *testing.T) {
	if testing.Short() {
		t.Skip("starts a browser")
	}
	browser, err := findBrowser()
	if err != nil {
		t.Skip(err)
	}
	for _, lang := range i18n.Codes() {
		t.Run(lang, func(t *testing.T) {
			t.Parallel()
			d := pageData(t, lang)
			l := d.Locale
			var page bytes.Buffer
			if err := web.ReportHTML(&page, d); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "report.html")
			if err := os.WriteFile(path, page.Bytes(), 0o600); err != nil {
				t.Fatal(err)
			}
			var got map[string]any
			runScript(t, browser, path, "", pageScript, &got)

			// Each session must show the same numbers as in Go.
			var rows [][]string
			for _, s := range d.Sessions {
				title := d.Providers[0].Title
				if s.Provider == "claude" {
					title = d.Providers[1].Title
				}
				parts := strings.FieldsFunc(s.Project, func(r rune) bool { return r == '/' || r == '\\' })
				folder := []rune(parts[len(parts)-1])
				if len(folder) > 32 {
					folder = append(folder[:31], '…')
				}
				rows = append(rows, []string{
					string(folder) + s.ID[:8], l.Time(s.LastActiveAt), title, s.Turns[0].Model, l.Number(int64(len(s.Turns))), l.Short(s.PeakContext),
					l.Percent(analytics.CacheHitPercent(s.Usage)), l.Short(s.Usage.Total()), l.Cost(s.Cost),
				})
			}
			number := func(n int64) string { return l.Number(n) }
			days := func(n int) string { return l.Count(n, l.Text.Day) }
			// The session of the year before is not part of the last 30 days.
			recent := number(d.Summary.Usage.Total() - 10)
			const month = "|||2026-02-07|"
			for name, want := range map[string]any{
				"errors": []string{}, "injected": 0, "images": 0, "overflow": []string{}, "unnamed": []string{},
				"opened": []string{month, recent}, "rows": rows, "partial": l.Cost(d.Summary.Cost), "weeks": 53,
				"streaks": []string{number(5), days(2), days(3)}, "pastStreaks": []string{number(3), days(0), days(3)},
				// One bar for each day up to today. The seventh stacks two models.
				"streaksDays": []int{1, 1, 1, 0, 0, 1, 2, 0}, "series": []string{"s0", "s1", "s2", "s3"},
				"legend":   []string{"claude-sonnet-5-6", "claude-opus-5-6", "gemini-3.8-flash", l.Text.Cards.Others},
				"calendar": []int{53 * 7, 6}, "levels": []string{"h1", "h4", "h0", "h0", "h1", "h1", "h0"},
				"edge":     []any{120, "h4", "h1", "h4", "h0", "h0", "h1", "h1"},
				"edgeKept": true, "card": []any{true, "tide · " + l.Count(2, l.Text.Turn)}, "cardLeft": false,
				"trend": []int{3 * 30, 5}, "hours": []int{7 * 24, 5}, "turnTicks": []string{}, "sources": []string{"Antigravity", "Claude Code"},
				"unpriced": []string{l.Isolate("n/a"), l.Isolate("n/a"), l.Isolate("n/a")}, "misses": number(1),
				"filters": map[string]string{
					"#provider=toString": month, "#from=2026-02-31&to=x": month, "#project=nope&model=nope": month,
					"#provider=claude&project=%2Fdev%2Ftide":      "claude" + month + " active",
					"#provider=antigravity&project=%2Fdev%2Ftide": "antigravity|/dev/tide||2026-02-07| active",
					"#mintmark": "antigravity|/dev/tide||2026-02-07| active", "#": month,
				},
				"hashless": recent, "clicked": []any{"|/dev/app||2026-02-07| active", "true", "#project=/dev/app", []string{"app"}},
				"removed": []string{month, ""}, "switched": "claude" + month + " active", "released": month, "options": 5,
				"chosen": []any{"|/dev/app||2026-02-07| active", "app", false}, "preset": []any{"|||2026-03-02|", false},
				"picked": "|||2026-03-02|2026-03-04",
				"typed":  []string{"|||2026-03-02|2026-03-04", "|||2026-03-04|2026-03-06"},
				"native": 0, "dialog": []any{false, true, l.Text.Cards.ShareKicker, false}, "found": number(1), "detail": []string{hostile, hostile},
			} {
				wantJSON, err := json.Marshal(want)
				if err != nil {
					t.Fatal(err)
				}
				gotJSON, err := json.Marshal(got[name])
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(gotJSON, wantJSON) {
					t.Errorf("%s\n got %s\nwant %s", name, gotJSON, wantJSON)
				}
			}
		})
	}
}
