package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dogukanoklu/burnmint/internal/limits"
	"github.com/dogukanoklu/burnmint/internal/model"
	"github.com/dogukanoklu/burnmint/internal/provider"
	"github.com/dogukanoklu/burnmint/internal/provider/claude"
)

// limiterFunc stands in for an installed tool, so that tests start none.
type limiterFunc func(context.Context) ([]model.LimitPool, error)

func (f limiterFunc) Limits(ctx context.Context) ([]model.LimitPool, error) { return f(ctx) }

func fakeLimits(pools []model.LimitPool, err error) []limits.Source {
	return []limits.Source{{Name: "claude", Title: "Claude Code", Limiter: limiterFunc(
		func(context.Context) ([]model.LimitPool, error) { return pools, err })}}
}

func TestLimitsCommand(t *testing.T) {
	pools := []model.LimitPool{{Plan: "Pro", FetchedAt: time.Now(), Windows: []model.LimitWindow{
		{Kind: model.WindowFiveHours, Used: 32, ResetsAt: time.Now().Add(3 * time.Hour)},
	}}}
	for _, c := range []struct {
		name, args string
		sources    []limits.Source
		want       []string // of the output
		warning    string
		err        error
	}{
		{name: "table", args: "limits", sources: fakeLimits(pools, nil), want: []string{"Claude Code", "Pro", "5h", "32%", "resets"}},
		{name: "JSON", args: "limits --json", sources: fakeLimits(pools, nil), want: []string{`"window": "5h"`, `"used_pct": 32`, `"plan": "Pro"`}},
		{name: "old values", args: "limits", sources: fakeLimits(pools, errors.New("offline")), want: []string{"32%"}, warning: "offline"},
		{name: "failed", args: "limits", sources: fakeLimits(nil, errors.New("offline")), warning: "offline", err: errNoLimits},
		{name: "no tool", args: "limits", sources: fakeLimits(nil, provider.ErrNoTool), err: errNoLimits},
	} {
		cfg, err := parseArgs(strings.Fields(c.args + " --no-color"))
		if err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		err = (&app{config: cfg, limiters: c.sources, stdout: &stdout, stderr: &stderr}).run(t.Context())
		if !errors.Is(err, c.err) {
			t.Errorf("%s: error = %v, want %v", c.name, err, c.err)
		}
		for _, want := range c.want {
			if !strings.Contains(stdout.String(), want) {
				t.Errorf("%s: output lacks %q:\n%s", c.name, want, &stdout)
			}
		}
		if !strings.Contains(stderr.String(), c.warning) || c.warning == "" && stderr.Len() > 0 {
			t.Errorf("%s: warnings = %q, want %q", c.name, &stderr, c.warning)
		}
	}
}

// The tools contact their vendors, so they run only when the user said so.
func TestLiveLimits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	live := func(args string) (wanted, hinted bool) {
		t.Helper()
		cfg, err := parseArgs(strings.Fields(args))
		if err != nil {
			t.Fatal(err)
		}
		a := &app{config: cfg, settings: path, limiters: fakeLimits(nil, nil), stderr: io.Discard}
		sources, unchosen := a.liveLimits()
		return len(sources) > 0, unchosen
	}
	set := func(args string) {
		t.Helper()
		cfg, err := parseArgs(strings.Fields(args))
		if err != nil {
			t.Fatal(err)
		}
		if err := (&app{config: cfg, settings: path, stdout: io.Discard, stderr: io.Discard}).run(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	// Only a user who has not chosen yet is told about the setting.
	check := func(when, args string, want, hint bool) {
		t.Helper()
		if got, hinted := live(args); got != want || hinted != hint {
			t.Errorf("%s: %q asks for limits: %v, hint %v; want %v, %v", when, args, got, hinted, want, hint)
		}
	}
	check("by default", "live", false, true)
	check("by default", "live --limits", true, false)
	check("by default", "live --limits=false", false, false)
	set("config set limits on")
	check("set on", "live", true, false)
	check("set on", "live --limits=false", false, false)
	set("config set limits off")
	check("set off", "live", false, false)
	set("config set limits on")
	set("config unset limits")
	check("unset", "live", false, true)

	if _, err := parseArgs(strings.Fields("report --limits")); err == nil {
		t.Error("a report file takes no --limits")
	}
	for _, args := range []string{"limits --since 7d", "limits -p", "limits --model opus"} {
		if _, err := parseArgs(strings.Fields(args)); err == nil || !strings.Contains(err.Error(), "not read from logs") {
			t.Errorf("%s: error = %v, want a refusal of a flag about logs", args, err)
		}
	}
}

// limitScript opens the list of limits and turns the warnings on, once without
// and once with the notifications of the system.
const limitScript = `
const $ = selector => document.querySelector(selector);
const until = async (name, test) => {
  for (let i = 0; i < 200; i++) { if (test()) return; await new Promise(done => setTimeout(done, 50)); }
  throw new Error('timeout: ' + name);
};
const shown = () => $('#limits-toast').classList.contains('shown');
const out = { errors: [], sent: [] };
addEventListener('error', event => out.errors.push(event.message));
(async () => {
  try {
    await until('meter', () => $('#limits .limit-slot'));
    out.header = [...$('#limits').querySelectorAll('b')].map(b => b.textContent.replace(/[\u2066\u2069]/g, ''));
    out.title = document.title.replace(/[\u2066\u2069]/g, '').split(' ')[0];

    $('#limits').click();
    await until('list', () => $('#limits-popover .limit-info'));
    $('#limits-popover .limit-info').click();
    out.details = !!$('.limit-details');

    Object.defineProperty(Notification, 'permission', { configurable: true, get: () => 'denied' });
    $('[data-focus="notify"]').click();
    out.card = [shown()];
    $('#limits-popover').hidePopover();
    await until('card', shown);
    out.card.push(shown());

    window.Notification = class {
      static permission = 'granted';
      constructor(title) { out.sent.push(title); }
      addEventListener() {}
    };
    $('#limits').click();
    await until('list again', () => $('#limits-popover').matches(':popover-open') && $('[data-focus="notify"]'));
    $('[data-focus="notify"]').click();
    $('[data-focus="notify"]').click();
    $('[data-focus="auto"]').click(); // draws again, which must not warn again
    out.card.push(shown());
    out.sent = out.sent.length;

    // What another page of this address chooses is followed.
    const kept = JSON.parse(localStorage.getItem('burnmint-limits'));
    localStorage.setItem('burnmint-limits', JSON.stringify({ ...kept, notify: false }));
    dispatchEvent(new StorageEvent('storage', { key: 'burnmint-limits' }));
    out.followed = $('[data-focus="notify"]').getAttribute('aria-pressed');
    out.wide = document.documentElement.scrollWidth > innerWidth;
  } catch (error) { out.errors.push(String(error)); }
  await fetch('/test/result', { method: 'POST', body: JSON.stringify(out) });
})();`

func TestLiveLimitsPage(t *testing.T) {
	if testing.Short() {
		t.Skip("starts a browser")
	}
	t.Parallel()
	browser, err := findBrowser()
	if err != nil {
		t.Skip(err)
	}
	cfg, err := parseArgs(strings.Fields("live --limits --lang en --port 0"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	sources := fakeLimits([]model.LimitPool{{Plan: "Pro", FetchedAt: now, Windows: []model.LimitWindow{
		{Kind: model.WindowFiveHours, Used: 94, ResetsAt: now.Add(2 * time.Hour)},
		{Kind: model.WindowWeekly, Used: 84, ResetsAt: now.Add(48 * time.Hour)},
	}}}, nil)
	root := filepath.Join("..", "..", "testdata", "claude", "projects")
	stdout, output := io.Pipe()
	a := &app{
		config: cfg, settings: filepath.Join(t.TempDir(), "config.json"), limiters: sources,
		providers: []provider.Provider{claude.New(root)}, stdout: output, stderr: io.Discard,
	}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	done := make(chan error, 1)
	go func() { done <- a.run(ctx) }()
	var address string
	if _, err := fmt.Fscanf(stdout, "Live report at %s", &address); err != nil {
		t.Fatal(err)
	}
	go func() { _, _ = io.Copy(io.Discard, stdout) }()
	target, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}

	body := browse(t, browser, target, limitScript, func(string) {})
	stop()
	if err := <-done; err != nil {
		t.Errorf("live = %v after it was stopped", err)
	}
	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("result %q: %v", body, err)
	}
	for name, want := range map[string]any{
		"errors": []any{}, "header": []any{"94%", "84%"}, "title": "94%", "details": true,
		// A card waits while the open list shows the same, and the system gets
		// one notification instead of a card.
		"card": []any{false, true, false}, "sent": 1., "followed": "false", "wide": false,
	} {
		if fmt.Sprint(got[name]) != fmt.Sprint(want) {
			t.Errorf("%s = %v, want %v", name, got[name], want)
		}
	}
}
