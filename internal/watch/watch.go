// Package watch polls session logs and reports changes to the most recently
// active session.
package watch

import (
	"context"
	"errors"
	"io/fs"
	"time"

	"burnmint/internal/analytics"
	"burnmint/internal/model"
	"burnmint/internal/pricing"
	"burnmint/internal/provider"
)

// Kind identifies the type of an Event.
type Kind int

// Event kinds.
const (
	Waiting      Kind = iota // no session logs exist
	Started                  // a session is watched for the first time
	Resumed                  // a session watched earlier is active again
	Updated                  // the session changed; see Event.Delta
	CostAlert                // the session cost reached Config.AlertCost
	ContextAlert             // the peak context reached Config.AlertContext
)

// Delta is the usage added since the previous update.
type Delta struct {
	Turns     int
	Usage     model.Usage
	Cost      pricing.Estimate
	CacheMiss bool // any added turn missed the cache
}

// Event reports a change. Session is unset for Waiting, and Delta is set only
// for Updated.
type Event struct {
	Kind    Kind
	Session analytics.SessionStats
	Delta   Delta
}

// Config configures a Watcher.
type Config struct {
	Discover     func() ([]provider.File, error) // most recent file first
	Prices       *pricing.Table
	Options      provider.ParseOptions
	AlertCost    float64 // USD; zero disables the alert
	AlertContext int64   // tokens; zero disables the alert
}

type signature struct {
	modTime time.Time
	size    int64
}

type sessionState struct {
	signature      signature
	stats          analytics.SessionStats
	costAlerted    bool
	contextAlerted bool
}

// Watcher tracks the most recently modified session log.
type Watcher struct {
	config  Config
	states  map[string]*sessionState // keyed by log path
	current string                   // path of the watched log
	waiting bool
}

// New returns a Watcher.
func New(config Config) *Watcher {
	return &Watcher{config: config, states: make(map[string]*sessionState)}
}

// Run polls at the given interval and passes events to emit until ctx is
// canceled, which is not an error, or until polling or emit fails.
func (w *Watcher) Run(ctx context.Context, interval time.Duration, emit func(Event) error) error {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		events, err := w.Poll()
		if err != nil {
			return err
		}
		for _, e := range events {
			if err := emit(e); err != nil {
				return err
			}
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

// Poll checks for changes once. It parses the log only if its modification
// time or size changed.
func (w *Watcher) Poll() ([]Event, error) {
	files, err := w.config.Discover()
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		if w.waiting {
			return nil, nil
		}
		w.waiting = true
		w.current = ""
		return []Event{{Kind: Waiting}}, nil
	}
	w.waiting = false

	file := files[0]
	sig := signature{file.ModTime, file.Size}
	state := w.states[file.Path]
	if state != nil && file.Path == w.current && state.signature == sig {
		return nil, nil
	}

	session, err := file.Parse(w.config.Options)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil // deleted since it was listed
	}
	if err != nil {
		return nil, err
	}
	stats := analytics.AnalyzeSession(session, w.config.Prices)

	var events []Event
	switch {
	case state == nil || len(stats.Turns) < len(state.stats.Turns):
		// Logs only grow, so fewer turns mean that the log was replaced.
		state = &sessionState{}
		w.states[file.Path] = state
		events = append(events, Event{Kind: Started, Session: stats})
	default:
		if file.Path != w.current {
			events = append(events, Event{Kind: Resumed, Session: stats})
		}
		if added := len(state.stats.Turns); len(stats.Turns) > added {
			events = append(events, Event{Kind: Updated, Session: stats, Delta: w.delta(stats.Turns, added)})
		}
	}
	w.current = file.Path
	state.signature = sig
	state.stats = stats

	if limit := w.config.AlertCost; limit > 0 && !state.costAlerted && stats.Cost.Cost >= limit {
		state.costAlerted = true
		events = append(events, Event{Kind: CostAlert, Session: stats})
	}
	if limit := w.config.AlertContext; limit > 0 && !state.contextAlerted && stats.PeakContext >= limit {
		state.contextAlerted = true
		events = append(events, Event{Kind: ContextAlert, Session: stats})
	}
	return events, nil
}

// delta summarizes turns[from:].
func (w *Watcher) delta(turns []model.Turn, from int) Delta {
	d := Delta{Turns: len(turns) - from, Cost: w.config.Prices.Estimate(turns[from:])}
	misses := analytics.CacheMisses(turns)
	for i := from; i < len(turns); i++ {
		d.Usage = d.Usage.Add(turns[i].Usage)
		d.CacheMiss = d.CacheMiss || misses[i]
	}
	return d
}
