package term

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/dogukanoklu/burnmint/internal/limits"
	"github.com/dogukanoklu/burnmint/internal/model"
)

// From these percentages on, a limit is shown as close and as almost full.
const (
	limitClose = 80
	limitFull  = 90
)

// Limits renders how much of the usage limits is used. A "|" in a bar marks
// how much of the window has passed.
func (r *Renderer) Limits(reports []limits.Report, now time.Time) error {
	var b strings.Builder
	for _, report := range reports {
		for _, pool := range report.Pools {
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			r.limitPool(&b, report.Title, pool, now)
		}
	}
	return r.flush(&b)
}

func (r *Renderer) limitPool(b *strings.Builder, title string, pool model.LimitPool, now time.Time) {
	for _, part := range []string{pool.Group, pool.Plan} {
		if part != "" {
			title += " · " + clean(part)
		}
	}
	b.WriteString(r.paint(bold, title))
	if age := now.Sub(pool.FetchedAt); age >= time.Minute {
		b.WriteString(r.paint(dim, "  (read "+span(age)+" ago)"))
	}
	b.WriteByte('\n')
	for _, w := range pool.Windows {
		name := string(w.Kind)
		if w.Model != "" {
			name += " " + w.Model
		}
		fmt.Fprintf(b, "  %s  ", pad(clean(name), 13, false))
		if limits.Expired(w, now) {
			b.WriteString(r.paint(dim, "reset since it was read") + "\n")
			continue
		}
		b.WriteString(r.paint(limitStyle(w.Used), limitBar(w, now)+fmt.Sprintf(" %3.0f%%", w.Used)))
		if !w.ResetsAt.IsZero() {
			fmt.Fprintf(b, "  resets %s (in %s)", r.day(w.ResetsAt, now), span(w.ResetsAt.Sub(now)))
		}
		if full, ok := limits.FullAt(w, pool.FetchedAt, now); ok {
			b.WriteString(r.paint(yellow, "  at this pace full "+r.day(full, now)))
		}
		b.WriteByte('\n')
	}
}

func limitStyle(used float64) style {
	switch used = math.Round(used); {
	case used >= limitFull:
		return red
	case used >= limitClose:
		return yellow
	default:
		return green
	}
}

func limitBar(w model.LimitWindow, now time.Time) string {
	filled := min(max(int(math.Round(w.Used/100*barWidth)), 0), barWidth)
	cells := []byte(strings.Repeat("#", filled) + strings.Repeat(".", barWidth-filled))
	if passed, ok := limits.Elapsed(w, now); ok {
		cells[min(int(passed*barWidth), barWidth-1)] = '|'
	}
	return string(cells)
}

// day names a time of the coming week, with its weekday if it is not today.
func (r *Renderer) day(t, now time.Time) string {
	t, now = t.In(r.opts.Location), now.In(r.opts.Location)
	if y, m, d := t.Date(); time.Date(y, m, d, 0, 0, 0, 0, t.Location()).Equal(time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, t.Location())) {
		return t.Format("15:04")
	}
	return t.Format("Mon 15:04")
}

// span formats a duration by its two largest units, such as "4d 21h".
func span(d time.Duration) string {
	m := max(int(d.Round(time.Minute)/time.Minute), 0)
	switch {
	case m >= 24*60:
		return fmt.Sprintf("%dd %dh", m/(24*60), m/60%24)
	case m >= 60:
		return fmt.Sprintf("%dh %dm", m/60, m%60)
	default:
		return fmt.Sprintf("%dm", m)
	}
}
