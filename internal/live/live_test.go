package live

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dogukanoklu/burnmint/internal/analytics"
	"github.com/dogukanoklu/burnmint/internal/limits"
	"github.com/dogukanoklu/burnmint/internal/model"
	"github.com/dogukanoklu/burnmint/internal/pricing"
	"github.com/dogukanoklu/burnmint/internal/provider"
	"github.com/dogukanoklu/burnmint/internal/render/i18n"
	"github.com/dogukanoklu/burnmint/internal/render/web"
)

// fakeProvider serves the turns of each path from memory and counts parses.
type fakeProvider struct {
	provider.Provider
	turns  map[string]int
	parses atomic.Int64
}

func (p *fakeProvider) ParseFile(path string, _ provider.ParseOptions) (model.Session, error) {
	p.parses.Add(1)
	n, ok := p.turns[path]
	if !ok {
		return model.Session{}, errors.New("damaged " + path)
	}
	s := model.Session{ID: path, Provider: "fake", Project: "/dev/" + path, LastActiveAt: time.Unix(int64(n), 0)}
	for range n {
		s.AddTurn(model.Turn{Timestamp: s.LastActiveAt, Model: "claude-opus-5-6", Usage: model.Usage{OutputTokens: 1}})
	}
	return s, nil
}

// logs is a folder of logs that tests can change.
type logs struct {
	fake    *fakeProvider
	files   []provider.File
	skipped int
}

func newLogs() *logs { return &logs{fake: &fakeProvider{turns: make(map[string]int)}} }

// set makes the log at path have n turns, or damages it if n is negative.
func (l *logs) set(path string, n int) {
	l.remove(path)
	l.files = append(l.files, provider.File{Provider: l.fake, Path: path, ModTime: time.Now(), Size: int64(n)})
	if n >= 0 {
		l.fake.turns[path] = n
	}
}

func (l *logs) remove(path string) {
	l.files = slices.DeleteFunc(l.files, func(f provider.File) bool { return f.Path == path })
	delete(l.fake.turns, path)
}

func (l *logs) store() *Store {
	return NewStore(Config{
		Discover: func() ([]provider.File, error) { return l.files, nil },
		Prices:   pricing.Default(),
		Skipped:  func(error) { l.skipped++ },
	})
}

func TestStore(t *testing.T) {
	l := newLogs()
	s := l.store()
	poll := func(step string, version, parses int64, want string) {
		t.Helper()
		if err := s.Poll(t.Context()); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, session := range s.Sessions() {
			got = append(got, session.ID+":"+strconv.Itoa(len(session.Turns)))
		}
		if s.Version() != version || l.fake.parses.Load() != parses || strings.Join(got, " ") != want {
			t.Errorf("%s: version %d, %d parses, sessions %v; want %d, %d, %s", step, s.Version(), l.fake.parses.Load(), got, version, parses, want)
		}
	}
	poll("no logs", 0, 0, "")
	l.set("a", 2)
	l.set("b", 3)
	l.set("empty", 0)
	poll("first logs", 1, 3, "b:3 a:2")
	poll("unchanged", 1, 3, "b:3 a:2")
	l.set("a", 4)
	poll("one changed", 2, 4, "a:4 b:3")
	if sessions := s.Sessions(); sessions[0].Changed != 2 || sessions[1].Changed != 1 {
		t.Errorf("changed in %d and %d, want 2 and 1", sessions[0].Changed, sessions[1].Changed)
	}
	l.set("empty", -1)
	l.set("b", -1)
	poll("damaged", 2, 6, "a:4 b:3")
	poll("still damaged", 2, 6, "a:4 b:3")
	if l.skipped != 2 {
		t.Errorf("skipped %d logs, want 2", l.skipped)
	}
	key := s.Sessions()[1].Key
	l.remove("b")
	poll("removed", 3, 6, "a:4")
	if got := s.Removed(2); !slices.Equal(got, []int{key}) || len(s.Removed(3)) != 0 {
		t.Errorf("removed %v since 2 and %v since 3, want only %d since 2", got, s.Removed(3), key)
	}
}

func TestStoreSkipsOldLogs(t *testing.T) {
	l := newLogs()
	l.set("a", 1)
	s := l.store()
	s.config.Options.Since = time.Now().Add(time.Hour)
	if err := s.Poll(t.Context()); err != nil || l.fake.parses.Load() != 0 {
		t.Errorf("%d parses, error %v; want none", l.fake.parses.Load(), err)
	}
}

func TestServer(t *testing.T) {
	l := newLogs()
	l.set("a", 1)
	l.set("b", 2)
	prices := pricing.Default()
	s, err := Listen(l.store(), time.Second, []int{0}, func(sessions []analytics.SessionStats) web.Data {
		d := web.Data{
			Sessions: sessions, Summary: analytics.Summarize(sessions, prices, time.UTC), Prices: prices,
			Generated: time.Now(), Location: time.UTC, Locale: i18n.English,
		}
		if len(sessions) > 0 {
			d.Providers = []web.Provider{{Name: "fake", Title: "Fake"}}
		}
		return d
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx) }()

	get := func(path, host string) (int, string) {
		t.Helper()
		s.mu.Lock()
		s.polled = time.Time{}
		s.mu.Unlock()
		r, err := http.NewRequest(http.MethodGet, path, nil)
		if err != nil {
			t.Fatal(err)
		}
		r.Host = host
		response, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		return response.StatusCode, string(body)
	}
	for address, host := range map[string]string{
		s.URL(): "evil.example", s.URL() + "data?since=0": "evil.example:" + strconv.Itoa(s.Port()), s.URL() + "other": "",
	} {
		if code, _ := get(address, host); code != http.StatusNotFound {
			t.Errorf("%s with host %q: status %d, want 404", address, host, code)
		}
	}
	for _, path := range []string{"data?since=1", "data?since=1&run=old", "cards?run=old"} {
		if code, _ := get(s.URL()+path, ""); code != http.StatusConflict {
			t.Errorf("%s: status %d, want 409 for a page of another run", path, code)
		}
	}
	if code, _ := get(s.URL(), "localhost:"+strconv.Itoa(s.Port())); code != http.StatusOK {
		t.Errorf("localhost: status %d, want 200", code)
	}
	if code, page := get(s.URL(), ""); code != http.StatusOK || !strings.Contains(page, `id="live"`) || !strings.Contains(page, "connect-src 'self'") {
		t.Errorf("page: status %d, or no live switch", code)
	}

	type update struct {
		Version  int64
		Sessions []struct{ ID string }
		Removed  []int
	}
	changes := func(since int64) (int, update) {
		t.Helper()
		code, body := get(s.URL()+"data?run="+s.run+"&since="+strconv.FormatInt(since, 10), "")
		var u update
		if code == http.StatusOK {
			if err := json.Unmarshal([]byte(body), &u); err != nil {
				t.Fatal(err)
			}
		}
		return code, u
	}
	if code, _ := changes(1); code != http.StatusNoContent {
		t.Errorf("without changes: status %d, want 204", code)
	}
	l.set("a", 5)
	if _, u := changes(1); u.Version != 2 || len(u.Sessions) != 1 || u.Sessions[0].ID != "a" {
		t.Errorf("after a change: %+v, want only session a", u)
	}
	l.remove("b")
	if _, u := changes(2); u.Version != 3 || len(u.Sessions) != 0 || len(u.Removed) != 1 {
		t.Errorf("after a removal: %+v", u)
	}
	if code, body := get(s.URL()+"cards?run="+s.run, ""); code != http.StatusOK || !strings.Contains(body, "data:image/svg+xml") {
		t.Errorf("cards: status %d, or no images", code)
	}
	l.remove("a")
	if code, u := changes(3); code != http.StatusOK || len(u.Removed) != 1 {
		t.Errorf("without sessions: status %d, %+v", code, u)
	}
	if code, _ := get(s.URL(), ""); code != http.StatusServiceUnavailable {
		t.Errorf("page without sessions: status %d, want 503", code)
	}

	cancel()
	if err := <-done; err != nil {
		t.Errorf("Serve = %v after it was canceled", err)
	}
}

// limiterFunc is a provider.Limiter for tests.
type limiterFunc func(context.Context) ([]model.LimitPool, error)

func (f limiterFunc) Limits(ctx context.Context) ([]model.LimitPool, error) { return f(ctx) }

func TestServerLimits(t *testing.T) {
	l := newLogs()
	l.set("a", 1)
	var asked atomic.Int64
	stopped := make(chan struct{})
	tracker := limits.NewTracker([]limits.Source{{Name: "fake", Title: "Fake", Limiter: limiterFunc(func(ctx context.Context) ([]model.LimitPool, error) {
		asked.Add(1)
		<-ctx.Done() // a tool that does not answer
		close(stopped)
		return nil, ctx.Err()
	})}})
	s, err := Listen(l.store(), time.Second, []int{0}, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.FollowLimits(tracker, true) // as with --since
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx) }()

	get := func(query string) (int, string) {
		t.Helper()
		response, err := http.Get(s.URL() + "limits" + query)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		return response.StatusCode, string(body)
	}
	if code, _ := get("?run=old"); code != http.StatusConflict || asked.Load() != 0 {
		t.Errorf("page of another run: status %d after %d requests, want 409 after none", code, asked.Load())
	}
	// The page does not wait for the tools.
	if code, body := get("?run=" + s.run); code != http.StatusOK || !strings.Contains(body, `"Pending":true,"Filtered":true`) {
		t.Errorf("limits: status %d, %s", code, body)
	}

	cancel()
	if err := <-done; err != nil {
		t.Errorf("Serve = %v after it was canceled", err)
	}
	select {
	case <-stopped:
	default:
		t.Error("a tool outlived the server")
	}
}

// A log can be locked for a moment without changing afterwards.
func TestStoreRetries(t *testing.T) {
	l := newLogs()
	l.set("a", -1)
	s := l.store()
	poll := func(step string, parses int64, sessions int) {
		t.Helper()
		if err := s.Poll(t.Context()); err != nil {
			t.Fatal(err)
		}
		if l.fake.parses.Load() != parses || len(s.Sessions()) != sessions || l.skipped != 1 {
			t.Errorf("%s: %d parses, %d sessions, %d warnings; want %d, %d, 1", step, l.fake.parses.Load(), len(s.Sessions()), l.skipped, parses, sessions)
		}
	}
	poll("locked", 1, 0)
	poll("too early", 1, 0)
	s.entries["a"].retryAt = time.Time{}
	poll("still locked", 2, 0)
	if delay := s.entries["a"].delay; delay != 2*firstRetry {
		t.Errorf("delay = %v, want it doubled", delay)
	}
	l.fake.turns["a"] = 3
	s.entries["a"].retryAt = time.Time{}
	poll("readable", 3, 1)
	poll("unchanged", 3, 1)
}

func TestStoreCanceled(t *testing.T) {
	l := newLogs()
	l.set("a", 1)
	s := l.store()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := s.Poll(ctx); !errors.Is(err, context.Canceled) || l.fake.parses.Load() != 0 || l.skipped != 0 {
		t.Errorf("canceled: error %v, %d parses, %d warnings", err, l.fake.parses.Load(), l.skipped)
	}
	if err := s.Poll(t.Context()); err != nil || len(s.Sessions()) != 1 {
		t.Errorf("next poll: error %v, %d sessions; want the one left out", err, len(s.Sessions()))
	}
}
