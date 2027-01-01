package pricing

import (
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dogukanoklu/burnmint/internal/model"
)

const million = 1_000_000

func TestLookup(t *testing.T) {
	tests := []struct {
		name   string
		model  string
		want   Price
		wantOK bool
	}{
		{"exact", "claude-opus-5-6", opus55, true},
		{"ignores case", "Claude-Haiku-5-5", haiku55, true},
		{"dated", "claude-haiku-4-5-20251001", haiku45, true},
		{"longest prefix", "claude-opus-4-5-20251101", opus45, true},
		{"shorter prefix", "claude-opus-4-1-20250805", opus4, true},
		{"base version", "claude-sonnet-5", sonnet5, true},
		{"family fallback", "vendor/sonnet-next", sonnet55, true},
		{"unknown", "gpt-x", Price{}, false},
	}
	table := Default()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := table.Lookup(tt.model)
			if !reflect.DeepEqual(got, tt.want) || ok != tt.wantOK {
				t.Errorf("Lookup(%q) = %+v, %v; want %+v, %v", tt.model, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestEstimate(t *testing.T) {
	tests := []struct {
		name     string
		turns    []model.Turn
		cost     float64
		saved    float64
		unpriced []string
	}{
		{
			name: "every category",
			turns: []model.Turn{{Model: "claude-opus-5-6", Usage: model.Usage{
				InputTokens: million, OutputTokens: million, CacheReadTokens: million,
				CacheWriteTokens: 3 * million, CacheWrite1hTokens: million,
			}}},
			cost:  4 + 20 + 0.20 + 2*5 + 8,
			saved: 3.80 - 2*1 - 4, // read discount less the surcharge on writes
		},
		{
			name: "context at threshold keeps base rates",
			turns: []model.Turn{{Model: "claude-haiku-5-5", Usage: model.Usage{
				InputTokens: 40_000, CacheWriteTokens: 20_000, CacheReadTokens: 40_000, OutputTokens: 1000,
			}}},
			cost:  0.004 + 0.0025 + 0.0004 + 0.0005,
			saved: 0.0036 - 0.0005,
		},
		{
			name: "cached context crosses threshold",
			turns: []model.Turn{{Model: "claude-haiku-5-5", Usage: model.Usage{
				InputTokens: 40_000, CacheReadTokens: 80_000, OutputTokens: 1000,
			}}},
			cost:  0.020 + 0.004 + 0.0025,
			saved: 0.036,
		},
		{
			name: "small turns are not tiered by their sum",
			turns: []model.Turn{
				{Model: "claude-haiku-5-5", Usage: model.Usage{InputTokens: 80_000}},
				{Model: "claude-haiku-5-5", Usage: model.Usage{InputTokens: 80_000}},
			},
			cost: 0.016,
		},
		{
			name: "unpriced models",
			turns: []model.Turn{
				{Model: "zeta", Usage: model.Usage{OutputTokens: million}},
				{Model: "alpha", Usage: model.Usage{InputTokens: 1}},
				{Model: "zeta", Usage: model.Usage{InputTokens: 1}},
				{Model: "claude-opus-5-6", Usage: model.Usage{OutputTokens: million}},
			},
			cost:     20,
			unpriced: []string{"alpha", "zeta"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Default().Estimate(tt.turns)
			if math.Abs(got.Cost-tt.cost) > 1e-9 {
				t.Errorf("Cost = %v, want %v", got.Cost, tt.cost)
			}
			if math.Abs(got.CacheSaved-tt.saved) > 1e-9 {
				t.Errorf("CacheSaved = %v, want %v", got.CacheSaved, tt.saved)
			}
			if !slices.Equal(got.Unpriced, tt.unpriced) {
				t.Errorf("Unpriced = %v, want %v", got.Unpriced, tt.unpriced)
			}
		})
	}
}

func TestEstimateIgnoresEmptyTurns(t *testing.T) {
	got := Default().Estimate([]model.Turn{{Model: "<synthetic>"}})
	if got.Partial() {
		t.Errorf("Unpriced = %v, want none", got.Unpriced)
	}
}

func TestEstimateAdd(t *testing.T) {
	got := Estimate{Cost: 1, CacheSaved: 2, Unpriced: []string{"b"}}.
		Add(Estimate{Cost: 3, CacheSaved: 4, Unpriced: []string{"a", "b"}})
	want := Estimate{Cost: 4, CacheSaved: 6, Unpriced: []string{"a", "b"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Add = %+v, want %+v", got, want)
	}
}

func writeFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "prices.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadOverride(t *testing.T) {
	table, err := Load(writeFile(t, `{
		"Claude-Haiku-5-5": {"input_tokens": 1, "output_tokens": 2,
			"cache_creation_input_tokens": 3, "cache_read_input_tokens": 0},
		"tiered": {"input_tokens": 1, "output_tokens": 1, "cache_creation_input_tokens": 1,
			"cache_creation_1h_input_tokens": 7, "cache_read_input_tokens": 1,
			"tiers": [{"above_tokens": 10, "input_tokens": 5, "output_tokens": 6,
				"cache_creation_input_tokens": 7, "cache_read_input_tokens": 8}]}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]Price{
		"claude-haiku-5-5-20260101": flat(Rates{Input: 1, Output: 2, CacheWrite5m: 3, CacheWrite1h: 2}),
		"tiered": {
			Base:  Rates{Input: 1, Output: 1, CacheWrite5m: 1, CacheWrite1h: 7, CacheRead: 1},
			Tiers: []Tier{{10, Rates{Input: 5, Output: 6, CacheWrite5m: 7, CacheWrite1h: 10, CacheRead: 8}}},
		},
		"claude-opus-5-6": opus55,
	} {
		if got, _ := table.Lookup(name); !reflect.DeepEqual(got, want) {
			t.Errorf("Lookup(%q) = %+v, want %+v", name, got, want)
		}
	}
	if got, _ := Default().Lookup("claude-haiku-5-5"); !reflect.DeepEqual(got, haiku55) {
		t.Error("Load modified the built-in prices")
	}
}

// An override also ends price changes announced for the built-in price.
func TestOverrideReplacesDatedPrice(t *testing.T) {
	table, err := Load(writeFile(t, `{"gemini-3.8-flash": {"input_tokens": 1, "output_tokens": 1,
		"cache_creation_input_tokens": 1, "cache_read_input_tokens": 1},
		"gemini-3.5-flash": {"input_tokens": 2, "output_tokens": 2,
		"cache_creation_input_tokens": 2, "cache_read_input_tokens": 2}}`))
	if err != nil {
		t.Fatal(err)
	}
	later := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	for name, want := range map[string]float64{"gemini-3.8-flash": 1, "gemini-3.5-flash": 2, "gemini-3.5-flash-lite": 0.30} {
		got := table.Estimate([]model.Turn{{Model: name, Timestamp: later, Usage: model.Usage{InputTokens: million}}})
		if got.Partial() || math.Abs(got.Cost-want) > 1e-9 {
			t.Errorf("%s: %+v, want $%v", name, got, want)
		}
	}
}

func TestLoadExample(t *testing.T) {
	table, err := Load(filepath.Join("..", "..", "configs", "pricing.example.json"))
	if err != nil {
		t.Fatal(err)
	}
	if p, ok := table.Lookup("my-custom-model"); !ok || len(p.Tiers) != 1 {
		t.Errorf("Lookup(my-custom-model) = %+v, %v; want one tier", p, ok)
	}
}

func TestLoadErrors(t *testing.T) {
	const rates = `"input_tokens": 1, "output_tokens": 1,
		"cache_creation_input_tokens": 1, "cache_read_input_tokens": 1`
	tests := []struct {
		name, content, wantErr string
	}{
		{"malformed", `{`, "unexpected EOF"},
		{"null", `null`, "must be an object"},
		{"array", `[]`, "cannot unmarshal"},
		{"trailing data", `{} {}`, "unexpected data"},
		{"missing field", `{"m": {"input_tokens": 1}}`, "missing output_tokens"},
		{"unknown field", `{"m": {"input": 1}}`, "unknown field"},
		{"negative", `{"m": {"input_tokens": -1}}`, "input_tokens must not be negative"},
		{"tier without threshold", `{"m": {` + rates + `, "tiers": [{` + rates + `}]}}`, "tier 1: above_tokens"},
		{"tier missing field", `{"m": {` + rates + `, "tiers": [{"above_tokens": 5}]}}`, "tier 1: missing input_tokens"},
		{"tier unknown field", `{"m": {` + rates + `, "tiers": [{"above": 5}]}}`, "unknown field"},
		{"tiers out of order", `{"m": {` + rates + `, "tiers": [{"above_tokens": 5, ` + rates + `},
			{"above_tokens": 5, ` + rates + `}]}}`, "tier 2: above_tokens"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(writeFile(t, tt.content))
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("Load error = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
	if _, err := Load(filepath.Join(t.TempDir(), "absent.json")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Load(absent) error = %v, want not-exist", err)
	}
}

func TestGeminiPrices(t *testing.T) {
	cost := func(name string, at time.Time, u model.Usage) float64 {
		return Default().Estimate([]model.Turn{{Model: name, Timestamp: at, Usage: u}}).Cost
	}
	million := model.Usage{OutputTokens: 1_000_000}
	newYear := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		name string
		at   time.Time
		u    model.Usage
		want float64
	}{
		{"gemini-3.8-flash", newYear.Add(-time.Second), million, 3.75},
		{"gemini-3.8-flash", newYear, million, 7.50},
		{"gemini-3.8-flash", time.Time{}, million, 3.75},
		{"gemini-3.1-pro", newYear, model.Usage{InputTokens: 200_000}, 0.40},
		{"gemini-3.1-pro", newYear, model.Usage{InputTokens: 100_000, CacheReadTokens: 150_000}, 0.46},
		{"gemini-3.5-flash-lite", newYear, million, 2.50},
		{"gemini-3.5-flash", newYear, million, 9},
		{"gemini-3.7-flash", newYear, million, 7.50},
		{"gemini-4-argon", newYear.AddDate(0, -2, 0), million, 10},
		{"gemini-4-argon", newYear, million, 20},
		{"gemini-helium", newYear.AddDate(0, 0, 11), model.Usage{CacheWriteTokens: 1_000_000}, 1.875},
		{"gemini-4-carbon", newYear, model.Usage{CacheWriteTokens: 1_000_000}, 4},
		{"gemini-4-carbon", newYear.AddDate(0, 0, 11), model.Usage{CacheWriteTokens: 1_000_000}, 5},
	} {
		if got := cost(tt.name, tt.at, tt.u); math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("%s at %v: cost %v, want %v", tt.name, tt.at, got, tt.want)
		}
	}
	if _, ok := Default().Lookup("gemini-3-pro"); ok {
		t.Error("gemini-3-pro has a price, but none is published")
	}
}
