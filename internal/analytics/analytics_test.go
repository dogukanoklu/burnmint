package analytics

import (
	"math"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/dogukanoklu/burnmint/internal/model"
	"github.com/dogukanoklu/burnmint/internal/pricing"
)

const opus, sonnet = "claude-opus-5-6", "claude-sonnet-5-6"

func at(day, hour int) time.Time {
	return time.Date(2026, 1, day, hour, 0, 0, 0, time.UTC)
}

func turn(ts time.Time, name string, u model.Usage) model.Turn {
	return model.Turn{Timestamp: ts, Model: name, Usage: u}
}

func session(id, project string, last time.Time, turns ...model.Turn) model.Session {
	s := model.Session{ID: id, Project: project, LastActiveAt: last}
	for _, t := range turns {
		s.AddTurn(t)
	}
	return s
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestCacheHitPercent(t *testing.T) {
	if got := CacheHitPercent(model.Usage{OutputTokens: 5}); got != 0 {
		t.Errorf("without context = %v, want 0", got)
	}
	u := model.Usage{InputTokens: 10, CacheWriteTokens: 15, CacheReadTokens: 75, OutputTokens: 900}
	if got := CacheHitPercent(u); !near(got, 75) {
		t.Errorf("CacheHitPercent = %v, want 75", got)
	}
}

func TestSessionsSortAndSkipEmpty(t *testing.T) {
	sessions := []model.Session{
		session("old-costly", "p", at(1, 0), turn(at(1, 0), opus, model.Usage{OutputTokens: 1000})),
		session("new-big", "p", at(3, 0), turn(at(3, 0), sonnet, model.Usage{CacheReadTokens: 5000})),
		session("mid", "p", at(2, 0), turn(at(2, 0), sonnet, model.Usage{OutputTokens: 100})),
		session("empty", "p", at(4, 0), turn(at(4, 0), "<synthetic>", model.Usage{})),
	}
	for key, want := range map[SortKey][]string{
		SortDate:   {"new-big", "mid", "old-costly"},
		SortCost:   {"old-costly", "mid", "new-big"},
		SortTokens: {"new-big", "old-costly", "mid"},
	} {
		var got []string
		for _, s := range Sessions(sessions, pricing.Default(), key) {
			got = append(got, s.ID)
		}
		if !slices.Equal(got, want) {
			t.Errorf("Sessions by %s = %v, want %v", key, got, want)
		}
	}
}

func TestProjects(t *testing.T) {
	prices := pricing.Default()
	big := model.Usage{InputTokens: 160_000}
	first := session("a", "x", at(1, 0), turn(at(1, 0), opus, big))
	first.Compactions = 2
	stats := Projects(Sessions([]model.Session{
		first,
		session("b", "x", at(3, 0), turn(at(3, 0), opus, model.Usage{InputTokens: 250_000})),
		session("c", "y", at(2, 0), turn(at(2, 0), "mystery", big)),
	}, prices, SortDate), SortCost)

	if len(stats) != 2 || stats[0].Project != "x" || stats[1].Project != "y" {
		t.Fatalf("Projects = %+v, want x then y", stats)
	}
	x := stats[0]
	if x.Sessions != 2 || x.Turns != 2 || x.Over150k != 2 || x.Over200k != 1 || x.Compactions != 2 ||
		x.PeakContext != 250_000 || !x.LastActiveAt.Equal(at(3, 0)) || !near(x.Cost.Cost, 1.64) {
		t.Errorf("project x = %+v", x)
	}
	if !stats[1].Cost.Partial() || x.Cost.Partial() {
		t.Errorf("partial x, y = %v, %v; want false, true", x.Cost.Partial(), stats[1].Cost.Partial())
	}
}

func TestSummarize(t *testing.T) {
	prices := pricing.Default()
	loc := time.FixedZone("UTC+3", 3*60*60)
	s := session("a", "x", at(2, 10),
		turn(at(1, 20), opus, model.Usage{OutputTokens: 100}),   // 23:00 on Jan 1 in loc
		turn(at(1, 22), sonnet, model.Usage{OutputTokens: 300}), // 01:00 on Jan 2 in loc
		turn(time.Time{}, opus, model.Usage{OutputTokens: 7}),   // dated by the session
		turn(at(2, 10), "<synthetic>", model.Usage{}),
	)
	sum := Summarize(Sessions([]model.Session{s}, prices, SortDate), prices, loc)

	if len(sum.Days) != 2 {
		t.Fatalf("Days = %+v, want 2 days", sum.Days)
	}
	for i, want := range []struct {
		date   string
		turns  int
		output int64
	}{{"2026-01-01", 1, 100}, {"2026-01-02", 3, 307}} {
		if d := sum.Days[i]; d.Date != want.date || d.Turns != want.turns || d.Usage.OutputTokens != want.output {
			t.Errorf("Days[%d] = %+v, want %+v", i, d, want)
		}
	}
	if sum.TurnsByHour[23] != 1 || sum.TurnsByHour[1] != 1 || sum.TurnsByHour[13] != 1 {
		t.Errorf("TurnsByHour = %v", sum.TurnsByHour)
	}
	if len(sum.Models) != 2 || sum.Models[0].Model != sonnet || sum.Models[1].Turns != 2 {
		t.Errorf("Models = %+v, want sonnet then opus without <synthetic>", sum.Models)
	}
	if sum.Cost.Partial() {
		t.Errorf("Unpriced = %v, want none", sum.Cost.Unpriced)
	}
	if days := sum.Days[0].Cost.Cost + sum.Days[1].Cost.Cost; !near(days, sum.Cost.Cost) {
		t.Errorf("daily costs add up to %v, want %v", days, sum.Cost.Cost)
	}
}

func TestTools(t *testing.T) {
	got := Tools([]model.Session{
		{ToolCounts: map[string]int{"Read": 2, "Bash": 1}},
		{ToolCounts: map[string]int{"Bash": 1, "Edit": 5}},
		{},
	})
	want := ToolStats{Sessions: 2, Calls: 9, Tools: []ToolCount{{"Edit", 5}, {"Bash", 2}, {"Read", 2}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Tools = %+v, want %+v", got, want)
	}
}

func TestCacheMisses(t *testing.T) {
	compacted := turn(at(1, 5), opus, model.Usage{CacheWriteTokens: 60_000, CacheReadTokens: 20_000})
	compacted.IsCompaction = true
	turns := []model.Turn{
		turn(at(1, 0), opus, model.Usage{CacheWriteTokens: 100_000}),                          // cold start
		turn(at(1, 1), opus, model.Usage{CacheWriteTokens: 50_000, CacheReadTokens: 100_000}), // new content
		turn(at(1, 2), "<synthetic>", model.Usage{}),                                          // ignored
		turn(at(1, 3), opus, model.Usage{CacheWriteTokens: 130_000, CacheReadTokens: 20_000}), // expired
		turn(at(1, 4), opus, model.Usage{CacheWriteTokens: 1000, CacheReadTokens: 150_000}),   // hit
		compacted, // expected rewrite
		turn(at(1, 6), opus, model.Usage{CacheWriteTokens: 19_999, CacheReadTokens: 0}), // small
	}
	want := []bool{false, false, false, true, false, false, false}
	if got := CacheMisses(turns); !slices.Equal(got, want) {
		t.Errorf("CacheMisses = %v, want %v", got, want)
	}
}

// Some tools record context that is sent again as plain input.
func TestCacheMissesWithoutWrites(t *testing.T) {
	turns := []model.Turn{
		turn(at(1, 0), opus, model.Usage{InputTokens: 60_000}),                          // cold start
		turn(at(1, 1), opus, model.Usage{InputTokens: 70_000}),                          // no cache in use yet
		turn(at(1, 2), opus, model.Usage{InputTokens: 5_000, CacheReadTokens: 70_000}),  // hit
		turn(at(1, 3), opus, model.Usage{InputTokens: 80_000}),                          // expired
		turn(at(1, 4), opus, model.Usage{InputTokens: 30_000, CacheReadTokens: 80_000}), // new content
	}
	want := []bool{false, false, false, true, false}
	if got := CacheMisses(turns); !slices.Equal(got, want) {
		t.Errorf("CacheMisses = %v, want %v", got, want)
	}
}

func TestRankTurns(t *testing.T) {
	turns := []model.Turn{
		turn(at(1, 0), opus, model.Usage{CacheWriteTokens: 30_000}),
		turn(at(1, 1), opus, model.Usage{OutputTokens: 50_000, CacheReadTokens: 30_000}),
		turn(at(1, 2), opus, model.Usage{CacheWriteTokens: 90_000}),
		turn(at(1, 3), "<synthetic>", model.Usage{}),
	}
	numbers := func(stats []TurnStats) []int {
		var out []int
		for _, s := range stats {
			out = append(out, s.Number)
		}
		return out
	}
	top := RankTurns(turns, pricing.Default(), 2)
	if got := numbers(top.ByCost); !slices.Equal(got, []int{2, 3}) {
		t.Errorf("ByCost = %v, want [2 3]", got)
	}
	if got := numbers(top.ByCacheWrite); !slices.Equal(got, []int{3, 1}) {
		t.Errorf("ByCacheWrite = %v, want [3 1]", got)
	}
	if !top.ByCacheWrite[0].CacheMiss {
		t.Error("turn 3 is not marked as a cache miss")
	}
	if got := numbers(RankTurns(turns, pricing.Default(), 10).ByCacheWrite); !slices.Equal(got, []int{3, 1}) {
		t.Errorf("ByCacheWrite with a high limit = %v, want [3 1]", got)
	}
}
