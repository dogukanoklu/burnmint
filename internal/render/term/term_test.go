package term

import (
	"strings"
	"testing"
	"time"

	"burnmint/internal/model"
	"burnmint/internal/pricing"
	"burnmint/internal/watch"
)

func TestFormat(t *testing.T) {
	for got, want := range map[string]string{
		number(999):               "999",
		number(1234567):           "1,234,567",
		short(1500):               "1.5k",
		short(2_340_000):          "2.34M",
		dollars(0):                "$0.00",
		dollars(0.0042):           "$0.0042",
		duration(3700e9):          "1h 1m",
		truncateLeft("abcdef", 5): "...ef",
		cost(pricing.Estimate{Cost: 1, Unpriced: []string{"m"}}): "~$1.00",
		cost(pricing.Estimate{Unpriced: []string{"m"}}):          "n/a",
	} {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestWatchDelta(t *testing.T) {
	event := watch.Event{Kind: watch.Updated, Delta: watch.Delta{
		Turns:     1,
		Usage:     model.Usage{OutputTokens: 245, CacheWriteTokens: 150_000},
		Cost:      pricing.Estimate{Cost: 1.2},
		CacheMiss: true,
	}}
	var b strings.Builder
	if err := New(&b, Options{Location: time.UTC}).WatchEvent(event, nil, time.Unix(0, 0)); err != nil {
		t.Fatal(err)
	}
	want := "[00:00:00] +1 turn | +245 out | +150.0k cw | +$1.20 [cache miss]  -> total 0 ($0.00, hit 0.0%)\n"
	if b.String() != want {
		t.Errorf("got  %q\nwant %q", b.String(), want)
	}

	b.Reset()
	if err := New(&b, Options{Color: true, Location: time.UTC}).WatchEvent(event, nil, time.Unix(0, 0)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), string(red)+"[cache miss]"+reset) {
		t.Errorf("colored output lacks a red tag: %q", b.String())
	}
}
