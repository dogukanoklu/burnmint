// Package limits follows how much of the usage limits of subscriptions is used.
// It has no timer: tools are asked only when a caller wants the values.
package limits

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/dogukanoklu/burnmint/internal/model"
	"github.com/dogukanoklu/burnmint/internal/provider"
)

// A tool is asked soon after it was used, as only then its values move much,
// and rarely otherwise, for use on other machines. After a failure the wait
// doubles, so that a refusal is respected instead of retried, but only up to the
// idle wait, so that the values are soon back after a lost connection.
const (
	minGap  = time.Minute
	idleGap = 10 * time.Minute
	maxGap  = idleGap
)

// A window tells little about the rate of use before this part of it passed.
const paceAfter = 0.1

// Source is a tool that can tell its limits.
type Source struct {
	Name, Title string // of the provider
	Limiter     provider.Limiter
}

// Sources returns those of providers that can tell their limits.
func Sources(providers []provider.Provider) []Source {
	var sources []Source
	for _, p := range providers {
		if l, ok := p.(provider.Limiter); ok {
			sources = append(sources, Source{p.Name(), p.Title(), l})
		}
	}
	return sources
}

// Report is what is known about the limits of one installed tool.
type Report struct {
	Name, Title string
	Pools       []model.LimitPool // the last known ones
	Err         error             // of the last request
}

// Tracker keeps the limits of several tools. It is safe for concurrent use.
type Tracker struct {
	// Warn, if set before the first Refresh, is told of each new failure of a
	// tool, one call at a time.
	Warn func(title string, err error)

	now     func() time.Time
	mu      sync.Mutex
	entries []*entry
	running sync.WaitGroup
}

type entry struct {
	source   Source
	pools    []model.LimitPool
	err      error
	asked    time.Time // start of the last request; zero before the first
	answered bool      // the first request ended
	busy     bool
	wait     time.Duration // after failures
}

// NewTracker returns a Tracker that has asked nothing yet.
func NewTracker(sources []Source) *Tracker {
	t := &Tracker{now: time.Now}
	for _, s := range sources {
		t.entries = append(t.entries, &entry{source: s})
	}
	return t
}

// Refresh starts to ask every tool that is due, and does not wait for the
// answers. Active holds, by provider name, when a tool was last used. Canceling
// ctx stops the requests.
func (t *Tracker) Refresh(ctx context.Context, active map[string]time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if ctx.Err() != nil {
		return
	}
	now := t.now()
	for _, e := range t.entries {
		if !e.due(now, active[e.source.Name]) {
			continue
		}
		e.busy, e.asked = true, now
		t.running.Go(func() { t.ask(ctx, e) })
	}
}

func (e *entry) due(now, used time.Time) bool {
	if e.busy || errors.Is(e.err, provider.ErrBilled) {
		return false
	}
	if e.asked.IsZero() {
		return true
	}
	since := now.Sub(e.asked)
	return since >= max(minGap, e.wait) && (since >= idleGap || used.After(e.asked))
}

func (t *Tracker) ask(ctx context.Context, e *entry) {
	pools, err := e.source.Limiter.Limits(ctx)
	t.mu.Lock()
	defer t.mu.Unlock()
	e.busy = false
	if ctx.Err() != nil {
		return // stopped, which says nothing about the tool
	}
	if t.Warn != nil && err != nil && !errors.Is(err, provider.ErrNoTool) && (e.err == nil || e.err.Error() != err.Error()) {
		t.Warn(e.source.Title, err)
	}
	e.err, e.answered = err, true
	if len(pools) > 0 {
		e.pools = pools
	}
	if err == nil {
		e.wait = 0
	} else {
		e.wait = min(max(2*e.wait, minGap), maxGap)
	}
}

// Wait returns once no request is running. No request starts after it if the
// context of Refresh was canceled before.
func (t *Tracker) Wait() {
	t.mu.Lock() // a Refresh in progress has now started its requests
	t.mu.Unlock()
	t.running.Wait()
}

// Reports returns what is known about the installed tools, and whether a first
// answer is still to come. The tool closest to a limit comes first, as do its
// pools, and tools without values come last.
func (t *Tracker) Reports() (reports []Report, pending bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	for _, e := range t.entries {
		switch {
		case !e.answered:
			pending = true
		case !errors.Is(e.err, provider.ErrNoTool):
			pools := slices.Clone(e.pools)
			slices.SortStableFunc(pools, func(a, b model.LimitPool) int { return cmp.Compare(fullest(b, now), fullest(a, now)) })
			reports = append(reports, Report{e.source.Name, e.source.Title, pools, e.err})
		}
	}
	first := func(r Report) float64 {
		if len(r.Pools) == 0 {
			return -2
		}
		return fullest(r.Pools[0], now)
	}
	slices.SortStableFunc(reports, func(a, b Report) int { return cmp.Compare(first(b), first(a)) })
	return reports, pending
}

// fullest returns the percentage used of the fullest window of pool that still
// holds, or -1 if none does.
func fullest(pool model.LimitPool, now time.Time) float64 {
	used := -1.0
	for _, w := range pool.Windows {
		if !Expired(w, now) {
			used = max(used, w.Used)
		}
	}
	return used
}

// Ask asks all tools once and waits for their answers. Tools that are not
// installed are left out.
func Ask(ctx context.Context, sources []Source) []Report {
	t := NewTracker(sources)
	t.Refresh(ctx, nil)
	t.Wait()
	reports, _ := t.Reports()
	return reports
}

// Expired reports whether the window was reset after its value was read, so
// that the value no longer holds.
func Expired(w model.LimitWindow, now time.Time) bool {
	return !w.ResetsAt.IsZero() && !w.ResetsAt.After(now)
}

// Elapsed returns which part of the window has passed, from 0 to 1, or false if
// it is unknown.
func Elapsed(w model.LimitWindow, now time.Time) (float64, bool) {
	length := w.Kind.Length()
	if length == 0 || w.ResetsAt.IsZero() || Expired(w, now) {
		return 0, false
	}
	return min(max(1-float64(w.ResetsAt.Sub(now))/float64(length), 0), 1), true
}

// FullAt returns when the limit would be reached at the average rate since the
// window started, if that is before it resets. Fetched is when the value was
// read.
func FullAt(w model.LimitWindow, fetched, now time.Time) (time.Time, bool) {
	passed, ok := Elapsed(w, fetched)
	if !ok || Expired(w, now) || passed < paceAfter || w.Used <= 0 || w.Used >= 100 {
		return time.Time{}, false
	}
	start := w.ResetsAt.Add(-w.Kind.Length())
	full := start.Add(time.Duration(float64(fetched.Sub(start)) * 100 / w.Used))
	return full, full.After(now) && full.Before(w.ResetsAt)
}
