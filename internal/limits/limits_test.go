package limits

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dogukanoklu/burnmint/internal/model"
	"github.com/dogukanoklu/burnmint/internal/provider"
)

// fakeLimiter answers with what it is set to and counts the requests.
type fakeLimiter struct {
	pools []model.LimitPool
	err   error
	calls atomic.Int64
	block chan struct{} // if set, an answer waits for it
}

func (f *fakeLimiter) Limits(context.Context) ([]model.LimitPool, error) {
	f.calls.Add(1)
	if f.block != nil {
		<-f.block
	}
	return f.pools, f.err
}

var start = time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)

// newTracker returns a tracker of one tool with a clock that the test moves.
func newTracker(f *fakeLimiter) (*Tracker, *time.Time) {
	now := start
	t := NewTracker([]Source{{Name: "fake", Title: "Fake", Limiter: f}})
	t.now = func() time.Time { return now }
	return t, &now
}

// A tool is asked again soon after it was used, and rarely otherwise.
func TestRefreshSchedule(t *testing.T) {
	f := &fakeLimiter{}
	tracker, now := newTracker(f)
	var used time.Time
	for _, step := range []struct {
		name  string
		after time.Duration // since the start
		used  time.Duration // since the start; zero leaves it
		calls int64
	}{
		{name: "first", calls: 1},
		{name: "used, but asked just now", after: 30 * time.Second, used: 20 * time.Second, calls: 1},
		{name: "used since it was asked", after: minGap, calls: 2},
		{name: "not used again", after: 5 * time.Minute, calls: 2},
		{name: "idle", after: minGap + idleGap, calls: 3},
	} {
		*now = start.Add(step.after)
		if step.used != 0 {
			used = start.Add(step.used)
		}
		tracker.Refresh(t.Context(), map[string]time.Time{"fake": used})
		tracker.Wait()
		if got := f.calls.Load(); got != step.calls {
			t.Errorf("%s: %d requests, want %d", step.name, got, step.calls)
		}
	}
}

// A refusal must be respected instead of retried.
func TestRefreshBacksOff(t *testing.T) {
	f := &fakeLimiter{err: errors.New("refused")}
	tracker, now := newTracker(f)
	ask := func() int64 {
		tracker.Refresh(t.Context(), map[string]time.Time{"fake": *now}) // always in use
		tracker.Wait()
		return f.calls.Load()
	}
	ask()
	for _, gap := range []time.Duration{minGap, 2 * minGap, 4 * minGap, 8 * minGap, maxGap, maxGap} {
		calls := f.calls.Load()
		*now = now.Add(gap - time.Second)
		if got := ask(); got != calls {
			t.Fatalf("asked again before %v passed", gap)
		}
		*now = now.Add(time.Second)
		if got := ask(); got != calls+1 {
			t.Fatalf("not asked after %v passed", gap)
		}
	}
	f.err = nil
	*now = now.Add(maxGap)
	calls := ask()
	*now = now.Add(minGap)
	if got := ask(); got != calls+1 {
		t.Error("the wait did not end with an answer")
	}
}

func TestRefreshStopsAfterBilled(t *testing.T) {
	f := &fakeLimiter{err: provider.ErrBilled}
	tracker, now := newTracker(f)
	for range 3 {
		tracker.Refresh(t.Context(), map[string]time.Time{"fake": *now})
		tracker.Wait()
		*now = now.Add(24 * time.Hour)
	}
	if got := f.calls.Load(); got != 1 {
		t.Errorf("%d requests after one that called a model, want 1", got)
	}
}

func TestReports(t *testing.T) {
	pool := model.LimitPool{Plan: "Pro", FetchedAt: start}
	f := &fakeLimiter{pools: []model.LimitPool{pool}, block: make(chan struct{})}
	tracker, now := newTracker(f)

	tracker.Refresh(t.Context(), nil)
	tracker.Refresh(t.Context(), nil) // one request at a time
	if reports, pending := tracker.Reports(); !pending || len(reports) != 0 {
		t.Errorf("before an answer: %+v, pending %v", reports, pending)
	}
	close(f.block)
	tracker.Wait()
	if reports, pending := tracker.Reports(); pending || len(reports) != 1 || reports[0].Title != "Fake" || len(reports[0].Pools) != 1 {
		t.Errorf("after an answer: %+v, pending %v", reports, pending)
	}
	if got := f.calls.Load(); got != 1 {
		t.Errorf("%d requests, want 1", got)
	}

	// A failure keeps the last known values, and is told once while it lasts.
	var warned []string
	tracker.Warn = func(title string, err error) { warned = append(warned, title+": "+err.Error()) }
	f.pools, f.err = nil, errors.New("offline")
	for range 2 {
		*now = now.Add(idleGap)
		tracker.Refresh(t.Context(), nil)
		tracker.Wait()
	}
	if want := []string{"Fake: offline"}; !slices.Equal(warned, want) {
		t.Errorf("warnings = %q, want %q", warned, want)
	}
	if reports, _ := tracker.Reports(); len(reports) != 1 || len(reports[0].Pools) != 1 || reports[0].Err == nil {
		t.Errorf("after a failure: %+v", reports)
	}
}

func TestAsk(t *testing.T) {
	missing := &fakeLimiter{err: provider.ErrNoTool}
	working := &fakeLimiter{pools: []model.LimitPool{{}}}
	reports := Ask(t.Context(), []Source{{"a", "A", missing}, {"b", "B", working}})
	if len(reports) != 1 || reports[0].Name != "b" {
		t.Errorf("reports = %+v, want only the installed tool", reports)
	}
}

// The tool and pool closest to a limit come first. A value from before a reset
// does not count.
func TestReportsOrder(t *testing.T) {
	pool := func(group string, used float64, left time.Duration) model.LimitPool {
		return model.LimitPool{Group: group, Windows: []model.LimitWindow{{Kind: model.WindowWeekly, Used: used, ResetsAt: time.Now().Add(left)}}}
	}
	source := func(name string, pools ...model.LimitPool) Source {
		return Source{name, name, &fakeLimiter{pools: pools}}
	}
	failed := Source{"failed", "failed", &fakeLimiter{err: errors.New("offline")}}
	reports := Ask(t.Context(), []Source{
		failed,
		source("reset", pool("", 99, -time.Hour)),
		source("low", pool("", 3, time.Hour)),
		source("high", pool("small", 10, time.Hour), pool("large", 80, time.Hour)),
	})
	var got []string
	for _, r := range reports {
		got = append(got, r.Name)
		for _, p := range r.Pools {
			got = append(got, p.Group)
		}
	}
	if want := []string{"high", "large", "small", "low", "", "reset", "", "failed"}; !slices.Equal(got, want) {
		t.Errorf("order = %q, want %q", got, want)
	}
}

// No tool may be started once the caller gave up.
func TestRefreshCanceled(t *testing.T) {
	f := &fakeLimiter{}
	tracker, _ := newTracker(f)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	tracker.Refresh(ctx, nil)
	tracker.Wait()
	if got := f.calls.Load(); got != 0 {
		t.Errorf("%d requests, want none", got)
	}
}

func TestPace(t *testing.T) {
	now := start
	window := func(used float64, left time.Duration) model.LimitWindow {
		return model.LimitWindow{Kind: model.WindowFiveHours, Used: used, ResetsAt: now.Add(left)}
	}
	for _, c := range []struct {
		name    string
		w       model.LimitWindow
		elapsed float64
		known   bool
		full    time.Duration // from now; zero if not before the reset
	}{
		{name: "too fast", w: window(80, 3*time.Hour), elapsed: 0.4, known: true, full: 30 * time.Minute},
		{name: "slow enough", w: window(20, 3*time.Hour), elapsed: 0.4, known: true},
		{name: "just started", w: window(80, 5*time.Hour-time.Minute), elapsed: 1. / 300, known: true},
		{name: "already full", w: window(100, time.Hour), elapsed: 0.8, known: true},
		{name: "reset", w: window(80, -time.Minute)},
		{name: "no reset time", w: model.LimitWindow{Kind: model.WindowWeekly, Used: 80}},
		{name: "unknown length", w: model.LimitWindow{Kind: "monthly", Used: 80, ResetsAt: now.Add(time.Hour)}},
	} {
		elapsed, known := Elapsed(c.w, now)
		if known != c.known || known && (elapsed < c.elapsed-1e-9 || elapsed > c.elapsed+1e-9) {
			t.Errorf("%s: Elapsed = %v, %v, want %v, %v", c.name, elapsed, known, c.elapsed, c.known)
		}
		full, ok := FullAt(c.w, now, now)
		if ok != (c.full != 0) || ok && !full.Equal(now.Add(c.full)) {
			t.Errorf("%s: FullAt = %v, %v, want %v after now", c.name, full, ok, c.full)
		}
	}
	if !Expired(window(1, 0), now) || Expired(window(1, time.Second), now) {
		t.Error("a window is expired from its reset on")
	}
}
