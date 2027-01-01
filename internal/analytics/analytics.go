// Package analytics aggregates normalized sessions into totals, breakdowns,
// and cache metrics.
package analytics

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/dogukanoklu/burnmint/internal/model"
	"github.com/dogukanoklu/burnmint/internal/pricing"
)

// SortKey selects the order of sessions and projects. All orders are
// descending.
type SortKey string

// Supported sort keys.
const (
	SortDate   SortKey = "date"
	SortCost   SortKey = "cost"
	SortTokens SortKey = "tokens"
)

// CacheHitPercent returns the share of context tokens read from the cache.
func CacheHitPercent(u model.Usage) float64 {
	if u.Context() == 0 {
		return 0
	}
	return float64(u.CacheReadTokens) / float64(u.Context()) * 100
}

// Totals accumulates the metrics of one or more sessions.
type Totals struct {
	Sessions    int
	Turns       int
	PeakContext int64
	Over150k    int
	Over200k    int
	Compactions int
	CacheMisses int
	Usage       model.Usage
	Cost        pricing.Estimate
}

func (t *Totals) add(s SessionStats) {
	t.Sessions++
	t.Turns += len(s.Turns)
	t.PeakContext = max(t.PeakContext, s.PeakContext)
	t.Over150k += s.Over150k
	t.Over200k += s.Over200k
	t.Compactions += s.Compactions
	t.CacheMisses += s.CacheMisses
	t.Usage = t.Usage.Add(s.Usage)
	t.Cost = t.Cost.Add(s.Cost)
}

// SessionStats is a session with its derived metrics.
type SessionStats struct {
	model.Session
	Cost        pricing.Estimate
	CacheMisses int
}

// AnalyzeSession derives the metrics of s.
func AnalyzeSession(s model.Session, prices *pricing.Table) SessionStats {
	stats := SessionStats{Session: s, Cost: prices.Estimate(s.Turns)}
	for _, miss := range CacheMisses(s.Turns) {
		if miss {
			stats.CacheMisses++
		}
	}
	return stats
}

// SessionTotals returns the metrics of a single session as Totals.
func SessionTotals(s SessionStats) Totals {
	var t Totals
	t.add(s)
	return t
}

// Sessions analyzes all sessions that used any tokens and sorts them by key.
func Sessions(sessions []model.Session, prices *pricing.Table, key SortKey) []SessionStats {
	var stats []SessionStats
	for _, s := range sessions {
		if s.Usage.Total() > 0 {
			stats = append(stats, AnalyzeSession(s, prices))
		}
	}
	slices.SortStableFunc(stats, func(a, b SessionStats) int {
		return cmp.Or(
			compareBy(key, a.LastActiveAt, b.LastActiveAt, a.Cost, b.Cost, a.Usage, b.Usage),
			cmp.Compare(a.ID, b.ID),
		)
	})
	return stats
}

// compareBy orders a before b if a is more recent, costly, or token-heavy.
func compareBy(key SortKey, timeA, timeB time.Time, costA, costB pricing.Estimate, usageA, usageB model.Usage) int {
	switch key {
	case SortCost:
		return cmp.Compare(costB.Cost, costA.Cost)
	case SortTokens:
		return cmp.Compare(usageB.Total(), usageA.Total())
	default:
		return timeB.Compare(timeA)
	}
}

// ProjectStats holds the totals of one project.
type ProjectStats struct {
	Project      string
	LastActiveAt time.Time
	Totals
}

// Projects groups sessions by project and sorts the groups by key.
func Projects(sessions []SessionStats, key SortKey) []ProjectStats {
	groups := make(map[string]ProjectStats)
	for _, s := range sessions {
		g := groups[s.Project]
		g.Project = s.Project
		g.add(s)
		if s.LastActiveAt.After(g.LastActiveAt) {
			g.LastActiveAt = s.LastActiveAt
		}
		groups[s.Project] = g
	}
	return slices.SortedFunc(maps.Values(groups), func(a, b ProjectStats) int {
		return cmp.Or(
			compareBy(key, a.LastActiveAt, b.LastActiveAt, a.Cost, b.Cost, a.Usage, b.Usage),
			cmp.Compare(a.Project, b.Project),
		)
	})
}

// ModelStats holds the usage of one model.
type ModelStats struct {
	Model string
	Turns int
	Usage model.Usage
	Cost  pricing.Estimate
}

// Models breaks turns down by model, largest token count first. It omits
// models that used no tokens, such as placeholders for local messages.
func Models(turns []model.Turn, prices *pricing.Table) []ModelStats {
	groups := make(map[string][]model.Turn)
	for _, t := range turns {
		if t.Usage.Total() > 0 {
			groups[t.Model] = append(groups[t.Model], t)
		}
	}
	var stats []ModelStats
	for name, turns := range groups {
		m := ModelStats{Model: name, Turns: len(turns), Cost: prices.Estimate(turns)}
		for _, t := range turns {
			m.Usage = m.Usage.Add(t.Usage)
		}
		stats = append(stats, m)
	}
	slices.SortFunc(stats, func(a, b ModelStats) int {
		return cmp.Or(cmp.Compare(b.Usage.Total(), a.Usage.Total()), strings.Compare(a.Model, b.Model))
	})
	return stats
}

// DayStats holds the usage of one calendar day.
type DayStats struct {
	Date   string // YYYY-MM-DD
	Turns  int
	Usage  model.Usage
	Cost   pricing.Estimate
	Models []ModelStats // largest token count first
}

// Summary holds the combined metrics of a period.
type Summary struct {
	Totals
	Days        []DayStats // in ascending order of date
	Models      []ModelStats
	TurnsByHour [24]int // turns per hour of the day; excludes undated turns
}

// Summarize combines sessions. Turns count toward the day and hour they
// happened in loc, even if their session spans several days.
func Summarize(sessions []SessionStats, prices *pricing.Table, loc *time.Location) Summary {
	var sum Summary
	var all []model.Turn
	days := make(map[string][]model.Turn)
	for _, s := range sessions {
		sum.add(s)
		all = append(all, s.Turns...)
		for _, t := range s.Turns {
			ts := t.Timestamp
			if ts.IsZero() {
				ts = s.LastActiveAt
			} else {
				sum.TurnsByHour[ts.In(loc).Hour()]++
			}
			date := ts.In(loc).Format(time.DateOnly)
			days[date] = append(days[date], t)
		}
	}
	for _, date := range slices.Sorted(maps.Keys(days)) {
		turns := days[date]
		d := DayStats{Date: date, Turns: len(turns), Cost: prices.Estimate(turns), Models: Models(turns, prices)}
		for _, t := range turns {
			d.Usage = d.Usage.Add(t.Usage)
		}
		sum.Days = append(sum.Days, d)
	}
	sum.Models = Models(all, prices)
	return sum
}

// ToolCount is the number of calls of one tool.
type ToolCount struct {
	Name  string
	Calls int
}

// ToolStats holds tool usage across sessions.
type ToolStats struct {
	Sessions int // sessions with at least one tool call
	Calls    int
	Tools    []ToolCount // most called first
}

// Percent returns the share of all calls that calls represents.
func (s ToolStats) Percent(calls int) float64 {
	if s.Calls == 0 {
		return 0
	}
	return float64(calls) / float64(s.Calls) * 100
}

// Tools combines the tool calls of sessions.
func Tools(sessions []model.Session) ToolStats {
	var stats ToolStats
	counts := make(map[string]int)
	for _, s := range sessions {
		if len(s.ToolCounts) > 0 {
			stats.Sessions++
		}
		for name, n := range s.ToolCounts {
			counts[name] += n
			stats.Calls += n
		}
	}
	for name, n := range counts {
		stats.Tools = append(stats.Tools, ToolCount{name, n})
	}
	slices.SortFunc(stats.Tools, func(a, b ToolCount) int {
		return cmp.Or(cmp.Compare(b.Calls, a.Calls), strings.Compare(a.Name, b.Name))
	})
	return stats
}
