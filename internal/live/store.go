// Package live keeps the sessions of all logs in memory and serves a report
// that follows them on the local machine.
package live

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/dogukanoklu/burnmint/internal/analytics"
	"github.com/dogukanoklu/burnmint/internal/model"
	"github.com/dogukanoklu/burnmint/internal/pricing"
	"github.com/dogukanoklu/burnmint/internal/provider"
)

// maxReaders limits the logs read at the same time, and with them the memory
// for their longest lines.
const maxReaders = 4

// A log that cannot be read may only be locked for a moment, so it is read
// again even if it does not change, after delays that double up to a maximum.
const firstRetry, maxRetry = time.Second, time.Minute

// Config configures a Store.
type Config struct {
	Discover func() ([]provider.File, error)
	Options  provider.ParseOptions
	Prices   *pricing.Table
	Prepare  func(*model.Session) // optional; adjusts a session for display
	// Skipped is called once for each version of a log that cannot be read.
	Skipped func(error)
}

// Session is a session with usage.
type Session struct {
	analytics.SessionStats
	Key     int   // identifies the log
	Changed int64 // version of the store that last changed the session
}

type signature struct {
	modTime time.Time
	size    int64
}

type entry struct {
	file      provider.File
	signature signature
	reader    provider.LogReader // nil if the provider cannot continue a log
	session   Session
	parsed    model.Session
	err       error
	delay     time.Duration // before the next retry after an error
	retryAt   time.Time
}

func (e *entry) used() bool { return e.session.Usage.Total() > 0 }

// Store holds normalized sessions, but not the content of their logs. Each poll
// reads only logs that changed. A Store is not safe for concurrent use.
type Store struct {
	config  Config
	entries map[string]*entry // by log path
	removed map[int]int64     // versions that removed a session, by key
	version int64
	keys    int
}

// NewStore returns an empty Store.
func NewStore(config Config) *Store {
	return &Store{config: config, entries: make(map[string]*entry), removed: make(map[int]int64)}
}

// Version increases whenever a session is changed, added, or removed.
func (s *Store) Version() int64 { return s.version }

// Poll brings the sessions up to date. Of a log that cannot be read, it keeps
// what was read before. If ctx is canceled, it returns early, and the next poll
// reads the rest.
func (s *Store) Poll(ctx context.Context) error {
	files, err := s.config.Discover()
	if err != nil {
		return err
	}
	next := s.version + 1
	found := make(map[string]bool, len(files))
	var changed []*entry
	for _, file := range files {
		if file.ModTime.Before(s.config.Options.Since) {
			continue
		}
		found[file.Path] = true
		e := s.entries[file.Path]
		if e == nil {
			s.keys++
			e = &entry{session: Session{Key: s.keys}}
			s.entries[file.Path] = e
		}
		if sig := (signature{file.ModTime, file.Size}); e.signature != sig {
			e.file, e.signature, e.delay = file, sig, 0
			changed = append(changed, e)
		} else if e.err != nil && !time.Now().Before(e.retryAt) {
			changed = append(changed, e)
		}
	}
	s.read(ctx, changed)

	for _, e := range changed {
		if e.err != nil && e.err == ctx.Err() {
			e.signature, e.err = signature{}, nil // not read
			continue
		}
		if e.err != nil {
			if e.delay == 0 && !errors.Is(e.err, fs.ErrNotExist) && s.config.Skipped != nil {
				s.config.Skipped(e.err)
			}
			e.delay = min(max(2*e.delay, firstRetry), maxRetry)
			e.retryAt = time.Now().Add(e.delay)
			continue
		}
		before := e.used()
		if s.config.Prepare != nil {
			s.config.Prepare(&e.parsed)
		}
		e.session.SessionStats = analytics.AnalyzeSession(e.parsed, s.config.Prices)
		e.parsed = model.Session{}
		switch {
		case e.used():
			e.session.Changed, s.version = next, next
		case before:
			s.removed[e.session.Key], s.version = next, next
		}
	}
	for path, e := range s.entries {
		if found[path] {
			continue
		}
		if e.used() {
			s.removed[e.session.Key], s.version = next, next
		}
		delete(s.entries, path)
	}
	return ctx.Err()
}

// read parses the logs of entries, several at a time.
func (s *Store) read(ctx context.Context, entries []*entry) {
	next := make(chan *entry)
	var readers sync.WaitGroup
	for range min(maxReaders, runtime.GOMAXPROCS(0), len(entries)) {
		readers.Go(func() {
			for e := range next {
				if e.err = ctx.Err(); e.err == nil {
					e.parsed, e.err = e.read(s.config.Options)
				}
			}
		})
	}
	for _, e := range entries {
		next <- e
	}
	close(next)
	readers.Wait()
}

func (e *entry) read(opts provider.ParseOptions) (model.Session, error) {
	follower, ok := e.file.Provider.(provider.Follower)
	if !ok {
		return e.file.Parse(opts)
	}
	if e.reader == nil {
		reader, err := follower.Follow(e.file.Path, opts)
		if err != nil {
			return model.Session{}, err
		}
		e.reader = reader
	}
	return e.reader.Read()
}

// Sessions returns all sessions with usage, most recent first. They are valid
// until the next poll.
func (s *Store) Sessions() []Session {
	var sessions []Session
	for _, e := range s.entries {
		if e.used() {
			sessions = append(sessions, e.session)
		}
	}
	slices.SortFunc(sessions, func(a, b Session) int {
		return cmp.Or(b.LastActiveAt.Compare(a.LastActiveAt), cmp.Compare(a.ID, b.ID), cmp.Compare(a.Key, b.Key))
	})
	return sessions
}

// Removed returns the keys of sessions removed after the given version. A
// session can be back since.
func (s *Store) Removed(since int64) []int {
	var keys []int
	for key, version := range s.removed {
		if version > since {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	return keys
}
