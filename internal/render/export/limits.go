package export

import (
	"io"
	"math"
	"time"

	"github.com/dogukanoklu/burnmint/internal/limits"
)

type limitPoolJSON struct {
	Provider  string            `json:"provider"`
	Group     string            `json:"group,omitempty"`
	Plan      string            `json:"plan,omitempty"`
	FetchedAt time.Time         `json:"fetched_at"`
	Windows   []limitWindowJSON `json:"windows"`
}

type limitWindowJSON struct {
	Window   string     `json:"window"`
	Model    string     `json:"model,omitempty"`
	UsedPct  float64    `json:"used_pct"`
	ResetsAt *time.Time `json:"resets_at"` // null if the window has not started
	Reset    bool       `json:"reset_since_read"`
	FullAt   *time.Time `json:"full_at_this_pace,omitempty"`
}

// LimitsJSON writes the usage limits.
func LimitsJSON(w io.Writer, reports []limits.Report, now time.Time) error {
	out := []limitPoolJSON{}
	for _, r := range reports {
		for _, p := range r.Pools {
			pool := limitPoolJSON{Provider: r.Name, Group: p.Group, Plan: p.Plan, FetchedAt: p.FetchedAt.UTC(), Windows: []limitWindowJSON{}}
			for _, lw := range p.Windows {
				window := limitWindowJSON{
					Window: string(lw.Kind), Model: lw.Model,
					UsedPct: math.Round(lw.Used*10) / 10, Reset: limits.Expired(lw, now),
				}
				if !lw.ResetsAt.IsZero() {
					window.ResetsAt = new(lw.ResetsAt.UTC())
				}
				if full, ok := limits.FullAt(lw, p.FetchedAt, now); ok {
					window.FullAt = new(full.UTC().Truncate(time.Second))
				}
				pool.Windows = append(pool.Windows, window)
			}
			out = append(out, pool)
		}
	}
	return writeJSON(w, out)
}
