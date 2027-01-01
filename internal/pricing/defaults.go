package pricing

import "time"

// Built-in rates in USD per million tokens, from
// https://platform.claude.com/docs/en/about-claude/pricing (2026-12-27).
var (
	fable52 = flat(Rates{Input: 8, Output: 40, CacheWrite5m: 10, CacheWrite1h: 16, CacheRead: 0.20})
	fable51 = flat(Rates{Input: 10, Output: 50, CacheWrite5m: 12.50, CacheWrite1h: 20, CacheRead: 0.25})
	fable5  = flat(Rates{Input: 10, Output: 50, CacheWrite5m: 12.50, CacheWrite1h: 20, CacheRead: 1})

	opus55 = flat(Rates{Input: 4, Output: 20, CacheWrite5m: 5, CacheWrite1h: 8, CacheRead: 0.20})
	opus45 = flat(Rates{Input: 5, Output: 25, CacheWrite5m: 6.25, CacheWrite1h: 10, CacheRead: 0.50})
	opus4  = flat(Rates{Input: 15, Output: 75, CacheWrite5m: 18.75, CacheWrite1h: 30, CacheRead: 1.50})

	sonnet55 = flat(Rates{Input: 2, Output: 10, CacheWrite5m: 2.50, CacheWrite1h: 4, CacheRead: 0.10})
	sonnet5  = flat(Rates{Input: 2, Output: 10, CacheWrite5m: 2.50, CacheWrite1h: 4, CacheRead: 0.20})
	sonnet4  = flat(Rates{Input: 3, Output: 15, CacheWrite5m: 3.75, CacheWrite1h: 6, CacheRead: 0.30})

	haiku55 = Price{
		Base: Rates{Input: 0.10, Output: 0.50, CacheWrite5m: 0.125, CacheWrite1h: 0.20, CacheRead: 0.01},
		Tiers: []Tier{{
			AboveTokens: 100_000,
			Rates:       Rates{Input: 0.50, Output: 2.50, CacheWrite5m: 0.625, CacheWrite1h: 1, CacheRead: 0.05},
		}},
	}
	haiku45 = flat(Rates{Input: 1, Output: 5, CacheWrite5m: 1.25, CacheWrite1h: 2, CacheRead: 0.10})

	// The pricing page no longer lists Claude 3 models. These are their last
	// known rates.
	haiku35 = flat(Rates{Input: 0.80, Output: 4, CacheWrite5m: 1, CacheWrite1h: 1.60, CacheRead: 0.08})
	haiku3  = flat(Rates{Input: 0.25, Output: 1.25, CacheWrite5m: 0.30, CacheWrite1h: 0.50, CacheRead: 0.03})
)

// Gemini rates, from https://ai.google.dev/gemini-api/docs/pricing
// (2027-01-01). Storing context in the implicit cache has no surcharge, except
// for the cache writes of Gemini 4 models from January 12, 2027 on.
var (
	geminiCarbon   = gemini4(4, 20, 0.20)
	geminiNeon     = gemini4(3, 15, 0.15)
	geminiHelium   = gemini4(1.50, 7.50, 0.075)
	geminiHydrogen = gemini4(1.50, 7.50, 0.075)
	// Argon is deprecated. Its introductory price ended with November 2026.
	gemini4Argon = Price{
		Base: geminiRates(2, 10, 0.10),
		Next: &Change{time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), gemini(4, 20, 0.20)},
	}
	gemini31Pro = Price{
		Base:  geminiRates(2, 12, 0.20),
		Tiers: []Tier{{AboveTokens: 200_000, Rates: geminiRates(4, 18, 0.40)}},
	}
	// The introductory price of the 3.6 to 3.8 Flash models ends with 2026.
	gemini38Flash = Price{
		Base: geminiRates(0.75, 3.75, 0.075),
		Next: &Change{time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), gemini(1.50, 7.50, 0.15)},
	}
	gemini35FlashLite = gemini(0.30, 2.50, 0.03)
	gemini31FlashLite = gemini(0.25, 1.50, 0.025)
	gemini3Flash      = gemini(0.50, 3, 0.05)
	// From https://cloud.google.com/vertex-ai/generative-ai/pricing, as the
	// Gemini API no longer lists the model.
	gemini35Flash = gemini(1.50, 9, 0.15)
)

// gemini4 returns the price of a Gemini 4 model, whose cache writes cost 1.25
// times the input rate from January 12, 2027 on.
func gemini4(input, output, cacheRead float64) Price {
	later := geminiRates(input, output, cacheRead)
	later.CacheWrite5m, later.CacheWrite1h = 1.25*input, 1.25*input
	p := gemini(input, output, cacheRead)
	p.Next = &Change{time.Date(2027, 1, 12, 0, 0, 0, 0, time.UTC), flat(later)}
	return p
}

func geminiRates(input, output, cacheRead float64) Rates {
	return Rates{Input: input, Output: output, CacheWrite5m: input, CacheWrite1h: input, CacheRead: cacheRead}
}

func gemini(input, output, cacheRead float64) Price {
	return flat(geminiRates(input, output, cacheRead))
}

func flat(r Rates) Price { return Price{Base: r} }

// defaultPrices is keyed by model name prefix; the longest match wins, so
// "claude-opus-4" covers only the Opus 4 models without their own entry.
var defaultPrices = map[string]Price{
	"claude-fable-5-2":  fable52,
	"claude-fable-5-1":  fable51,
	"claude-fable-5":    fable5,
	"claude-mythos-5-2": fable52,
	"claude-mythos-5-1": fable51,
	"claude-mythos-5":   fable5,

	"claude-opus-5-6": opus55,
	"claude-opus-5-5": opus55,
	"claude-opus-5":   opus45,
	"claude-opus-4-8": opus45,
	"claude-opus-4-7": opus45,
	"claude-opus-4-6": opus45,
	"claude-opus-4-5": opus45,
	"claude-opus-4":   opus4, // Opus 4 and 4.1

	"claude-sonnet-5-6": sonnet55,
	"claude-sonnet-5-5": sonnet55,
	"claude-sonnet-5":   sonnet5,
	"claude-sonnet-4":   sonnet4, // Sonnet 4, 4.5, and 4.6

	"claude-haiku-5-5": haiku55,
	"claude-haiku-4":   haiku45,

	"claude-3-7-sonnet": sonnet4,
	"claude-3-5-sonnet": sonnet4,
	"claude-3-5-haiku":  haiku35,
	"claude-3-opus":     opus4,
	"claude-3-sonnet":   sonnet4,
	"claude-3-haiku":    haiku3,

	"gemini-4-argon":        gemini4Argon,
	"gemini-4-carbon":       geminiCarbon,
	"gemini-4-neon":         geminiNeon,
	"gemini-helium":         geminiHelium,
	"gemini-4-hydrogen":     geminiHydrogen,
	"gemini-3.8-flash":      gemini38Flash,
	"gemini-3.7-flash":      gemini38Flash,
	"gemini-3.6-flash":      gemini38Flash,
	"gemini-3.5-flash":      gemini35Flash,
	"gemini-3.5-flash-lite": gemini35FlashLite,
	"gemini-3.1-pro":        gemini31Pro,
	"gemini-3.1-flash-lite": gemini31FlashLite,
	"gemini-3-flash":        gemini3Flash,
}

// families lists the prices used when no table entry matches a model, in match
// order. Unrecognized models are most likely new, so each family uses the
// price of its latest known model.
var families = []struct {
	name  string
	price Price
}{
	{"fable", fable52},
	{"opus", opus55},
	{"sonnet", sonnet55},
	{"haiku", haiku55},
}
