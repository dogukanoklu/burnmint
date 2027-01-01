package web

import (
	"strings"
	"testing"
	"time"

	"github.com/dogukanoklu/burnmint/internal/analytics"
	"github.com/dogukanoklu/burnmint/internal/model"
	"github.com/dogukanoklu/burnmint/internal/render/i18n"
)

// modelData returns the usage of one session per model. A model's provider
// comes before the colon.
func modelData(t *testing.T, lang string, tokens map[string]int64) Data {
	t.Helper()
	d := testData(t, lang)
	var sessions []model.Session
	start := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	for key, n := range tokens {
		provider, name, _ := strings.Cut(key, ":")
		s := model.Session{ID: key, Provider: provider, Project: "/dev/app", LastActiveAt: start.AddDate(0, 0, 1)}
		s.AddTurn(model.Turn{Timestamp: start, Model: name, Usage: model.Usage{InputTokens: n / 4}})
		s.AddTurn(model.Turn{Timestamp: start.AddDate(0, 0, 1), Model: name, Usage: model.Usage{CacheReadTokens: n - n/4}})
		sessions = append(sessions, s)
	}
	d.Sessions = analytics.Sessions(sessions, d.Prices, analytics.SortDate)
	d.Summary = analytics.Summarize(d.Sessions, d.Prices, time.UTC)
	d.Tools = analytics.Tools(sessions)
	d.Providers = []Provider{{"claude", "Claude Code"}, {"antigravity", "Antigravity"}}
	return d
}

func TestModelName(t *testing.T) {
	for id, want := range map[string][2]string{
		"claude-opus-5-6":               {"Claude Opus 5.6", "CO"},
		"claude-haiku-4-5-20251001":     {"Claude Haiku 4.5", "CH"},
		"gemini-3.1-flash-lite":         {"Gemini 3.1 Flash Lite", "GFL"},
		"/home/dev/models/my_model":     {"My Model", "MM"},
		"a-model-with-a-very-long-name": {"A Model With A Very Lon…", "AMW"},
		"":                              {"?", "?"},
	} {
		if name := modelName(id); name != want[0] || mintMark(name) != want[1] {
			t.Errorf("modelName(%q) = %q with mark %q, want %q", id, name, mintMark(name), want)
		}
	}
}

func TestModelCards(t *testing.T) {
	d := modelData(t, "en", map[string]int64{
		"claude:claude-opus-5-6": 500_000, "claude:claude-sonnet-5-6": 300_000, "antigravity:gemini-3.1-pro": 180_000,
		"antigravity:mystery": 12_000, "claude:claude-haiku-5-5": 8_000,
	})
	v, err := newCardView(d)
	if err != nil {
		t.Fatal(err)
	}
	if day := v.ModelFacts[3]; v.TopModel.Name != "Claude Opus 5.6" || v.ModelFacts[0].Value != "50.0%" || day.Value != "January 11, 2026" || day.Note != "375.0k tokens" {
		t.Errorf("top model %q with %+v", v.TopModel.Name, v.ModelFacts)
	}
	want := []struct {
		name, share, cache string
		coins              int
	}{{"Claude Opus 5.6", "50.0%", "75.0%", 17}, {"Claude Sonnet 5.6", "30.0%", "75.0%", 10}, {"Gemini 3.1 Pro", "18.0%", "75.0%", 6}, {"Others", "2.0%", "75.0%", 1}}
	if len(v.Models) != len(want) {
		t.Fatalf("%d models, want %d", len(v.Models), len(want))
	}
	for i, w := range want {
		if m := v.Models[i]; m.Name != w.name || m.Share != w.share || m.CacheHit != w.cache || len(m.Coins) != w.coins {
			t.Errorf("model %d = %+v, want %+v", i, m, w)
		}
	}
	if !strings.HasPrefix(v.Models[3].Cost, "~$") {
		t.Errorf("others cost %q, want a partial cost", v.Models[3].Cost)
	}
	if len(v.Mints) != 2 || v.Mints[0].Title != "Claude Code" || v.Mints[0].Sessions != "3" || v.Mints[1].Model != "Gemini 3.1 Pro" || v.Mints[1].Share != "19.2%" {
		t.Errorf("mints = %+v", v.Mints)
	}
}

// The card that compares tools needs usage of two of them.
func TestToolsCard(t *testing.T) {
	for _, lang := range i18n.Codes() {
		both := renderCards(t, modelData(t, lang, map[string]int64{"claude:claude-opus-5-6": 1000, "antigravity:mystery": 500}))
		if len(both) != 15 || both[12].Name != "13-tools" || both[14].Name != "15-banknote-back" {
			t.Errorf("%s: two tools: %d cards, want 15 that end with the tools and the banknotes", lang, len(both))
		}
		one := renderCards(t, modelData(t, lang, map[string]int64{"antigravity:mystery": 500}))
		if len(one) != 14 || one[12].Name != "13-banknote" {
			t.Errorf("%s: one tool: %d cards, want 14 that end with the banknotes", lang, len(one))
		}
		for _, c := range one[10:12] {
			if out := string(c.SVG); !strings.Contains(out, "n/a") || strings.Contains(out, "$0.00") {
				t.Errorf("%s: %s does not mark an unknown price", lang, c.Name)
			}
		}
	}
}

// Only the coin of the intro names the set; the receipt and the banknote keep
// the name of the mint.
func TestCoinName(t *testing.T) {
	cards := renderCards(t, testData(t, "en"))
	if out := string(cards[0].SVG); !strings.Contains(out, "✦ MINTMARK ✦") || strings.Contains(out, "TOKEN MINT") {
		t.Error("the coin is not marked MINTMARK")
	}
	for _, i := range []int{6, 12} {
		if !strings.Contains(string(cards[i].SVG), "TOKEN MINT") {
			t.Errorf("%s lost the name of the mint", cards[i].Name)
		}
	}
}
