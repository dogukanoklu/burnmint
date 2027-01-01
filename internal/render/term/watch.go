package term

import (
	"fmt"
	"strings"
	"time"

	"github.com/dogukanoklu/burnmint/internal/analytics"
	"github.com/dogukanoklu/burnmint/internal/watch"
)

// WatchHeader renders the introduction of watch mode.
func (r *Renderer) WatchHeader(interval time.Duration) error {
	var b strings.Builder
	b.WriteString(r.paint(dim, fmt.Sprintf("Watching sessions (every %s). Press Ctrl+C to stop.", interval)) + "\n\n")
	return r.flush(&b)
}

// WatchFooter renders the end of watch mode.
func (r *Renderer) WatchFooter() error {
	var b strings.Builder
	b.WriteString("\n" + r.paint(dim, "Stopped.") + "\n")
	return r.flush(&b)
}

// WatchEvent renders one event at the given time. The models are used only
// for watch.Started.
func (r *Renderer) WatchEvent(e watch.Event, models []analytics.ModelStats, now time.Time) error {
	var b strings.Builder
	s := e.Session
	clock := r.paint(dim, "["+now.In(r.opts.Location).Format(time.TimeOnly)+"]") + " "
	switch e.Kind {
	case watch.Waiting:
		b.WriteString(clock + r.paint(dim, "Waiting for session files...") + "\n")
	case watch.Started:
		b.WriteString(clock + r.paint(cyan, "Session "+shortID(s.ID)) + "\n")
		r.session(&b, s, models)
		b.WriteString("\n" + r.paint(dim, "Live delta updates:") + "\n")
	case watch.Resumed:
		b.WriteString(clock + r.paint(cyan, "Back to session "+shortID(s.ID)) + "\n")
	case watch.Updated:
		b.WriteString(clock + r.delta(e.Delta) + "  " + r.paint(dim, fmt.Sprintf("-> total %s (%s, hit %s)",
			short(s.Usage.Total()), cost(s.Cost), percent(analytics.CacheHitPercent(s.Usage)))) + "\n")
	case watch.CostAlert:
		r.alert(&b, "Session cost reached "+cost(s.Cost))
	case watch.ContextAlert:
		r.alert(&b, "Peak context reached "+short(s.PeakContext))
	}
	return r.flush(&b)
}

func (r *Renderer) delta(d watch.Delta) string {
	noun := "turns"
	if d.Turns == 1 {
		noun = "turn"
	}
	parts := []string{r.paint(green, fmt.Sprintf("+%d %s", d.Turns, noun))}
	for _, u := range []struct {
		tokens int64
		unit   string
	}{
		{d.Usage.InputTokens, "in"},
		{d.Usage.OutputTokens, "out"},
		{d.Usage.CacheWriteTokens, "cw"},
		{d.Usage.CacheReadTokens, "cr"},
	} {
		if u.tokens > 0 {
			parts = append(parts, r.paint(green, "+"+short(u.tokens)+" "+u.unit))
		}
	}
	price := cost(d.Cost)
	if price != "n/a" {
		price = "+" + price
	}
	line := strings.Join(append(parts, r.paint(yellow, price)), " | ")
	if d.CacheMiss {
		line += " " + r.paint(red, "[cache miss]")
	}
	return line
}

func (r *Renderer) alert(b *strings.Builder, message string) {
	b.WriteString(r.paint(red, "[ALERT] "+message))
	if r.opts.Bell {
		b.WriteByte('\a')
	}
	b.WriteByte('\n')
}
