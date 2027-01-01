// Package persona assigns deterministic Mintmark badges to a usage period.
package persona

import "github.com/dogukanoklu/burnmint/internal/analytics"

// Badge names a usage archetype.
type Badge string

// Badges in priority order.
const (
	CacheAlchemist   Badge = "Cache Alchemist"
	ContextHoarder   Badge = "Context Hoarder"
	MidnightCompiler Badge = "Midnight Compiler"
	ToolMaestro      Badge = "Tool Maestro"
	SprintBurner     Badge = "Sprint Burner"
)

var rules = []struct {
	badge   Badge
	matches func(analytics.Summary, analytics.ToolStats) bool
}{
	{CacheAlchemist, isCacheAlchemist},
	{ContextHoarder, isContextHoarder},
	{MidnightCompiler, isMidnightCompiler},
	{ToolMaestro, isToolMaestro},
	{SprintBurner, isSprintBurner},
}

// All returns every badge in priority order.
func All() []Badge {
	all := make([]Badge, len(rules))
	for i, r := range rules {
		all[i] = r.badge
	}
	return all
}

// Assign returns all badges earned in a period in priority order. The first is
// the primary badge; the result is empty if no rule matches.
func Assign(sum analytics.Summary, tools analytics.ToolStats) []Badge {
	var badges []Badge
	for _, r := range rules {
		if r.matches(sum, tools) {
			badges = append(badges, r.badge)
		}
	}
	return badges
}

// The rules compare integers where possible so that values exactly on a
// threshold are not subject to rounding.

// isCacheAlchemist requires a cache hit rate of at least 90%.
func isCacheAlchemist(sum analytics.Summary, _ analytics.ToolStats) bool {
	context := sum.Usage.Context()
	return context > 0 && sum.Usage.CacheReadTokens*10 >= context*9
}

// isContextHoarder requires at least 25% of turns in the 200k+ range.
func isContextHoarder(sum analytics.Summary, _ analytics.ToolStats) bool {
	return sum.Turns > 0 && sum.Over200k*4 >= sum.Turns
}

// isMidnightCompiler requires the busiest hour of the day to start between
// 00:00 and 04:59. The earliest hour wins a tie.
func isMidnightCompiler(sum analytics.Summary, _ analytics.ToolStats) bool {
	peak := 0
	for hour, turns := range sum.TurnsByHour {
		if turns > sum.TurnsByHour[peak] {
			peak = hour
		}
	}
	return sum.TurnsByHour[peak] > 0 && peak < 5
}

// isToolMaestro requires one tool to make up at least 35% of all calls.
func isToolMaestro(_ analytics.Summary, tools analytics.ToolStats) bool {
	return len(tools.Tools) > 0 && tools.Tools[0].Calls*100 >= tools.Calls*35
}

// isSprintBurner requires more than 40% of the spend to fall on one of at least
// two active days.
func isSprintBurner(sum analytics.Summary, _ analytics.ToolStats) bool {
	active, highest := 0, 0.0
	for _, d := range sum.Days {
		if d.Usage.Total() > 0 {
			active++
		}
		highest = max(highest, d.Cost.Cost)
	}
	return active >= 2 && highest > sum.Cost.Cost*0.4
}
