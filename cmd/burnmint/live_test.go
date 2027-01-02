package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dogukanoklu/burnmint/internal/pricing"
)

// liveScript follows a live report while the test changes the logs. The page
// reloads once, for a new source, and then continues with the second part.
const liveScript = `
const $ = selector => document.querySelector(selector);
const total = () => $('#total').textContent;
const ask = step => fetch('/test/' + step, { method: 'POST' });
const until = async (name, test) => {
  for (let i = 0; i < 200; i++) { if (test()) return; await new Promise(done => setTimeout(done, 50)); }
  throw new Error('timeout: ' + name);
};
const pause = ms => new Promise(done => setTimeout(done, ms));
const restarted = sessionStorage.restarted;
const out = JSON.parse(sessionStorage.out || '{"errors":[]}');
addEventListener('error', event => out.errors.push(event.message));
(async () => {
  try {
    if (restarted) {
      out.restarted = [$('#live').getAttribute('aria-pressed'), $('#live').classList.contains('lost')];
      await fetch('/test/result', { method: 'POST', body: JSON.stringify(out) });
      return;
    }
    if (!sessionStorage.out) {
      const before = total();
      const rows = () => document.querySelectorAll('#latest > li').length;
      out.rows = [rows()];
      const focused = $('#latest button');
      focused.focus();
      await ask('append');
      await until('update', () => total() !== before);
      const kept = document.activeElement !== focused && document.activeElement.matches('#latest button');
      const cards = () => [...document.querySelectorAll('#cards img')].map(i => i.src).join();
      const old = cards();
      $('#share').click();
      await until('cards', () => cards() !== old);
      $('#mintmark .close').click();

      $('#live').click();
      const paused = total();
      await ask('append');
      await pause(1500);
      out.paused = [total() === paused, $('#live').getAttribute('aria-pressed')];
      $('#latest button').click();
      $('#live').click();
      await until('resume', () => total() !== paused);
      out.open = [$('#drawer').open, kept];
      $('#drawer-close').click();

      $('#filters').click();
      $('#project').click();
      const waiting = total();
      await ask('append');
      await pause(1500);
      out.menu = [total() === waiting, $('#project-menu').matches(':popover-open')];
      $('#project-menu').hidePopover();
      $('#filters-popover').hidePopover();
      await until('closed menu', () => total() !== waiting);
      out.total = total();
      out.cost = $('#cost').textContent;
      out.turns = $('#turns-total').textContent;

      // A filter disappears with the last session of its project.
      location.hash = '#project=/dev/old';
      await until('filter', () => $('#project').value);
      await ask('remove');
      await until('removal', () => !$('#project').value);
      out.rows.push(rows());
      out.hash = location.hash;

      // At midnight, the last seven days move on.
      $('[data-days="7"]').click();
      const from = Date.parse($('#from').value);
      const clock = Date.now;
      Date.now = () => clock() + 864e5;
      await until('midnight', () => Date.parse($('#from').value) !== from);
      out.midnight = [(Date.parse($('#from').value) - from) / 864e5, $('[data-days="7"]').getAttribute('aria-pressed')];
      Date.now = clock;
      $('#reset').click();

      out.comparison = [!!$('#comparison')];
      sessionStorage.out = JSON.stringify(out);
      await ask('source');
      return;
    }
    out.comparison.push(!!$('#comparison'));
    await ask('stop');
    await until('lost connection', () => $('#live').classList.contains('lost'));
    out.lost = $('#live').textContent;
    sessionStorage.out = JSON.stringify(out);
    sessionStorage.restarted = 1;
    await ask('restart'); // the page reloads by itself
    return;
  } catch (error) { out.errors.push(String(error)); }
  await fetch('/test/result', { method: 'POST', body: JSON.stringify(out) });
})();`

func TestLivePage(t *testing.T) {
	if testing.Short() {
		t.Skip("starts a browser")
	}
	t.Parallel()
	browser, err := findBrowser()
	if err != nil {
		t.Skip(err)
	}
	root, gemini := t.TempDir(), t.TempDir()
	log := func(name string) string { return filepath.Join(root, "-dev-"+name, name+".jsonl") }
	for _, name := range []string{"old", "current"} {
		if err := os.Mkdir(filepath.Dir(log(name)), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	turns := 0
	add := func(path string) {
		turns++
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			t.Error(err)
			return
		}
		defer f.Close()
		// Recent turns, so that the page opens with everything on any date.
		at := time.Now().Add(time.Duration(turns-10) * time.Minute).UTC().Format(time.RFC3339)
		fmt.Fprintf(f, `{"type":"assistant","timestamp":%q,"message":{"id":"m%d","model":"claude-opus-5-6","content":[{"type":"tool_use","id":"t%d","name":"Tool%d"}],"usage":{"input_tokens":%d,"output_tokens":7}}}`+"\n",
			at, turns, turns, turns, 1000*turns)
	}
	add(log("old"))
	add(log("current"))

	args := "--logs claude=" + root + " --logs antigravity=" + gemini
	cfg, err := parseArgs(strings.Fields("live -i 0.5 --port 0 " + args))
	if err != nil {
		t.Fatal(err)
	}
	stdout, output := io.Pipe()
	settings := filepath.Join(t.TempDir(), "config.json") // not those of the user
	a := &app{config: cfg, settings: settings, providers: cfg.selectProviders(), stdout: output, stderr: io.Discard}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	ctxAgain, stopAgain := context.WithCancel(t.Context())
	defer stopAgain()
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

	var total, cost string
	body := browse(t, browser, target, liveScript, func(step string) {
		switch step {
		case "append":
			add(log("current"))
			b := &app{config: cfg, providers: cfg.selectProviders(), stderr: io.Discard, prices: pricing.Default()}
			data, err := b.webData(time.Now())
			if err != nil {
				t.Error(err)
				return
			}
			total, cost = data.Locale.Number(data.Summary.Usage.Total()), data.Locale.Cost(data.Summary.Cost)
		case "remove":
			if err := os.Remove(log("old")); err != nil {
				t.Error(err)
			}
		case "source":
			if err := os.CopyFS(gemini, os.DirFS(filepath.Join("..", "..", "testdata", "antigravity"))); err != nil {
				t.Error(err)
			}
		case "stop":
			stop()
		case "restart":
			if err := <-done; err != nil {
				t.Errorf("live = %v after it was stopped", err)
			}
			again, err := parseArgs(strings.Fields("live --port " + target.Port() + " " + args))
			if err != nil {
				t.Error(err)
			}
			b := &app{config: again, settings: settings, providers: again.selectProviders(), stdout: io.Discard, stderr: io.Discard}
			go func() { done <- b.run(ctxAgain) }()
		}
	})
	stop()
	stopAgain()
	if err := <-done; err != nil {
		t.Errorf("live = %v after it was stopped", err)
	}

	var got map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("result %q: %v", body, err)
	}
	for name, want := range map[string]any{
		"errors": []any{}, "open": []any{true, true}, "turns": "5", "paused": []any{true, "false"}, "menu": []any{true, true},
		"rows": []any{2., 1.}, "hash": "", "midnight": []any{1., "true"}, "comparison": []any{false, true}, "restarted": []any{"true", false}, "lost": cfg.locale.Text.Disconnected, "total": total, "cost": cost,
	} {
		if fmt.Sprint(got[name]) != fmt.Sprint(want) {
			t.Errorf("%s = %v, want %v", name, got[name], want)
		}
	}
}

// browse opens the report at target in browser, through a proxy that adds script
// to the page, and returns what the script posts to /test/result. Step handles
// its other requests to /test/.
func browse(t *testing.T, browser string, target *url.URL, script string, step func(name string)) []byte {
	t.Helper()
	result := make(chan []byte, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /test/{step}", func(_ http.ResponseWriter, r *http.Request) {
		if name := r.PathValue("step"); name != "result" {
			step(name)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		result <- body
	})
	mux.Handle("/", &httputil.ReverseProxy{
		Rewrite:      func(r *httputil.ProxyRequest) { r.SetURL(&url.URL{Scheme: target.Scheme, Host: target.Host}) },
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) { w.WriteHeader(http.StatusBadGateway) },
		ModifyResponse: func(r *http.Response) error {
			if !strings.HasPrefix(r.Header.Get("Content-Type"), "text/html") {
				return nil
			}
			page, err := io.ReadAll(r.Body)
			if err != nil {
				return err
			}
			document := strings.Replace(string(page), "</body>", "<script>{"+script+"}</script></body>", 1)
			r.Body = io.NopCloser(strings.NewReader(document))
			r.ContentLength = int64(len(document))
			r.Header.Set("Content-Length", fmt.Sprint(len(document)))
			return nil
		},
	})
	proxy := httptest.NewServer(mux)
	defer proxy.Close()

	profile := filepath.Join(t.TempDir(), "profile")
	defer removeTemp(profile)
	flags := append(slices.Clone(browserFlags), "--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1",
		"--window-size=1280,900", "--remote-debugging-port=0", "--user-data-dir="+profile, proxy.URL+target.Path)
	browserCtx, closeBrowser := context.WithTimeout(t.Context(), time.Minute)
	defer closeBrowser()
	cmd := exec.CommandContext(browserCtx, browser, flags...)
	cmd.WaitDelay = time.Second
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var body []byte
	select {
	case body = <-result:
	case <-browserCtx.Done():
		t.Error("the page sent no result")
	}
	closeBrowser()
	_ = cmd.Wait() // it was stopped
	return body
}
