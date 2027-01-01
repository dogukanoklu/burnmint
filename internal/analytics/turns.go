package analytics

import (
	"cmp"
	"slices"

	"github.com/dogukanoklu/burnmint/internal/model"
	"github.com/dogukanoklu/burnmint/internal/pricing"
)

// cacheMissTokens is the smallest amount of context sent anew that is reported
// as a cache miss.
const cacheMissTokens = 20_000

// CacheMisses reports, for each turn of a session, whether it sent context
// again that should have been cached. This typically happens when the cache expired
// during a pause.
//
// A turn is a miss if it read back less than half of the previous turn's
// context and sent a large amount instead. Some tools record that amount as
// cache writes, others as plain input. The first turn and turns after a
// compaction have no reusable context and are never misses, nor are turns of
// sessions that have not used the cache so far.
func CacheMisses(turns []model.Turn) []bool {
	misses := make([]bool, len(turns))
	var previous int64 // context of the last turn that used tokens
	compacted, caching := false, false
	for i, t := range turns {
		compacted = compacted || t.IsCompaction
		if t.Usage.Total() == 0 {
			continue
		}
		misses[i] = !compacted && caching &&
			t.Usage.InputTokens+t.Usage.CacheWriteTokens >= cacheMissTokens &&
			t.Usage.CacheReadTokens < previous/2
		previous = t.Usage.Context()
		compacted = false
		caching = caching || t.Usage.CacheReadTokens+t.Usage.CacheWriteTokens > 0
	}
	return misses
}

// TurnStats is a turn with its derived metrics.
type TurnStats struct {
	model.Turn
	Number    int // position in the session, starting at 1
	Cost      pricing.Estimate
	CacheMiss bool
}

// TopTurns lists the most expensive turns of a session.
type TopTurns struct {
	ByCost       []TurnStats
	ByCacheWrite []TurnStats
}

// AnalyzeTurns derives the metrics of each turn of a session.
func AnalyzeTurns(turns []model.Turn, prices *pricing.Table) []TurnStats {
	stats := make([]TurnStats, len(turns))
	misses := CacheMisses(turns)
	for i, t := range turns {
		stats[i] = TurnStats{
			Turn:      t,
			Number:    i + 1,
			Cost:      prices.Estimate(turns[i : i+1]),
			CacheMiss: misses[i],
		}
	}
	return stats
}

// RankTurns returns up to n turns with the highest cost and up to n with the
// largest cache writes. Turns that rank with zero are omitted.
func RankTurns(turns []model.Turn, prices *pricing.Table, n int) TopTurns {
	stats := AnalyzeTurns(turns, prices)
	return TopTurns{
		ByCost:       top(stats, n, func(t TurnStats) float64 { return t.Cost.Cost }),
		ByCacheWrite: top(stats, n, func(t TurnStats) float64 { return float64(t.Usage.CacheWriteTokens) }),
	}
}

func top(turns []TurnStats, n int, value func(TurnStats) float64) []TurnStats {
	ranked := slices.DeleteFunc(slices.Clone(turns), func(t TurnStats) bool { return value(t) <= 0 })
	slices.SortStableFunc(ranked, func(a, b TurnStats) int {
		return cmp.Compare(value(b), value(a))
	})
	return ranked[:min(n, len(ranked))]
}
