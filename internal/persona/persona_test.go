package persona

import (
	"slices"
	"testing"

	"github.com/dogukanoklu/burnmint/internal/analytics"
	"github.com/dogukanoklu/burnmint/internal/model"
	"github.com/dogukanoklu/burnmint/internal/pricing"
)

func days(costs ...float64) analytics.Summary {
	var sum analytics.Summary
	for _, c := range costs {
		sum.Days = append(sum.Days, analytics.DayStats{
			Usage: model.Usage{OutputTokens: 1},
			Cost:  pricing.Estimate{Cost: c},
		})
		sum.Cost.Cost += c
	}
	return sum
}

func cache(read, write int64) analytics.Summary {
	return analytics.Summary{Totals: analytics.Totals{Usage: model.Usage{CacheReadTokens: read, CacheWriteTokens: write}}}
}

func large(over200k, turns int) analytics.Summary {
	return analytics.Summary{Totals: analytics.Totals{Over200k: over200k, Turns: turns}}
}

func hours(turns map[int]int) analytics.Summary {
	var sum analytics.Summary
	for hour, n := range turns {
		sum.TurnsByHour[hour] = n
	}
	return sum
}

func tools(top, calls int) analytics.ToolStats {
	return analytics.ToolStats{Calls: calls, Tools: []analytics.ToolCount{{Name: "Read", Calls: top}}}
}

func TestAssign(t *testing.T) {
	everything := cache(95, 5)
	everything.Over200k, everything.Turns = 1, 1
	everything.TurnsByHour[2] = 1
	everything.Days, everything.Cost = days(2, 1).Days, days(2, 1).Cost

	idleDay := days(1)
	idleDay.Days = append(idleDay.Days, analytics.DayStats{Turns: 1})

	tests := []struct {
		name  string
		sum   analytics.Summary
		tools analytics.ToolStats
		want  []Badge
	}{
		{name: "no usage"},
		{name: "cache at threshold", sum: cache(90, 10), want: []Badge{CacheAlchemist}},
		{name: "cache below threshold", sum: cache(899, 101)},
		{name: "context at threshold", sum: large(1, 4), want: []Badge{ContextHoarder}},
		{name: "context below threshold", sum: large(24, 100)},
		{name: "peak at 00:00", sum: hours(map[int]int{0: 3, 14: 2}), want: []Badge{MidnightCompiler}},
		{name: "peak at 04:00", sum: hours(map[int]int{4: 3, 14: 2}), want: []Badge{MidnightCompiler}},
		{name: "peak at 05:00", sum: hours(map[int]int{4: 2, 5: 3})},
		{name: "tool at threshold", tools: tools(35, 100), want: []Badge{ToolMaestro}},
		{name: "tool below threshold", tools: tools(34, 100)},
		{name: "day above threshold", sum: days(41, 30, 29), want: []Badge{SprintBurner}},
		{name: "single day", sum: days(5)},
		{name: "second day without tokens", sum: idleDay},
		{name: "day at threshold", sum: days(40, 30, 30)},
		{
			name: "priority order", sum: everything, tools: tools(1, 1),
			want: []Badge{CacheAlchemist, ContextHoarder, MidnightCompiler, ToolMaestro, SprintBurner},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Assign(tt.sum, tt.tools); !slices.Equal(got, tt.want) {
				t.Errorf("Assign = %v, want %v", got, tt.want)
			}
		})
	}
}
