package model

import (
	"reflect"
	"testing"
)

func TestUsage(t *testing.T) {
	u := Usage{InputTokens: 1, OutputTokens: 20, CacheWriteTokens: 300, CacheWrite1hTokens: 200, CacheReadTokens: 4000}
	if u.Context() != 4301 || u.Total() != 4321 {
		t.Errorf("Context, Total = %d, %d; want 4301, 4321, with one-hour writes counted once", u.Context(), u.Total())
	}
	// Every field must take part in a sum, also ones added later.
	sum := reflect.ValueOf(u.Add(u))
	for i := range sum.NumField() {
		if got, want := sum.Field(i).Int(), 2*reflect.ValueOf(u).Field(i).Int(); got != want {
			t.Errorf("sum of %s = %d, want %d", sum.Type().Field(i).Name, got, want)
		}
	}
}

func TestAddTurn(t *testing.T) {
	var s Session // without maps
	for _, turn := range []Turn{
		{Model: "a", Usage: Usage{InputTokens: 149_999, OutputTokens: 90_000}}, // output is not context
		{Model: "b", Usage: Usage{CacheReadTokens: 150_000}},
		{Model: "a", Usage: Usage{InputTokens: 50_000, CacheWriteTokens: 50_000, CacheReadTokens: 100_000}, ToolNames: []string{"Read"}},
	} {
		s.AddTurn(turn)
	}
	if len(s.Turns) != 3 || s.PeakContext != 200_000 || s.Over150k != 2 || s.Over200k != 1 {
		t.Errorf("turns %d, peak %d, over 150k %d, over 200k %d; want 3, 200000, 2, 1", len(s.Turns), s.PeakContext, s.Over150k, s.Over200k)
	}
	if want := (Usage{InputTokens: 199_999, OutputTokens: 90_000, CacheWriteTokens: 50_000, CacheReadTokens: 250_000}); s.Usage != want {
		t.Errorf("Usage = %+v, want %+v", s.Usage, want)
	}
	if len(s.ByModel) != 2 || s.ByModel["a"].Total()+s.ByModel["b"].Total() != s.Usage.Total() {
		t.Errorf("ByModel = %+v does not add up to the total", s.ByModel)
	}
	if len(s.ToolCounts) != 0 {
		t.Errorf("ToolCounts = %v, want them left to the caller", s.ToolCounts)
	}
}
