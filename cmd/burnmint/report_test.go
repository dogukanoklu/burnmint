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
	"regexp"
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
	element := regexp.MustCompile(`id="(total|cost|saved|hit|session-count)"[^>]*>([^<]*)<`)
	stat := regexp.MustCompile(`<dt>([^<]*)</dt><dd[^>]*>([^<]*)</dd>`)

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
				l.Text.Turn.Other: l.Number(int64(sum.Turns)), l.Text.PeakContext: l.Short(sum.PeakContext),
				l.Text.CacheMisses: l.Number(int64(sum.CacheMisses)), l.Text.Output: l.Short(sum.Usage.OutputTokens),
				l.Text.ActiveDays: l.Number(int64(len(sum.Days))),
			}

			dir := t.TempDir()
			path := filepath.Join(dir, "report.html")
			if code := run(t.Context(), strings.Fields("report --lang "+tt.lang+" "+fixtureLogs+" -o "+path), io.Discard, io.Discard); code != exitOK {
				t.Fatalf("report: exit code %d", code)
			}
			page := html.UnescapeString(loadPage(t, browser, path, tt.hash))
			got := map[string]string{}
			for _, m := range element.FindAllStringSubmatch(page, -1) {
				got[m[1]] = m[2]
			}
			_, activity, _ := strings.Cut(page, `id="activity"`)
			activity, _, _ = strings.Cut(activity, `</dl>`)
			_, metrics, _ := strings.Cut(page, `id="metrics"`)
			for _, m := range stat.FindAllStringSubmatch(activity+metrics, -1) {
				if _, ok := got[m[1]]; !ok {
					got[m[1]] = m[2]
				}
			}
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
	add("antigravity", "/dev/tide", day(3, 7), "gemini-3.5-flash", model.Usage{InputTokens: 3250})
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
const filters = () => [$('#controls [data-provider][aria-pressed=true]')?.dataset.provider, $('#project').value, $('#model').value, $('#from').value, $('#to').value].join('|')
  + ($('#reset').hidden ? '' : ' active') + ($('#analysis').hidden ? ' empty' : '');
const click = selector => { const e = $(selector); e.dispatchEvent(new MouseEvent('click', { bubbles: true })); };
const lit = selector => all(selector + ' rect').filter(r => !r.classList.contains('h0')).length;
const out = { errors: [] };
addEventListener('error', event => out.errors.push(event.message));
try {
  out.rows = all('#sessions > tbody > tr:first-child').map(row => [...row.children].map(c => c.textContent));
  out.weeks = all('#usage .day').length;
  out.weekly = $('#usage-title').textContent;
  out.partial = $('#cost').textContent;
  out.overflow = document.documentElement.scrollWidth > innerWidth;
  out.unnamed = all('button, a, input, select').filter(e => !(e.textContent.trim() || e.getAttribute('aria-label') || e.labels?.length || e.querySelector('img[alt]'))).map(e => e.outerHTML.slice(0, 80));

  visit('#from=2026-03-01');
  out.daily = $('#usage-title').textContent;
  out.streaks = text('#activity dd').slice(0, 3);
  out.days = all('#usage .day').map(g => g.querySelectorAll('path').length);
  out.series = [...new Set(all('#usage .day path').map(p => p.getAttribute('class')))].sort();
  out.legend = text('#usage-legend bdi');
  const cells = all('#calendar rect');
  out.calendar = [cells.length, lit('#calendar'), Number(cells.at(-1).getAttribute('y'))];
  out.levels = cells.slice(-7).map(c => c.classList[0]);
  const grooves = all('#edge i').map(i => i.className);
  out.edge = [grooves.length, ...grooves.slice(-7)];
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

  visit('#from=2026-03-01&to=2026-03-03');
  out.pastStreaks = text('#activity dd').slice(0, 3);
  visit('#model=gemini-3.5-flash');
  out.unpriced = [$('#cost').textContent, $('#saved').textContent, text('#models .note')[0]];
  visit('#model=gemini-3.1-pro');
  out.misses = text('#context-stats dd')[3];

  out.filters = {};
  for (const hash of ['#provider=toString', '#from=2026-02-31&to=x', '#project=nope&model=nope', '#provider=claude&project=%2Fdev%2Ftide', '#provider=antigravity&project=%2Fdev%2Ftide', '#mintmark', '#']) {
    visit(hash);
    out.filters[hash] = filters();
  }
  out.hashless = $('#total').textContent;
  click('#projects button');
  out.clicked = [filters(), $('#projects button').getAttribute('aria-pressed'), decodeURIComponent(location.hash)];
  click('#controls [data-provider=antigravity]');
  out.switched = filters();
  click('#comparison [aria-pressed=true]');
  out.released = filters();
  $('#project').click();
  out.options = text('#project-menu .label').length;
  $('#project-menu .option:nth-child(2)').click();
  out.chosen = [filters(), $('#project').textContent, $('#project-menu').matches(':popover-open')];
  $('#reset').click();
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
  $('#filter').value = '<IMG';
  $('#filter').dispatchEvent(new Event('input'));
  out.found = $('#session-count').textContent;
  click('#sessions .toggle');
  out.detail = text('#sessions .detail .pairs bdi');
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
			document := strings.Replace(page.String(), "</body>", "<script>{"+pageScript+"}</script></body>", 1)
			if err := os.WriteFile(path, []byte(document), 0o600); err != nil {
				t.Fatal(err)
			}
			content := loadPage(t, browser, path, "")
			_, result, found := strings.Cut(content, `<pre id="result">`)
			result, _, _ = strings.Cut(result, "</pre>")
			var got map[string]any
			if err := json.Unmarshal([]byte(html.UnescapeString(result)), &got); !found || err != nil {
				t.Fatalf("no result (%v)", err)
			}

			// Each session must show the same numbers as in Go.
			var rows [][]string
			for _, s := range d.Sessions {
				title := d.Providers[0].Title
				if s.Provider == "claude" {
					title = d.Providers[1].Title
				}
				rows = append(rows, []string{
					"", l.Time(s.LastActiveAt), s.ID[:8], title, s.Project, l.Number(int64(len(s.Turns))), l.Short(s.PeakContext),
					l.Percent(analytics.CacheHitPercent(s.Usage)), l.Number(int64(s.CacheMisses)), l.Number(0), l.Short(s.Usage.Total()), l.Cost(s.Cost),
				})
			}
			number := func(n int64) string { return l.Number(n) }
			days := func(n int) string { return l.Count(n, l.Text.Day) }
			for name, want := range map[string]any{
				"errors": []string{}, "injected": 0, "images": 0, "overflow": false, "unnamed": []string{},
				"rows": rows, "partial": l.Cost(d.Summary.Cost), "weekly": l.Text.WeeklyUsage, "weeks": 53, "daily": l.Text.DailyUsage,
				"streaks": []string{number(5), days(2), days(3)}, "pastStreaks": []string{number(3), days(0), days(3)},
				// Every day is one bar on a hover area. The last one stacks two models.
				"days": []int{1, 1, 1, 0, 0, 1, 2}, "series": []string{"s0", "s1", "s2", "s3"},
				"legend":   []string{"claude-sonnet-5-6", "claude-opus-5-6", "gemini-3.8-flash", "gemini-3.1-pro, gemini-3.5-flash, " + hostile},
				"calendar": []int{29*7 + 6, 5, 20 + 5*15}, "levels": []string{"h4", "h1", "h4", "h0", "h0", "h1", "h1"},
				"edge":  []any{120, "h4", "h1", "h4", "h0", "h0", "h1", "h1"},
				"trend": []int{3 * 30, 5}, "hours": []int{7 * 24, 5}, "turnTicks": []string{}, "sources": []string{"Antigravity", "Claude Code"},
				"unpriced": []string{l.Isolate("n/a"), l.Isolate("n/a"), l.Isolate("n/a")}, "misses": number(1),
				"filters": map[string]string{
					"#provider=toString": "||||", "#from=2026-02-31&to=x": "||||", "#project=nope&model=nope": "||||",
					"#provider=claude&project=%2Fdev%2Ftide":      "claude|||| active",
					"#provider=antigravity&project=%2Fdev%2Ftide": "antigravity|/dev/tide||| active",
					"#mintmark": "antigravity|/dev/tide||| active", "#": "||||",
				},
				"hashless": number(d.Summary.Usage.Total()), "clicked": []string{"|/dev/app||| active", "true", "#project=/dev/app"},
				"switched": "antigravity|||| active", "released": "||||", "options": 5,
				"chosen": []any{"|/dev/app||| active", "app", false}, "picked": "|||2026-03-02|2026-03-04 active",
				"typed":  []string{"|||2026-03-02|2026-03-04 active", "|||2026-03-04|2026-03-06 active"},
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
