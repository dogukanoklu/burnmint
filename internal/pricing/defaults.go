package pricing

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
