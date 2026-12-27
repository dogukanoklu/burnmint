package analytics

import (
	"cmp"
	"slices"

	"burnmint/internal/model"
	"burnmint/internal/pricing"
)

// cacheMissWriteTokens is the smallest cache write reported as a cache miss.
const cacheMissWriteTokens = 20_000

// CacheMisses reports, for each turn of a session, whether it rewrote context
// that should have been cached. This typically happens when the cache expired
// during a pause.
//
// A turn is a miss if it read back less than half of the previous turn's
// context and wrote a large amount instead. The first turn and turns after a
// compaction have no reusable context and are never misses.
func CacheMisses(turns []model.Turn) []bool {
	misses := make([]bool, len(turns))
	var previous int64 // context of the last turn that used tokens
	compacted := false
	for i, t := range turns {
		compacted = compacted || t.IsCompaction
		if t.Usage.Total() == 0 {
			continue
		}
		misses[i] = !compacted &&
			t.Usage.CacheWriteTokens >= cacheMissWriteTokens &&
			t.Usage.CacheReadTokens < previous/2
		previous = t.Usage.Context()
		compacted = false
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
