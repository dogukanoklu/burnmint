// Package export writes usage reports as JSON and CSV.
package export

import (
	"encoding/json"
	"io"
	"math"
	"time"

	"github.com/dogukanoklu/burnmint/internal/analytics"
	"github.com/dogukanoklu/burnmint/internal/model"
	"github.com/dogukanoklu/burnmint/internal/pricing"
)

type usageJSON struct {
	InputTokens        int64 `json:"input_tokens"`
	OutputTokens       int64 `json:"output_tokens"`
	CacheWriteTokens   int64 `json:"cache_creation_input_tokens"`
	CacheWrite1hTokens int64 `json:"cache_creation_1h_input_tokens"`
	CacheReadTokens    int64 `json:"cache_read_input_tokens"`
}

type costJSON struct {
	Cost       float64 `json:"estimated_cost_usd"`
	CacheSaved float64 `json:"cache_saved_usd"`
	Partial    bool    `json:"cost_is_partial"`
}

type meteredJSON struct {
	Turns int `json:"turns"`
	usageJSON
	costJSON
}

type totalsJSON struct {
	Turns       int     `json:"turns"`
	PeakContext int64   `json:"peak_context"`
	Over150k    int     `json:"over_150k_turns"`
	Over200k    int     `json:"over_200k_turns"`
	Compactions int     `json:"compactions"`
	CacheMisses int     `json:"cache_misses"`
	CacheHit    float64 `json:"cache_hit_pct"`
	TotalTokens int64   `json:"total_tokens"`
	costJSON
	Totals usageJSON `json:"totals"`
}

type turnJSON struct {
	Number          int        `json:"turn"`
	Timestamp       *time.Time `json:"timestamp"`
	Model           string     `json:"model"`
	Context         int64      `json:"context_tokens"`
	CacheMiss       bool       `json:"cache_miss"`
	AfterCompaction bool       `json:"after_compaction"`
	usageJSON
	costJSON
}

type sessionJSON struct {
	Provider  string     `json:"provider"`
	Project   string     `json:"project"`
	SessionID string     `json:"session_id"`
	First     *time.Time `json:"first_ts"`
	Last      *time.Time `json:"last_ts"`
	totalsJSON
	ToolCounts map[string]int         `json:"tool_counts"`
	ByModel    map[string]meteredJSON `json:"by_model"`
}

type sessionDetailJSON struct {
	sessionJSON
	TopByCost       []turnJSON `json:"top_turns_by_cost"`
	TopByCacheWrite []turnJSON `json:"top_turns_by_cache_write"`
}

func usage(u model.Usage) usageJSON {
	return usageJSON(u)
}

func cost(e pricing.Estimate) costJSON {
	return costJSON{Cost: round(e.Cost, 6), CacheSaved: round(e.CacheSaved, 6), Partial: e.Partial()}
}

func totals(t analytics.Totals) totalsJSON {
	return totalsJSON{
		Turns:       t.Turns,
		PeakContext: t.PeakContext,
		Over150k:    t.Over150k,
		Over200k:    t.Over200k,
		Compactions: t.Compactions,
		CacheMisses: t.CacheMisses,
		CacheHit:    round(analytics.CacheHitPercent(t.Usage), 2),
		TotalTokens: t.Usage.Total(),
		costJSON:    cost(t.Cost),
		Totals:      usage(t.Usage),
	}
}

func byModel(models []analytics.ModelStats) map[string]meteredJSON {
	out := make(map[string]meteredJSON, len(models))
	for _, m := range models {
		out[m.Model] = meteredJSON{m.Turns, usage(m.Usage), cost(m.Cost)}
	}
	return out
}

func session(s analytics.SessionStats, prices *pricing.Table) sessionJSON {
	return sessionJSON{
		Provider:   s.Provider,
		Project:    s.Project,
		SessionID:  s.ID,
		First:      timestamp(s.StartedAt),
		Last:       timestamp(s.LastActiveAt),
		totalsJSON: totals(analytics.SessionTotals(s)),
		ToolCounts: s.ToolCounts,
		ByModel:    byModel(analytics.Models(s.Turns, prices)),
	}
}

func turns(stats []analytics.TurnStats) []turnJSON {
	out := make([]turnJSON, len(stats))
	for i, t := range stats {
		out[i] = turnJSON{
			Number:          t.Number,
			Timestamp:       timestamp(t.Timestamp),
			Model:           t.Model,
			Context:         t.Usage.Context(),
			CacheMiss:       t.CacheMiss,
			AfterCompaction: t.IsCompaction,
			usageJSON:       usage(t.Usage),
			costJSON:        cost(t.Cost),
		}
	}
	return out
}

func timestamp(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func round(v float64, decimals int) float64 {
	scale := math.Pow10(decimals)
	return math.Round(v*scale) / scale
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// SessionJSON writes the details of one session.
func SessionJSON(w io.Writer, s analytics.SessionStats, top analytics.TopTurns, prices *pricing.Table) error {
	return writeJSON(w, sessionDetailJSON{session(s, prices), turns(top.ByCost), turns(top.ByCacheWrite)})
}

// SessionsJSON writes a list of sessions.
func SessionsJSON(w io.Writer, sessions []analytics.SessionStats, prices *pricing.Table) error {
	out := make([]sessionJSON, len(sessions))
	for i, s := range sessions {
		out[i] = session(s, prices)
	}
	return writeJSON(w, out)
}

// ProjectsJSON writes a list of projects.
func ProjectsJSON(w io.Writer, projects []analytics.ProjectStats) error {
	type project struct {
		Project  string     `json:"project"`
		Sessions int        `json:"sessions"`
		Last     *time.Time `json:"last_activity"`
		totalsJSON
	}
	out := make([]project, len(projects))
	for i, p := range projects {
		out[i] = project{p.Project, p.Sessions, timestamp(p.LastActiveAt), totals(p.Totals)}
	}
	return writeJSON(w, out)
}

// ToolsJSON writes tool call counts.
func ToolsJSON(w io.Writer, stats analytics.ToolStats) error {
	tools := make(map[string]int, len(stats.Tools))
	for _, t := range stats.Tools {
		tools[t.Name] = t.Calls
	}
	return writeJSON(w, struct {
		Sessions int            `json:"sessions"`
		Calls    int            `json:"total_calls"`
		Tools    map[string]int `json:"tools"`
	}{stats.Sessions, stats.Calls, tools})
}

// WindowJSON writes the totals of a rolling window.
func WindowJSON(w io.Writer, sum analytics.Summary, hours float64, since time.Time) error {
	return writeJSON(w, struct {
		Hours    float64   `json:"window_hours"`
		Since    time.Time `json:"since"`
		Sessions int       `json:"sessions"`
		totalsJSON
		ByModel map[string]meteredJSON `json:"by_model"`
	}{hours, since.UTC(), sum.Sessions, totals(sum.Totals), byModel(sum.Models)})
}

// SummaryJSON writes usage per day.
func SummaryJSON(w io.Writer, sum analytics.Summary, label string) error {
	days := make(map[string]meteredJSON, len(sum.Days))
	for _, d := range sum.Days {
		days[d.Date] = meteredJSON{d.Turns, usage(d.Usage), cost(d.Cost)}
	}
	return writeJSON(w, struct {
		Label    string `json:"label"`
		Sessions int    `json:"session_count"`
		totalsJSON
		ByDay   map[string]meteredJSON `json:"by_day"`
		ByModel map[string]meteredJSON `json:"by_model"`
	}{label, sum.Sessions, totals(sum.Totals), days, byModel(sum.Models)})
}
