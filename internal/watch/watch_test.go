package watch

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/dogukanoklu/burnmint/internal/model"
	"github.com/dogukanoklu/burnmint/internal/pricing"
	"github.com/dogukanoklu/burnmint/internal/provider"
)

// fakeProvider serves sessions from memory and counts parses.
type fakeProvider struct {
	turns  map[string][]model.Turn
	broken map[string]bool
	parses int
}

func (*fakeProvider) Name() string                         { return "fake" }
func (*fakeProvider) Title() string                        { return "Fake" }
func (p *fakeProvider) At(string) provider.Provider        { return p }
func (*fakeProvider) DiscoverFiles(bool) ([]string, error) { return nil, nil }
func (p *fakeProvider) ParseFile(path string, _ provider.ParseOptions) (model.Session, error) {
	p.parses++
	if p.broken[path] {
		return model.Session{}, errors.New("damaged " + path)
	}
	s := model.Session{ID: path}
	for _, t := range p.turns[path] {
		s.AddTurn(t)
	}
	return s, nil
}

func TestPoll(t *testing.T) {
	fake := &fakeProvider{turns: make(map[string][]model.Turn)}
	var files []provider.File
	w := New(Config{
		Discover:     func() ([]provider.File, error) { return files, nil },
		Prices:       pricing.Default(),
		AlertCost:    1,
		AlertContext: 150_000,
	})
	activate := func(path string, size int64) {
		files = []provider.File{{Provider: fake, Path: path, ModTime: time.Unix(size, 0), Size: size}}
	}
	poll := func(want ...Kind) []Event {
		t.Helper()
		events, err := w.Poll()
		if err != nil {
			t.Fatal(err)
		}
		var got []Kind
		for _, e := range events {
			got = append(got, e.Kind)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("Poll kinds = %v, want %v", got, want)
		}
		return events
	}
	add := func(path string, u model.Usage) {
		fake.turns[path] = append(fake.turns[path], model.Turn{Model: "claude-opus-5-6", Usage: u})
	}

	poll(Waiting)
	poll()

	add("a", model.Usage{CacheWriteTokens: 100_000})
	activate("a", 1)
	poll(Started)
	poll()
	if fake.parses != 1 {
		t.Errorf("parses = %d after an unchanged poll, want 1", fake.parses)
	}

	activate("a", 2) // the file changed, but no turn was added
	poll()

	add("a", model.Usage{OutputTokens: 50, CacheReadTokens: 100_000})
	add("a", model.Usage{OutputTokens: 5, CacheWriteTokens: 140_000, CacheReadTokens: 20_000})
	activate("a", 3)
	events := poll(Updated, CostAlert, ContextAlert)
	want := model.Usage{OutputTokens: 55, CacheWriteTokens: 140_000, CacheReadTokens: 120_000}
	if d := events[0].Delta; d.Turns != 2 || d.Usage != want || !d.CacheMiss {
		t.Errorf("Delta = %+v, want 2 turns with a cache miss and %+v", d, want)
	}

	add("b", model.Usage{OutputTokens: 1})
	activate("b", 1)
	poll(Started)

	add("a", model.Usage{OutputTokens: 1, CacheReadTokens: 160_000})
	activate("a", 4)
	events = poll(Resumed, Updated) // alerts fire once per session
	if d := events[1].Delta; d.Turns != 1 || d.CacheMiss {
		t.Errorf("Delta = %+v, want 1 turn without a cache miss", d)
	}

	fake.turns["a"] = fake.turns["a"][:1]
	activate("a", 5)
	poll(Started)
}

// One unreadable log must not end the live view or hide other sessions.
func TestPollSkipsUnreadableLogs(t *testing.T) {
	fake := &fakeProvider{broken: map[string]bool{"bad": true}, turns: map[string][]model.Turn{
		"good": {{Model: "claude-opus-5-6", Usage: model.Usage{OutputTokens: 1}}},
	}}
	var files []provider.File
	var skipped []string
	w := New(Config{
		Discover: func() ([]provider.File, error) { return files, nil },
		Prices:   pricing.Default(),
		Skipped:  func(err error) { skipped = append(skipped, err.Error()) },
	})
	file := func(path string, size int64) provider.File {
		return provider.File{Provider: fake, Path: path, ModTime: time.Unix(size, 0), Size: size}
	}
	poll := func(step string, wantEvents, wantSkipped int) {
		t.Helper()
		events, err := w.Poll()
		if err != nil || len(events) != wantEvents || len(skipped) != wantSkipped {
			t.Errorf("%s: %d events, skipped %q, error %v; want %d events, %d skipped", step, len(events), skipped, err, wantEvents, wantSkipped)
		}
	}

	files = []provider.File{file("bad", 2), file("good", 1)}
	poll("first poll", 1, 1)
	if w.current != "good" {
		t.Errorf("watching %q, want good", w.current)
	}
	poll("unchanged", 0, 1)
	files[0] = file("bad", 3)
	poll("still damaged", 0, 2)

	// The watched log stays selected while it cannot be read.
	fake.broken["good"], fake.broken["bad"] = true, false
	files = []provider.File{file("good", 4), file("bad", 3)}
	poll("watched log damaged", 0, 3)
	poll("watched log unchanged", 0, 3)
	fake.broken["good"] = false
	fake.turns["good"] = append(fake.turns["good"], fake.turns["good"][0])
	files[0] = file("good", 5)
	poll("watched log repaired", 1, 3)
}
