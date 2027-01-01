// Package pricing estimates API-equivalent costs from token usage.
//
// Estimates use standard global API rates. They exclude modifiers such as fast
// mode, batch discounts, and regional inference, and per-request tool fees.
package pricing

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/dogukanoklu/burnmint/internal/model"
)

const tokensPerUnit = 1_000_000

// Rates holds prices in USD per million tokens.
type Rates struct {
	Input        float64
	Output       float64
	CacheWrite5m float64
	CacheWrite1h float64
	CacheRead    float64
}

func (r Rates) cost(u model.Usage) float64 {
	return (float64(u.InputTokens)*r.Input +
		float64(u.OutputTokens)*r.Output +
		float64(u.CacheWriteTokens-u.CacheWrite1hTokens)*r.CacheWrite5m +
		float64(u.CacheWrite1hTokens)*r.CacheWrite1h +
		float64(u.CacheReadTokens)*r.CacheRead) / tokensPerUnit
}

// cacheSaved returns the cost of u without a cache minus its actual cost. Cache
// writes cost more than plain input, so the result is negative if too little of
// the cache is read back.
func (r Rates) cacheSaved(u model.Usage) float64 {
	uncached := Rates{Input: r.Input, Output: r.Output, CacheWrite5m: r.Input, CacheWrite1h: r.Input, CacheRead: r.Input}
	return uncached.cost(u) - r.cost(u)
}

// Tier holds the rates of turns whose context exceeds a threshold.
type Tier struct {
	AboveTokens int64
	Rates       Rates
}

// Price is the full price of a model.
type Price struct {
	Base  Rates
	Tiers []Tier // in ascending order of AboveTokens
	// Next replaces the price for turns from its date on. It covers price
	// changes announced in advance.
	Next *Change
}

// Change is a price that applies from a date on.
type Change struct {
	From time.Time
	Price
}

// on returns the price at the given time. Undated turns get the first price.
func (p Price) on(at time.Time) Price {
	for p.Next != nil && !at.Before(p.Next.From) {
		p = p.Next.Price
	}
	return p
}

// RatesFor returns the rates for a turn with the given context size. They
// apply to all tokens of the turn, not only to those above a threshold.
func (p Price) RatesFor(context int64) Rates {
	rates := p.Base
	for _, t := range p.Tiers {
		if context <= t.AboveTokens {
			break
		}
		rates = t.Rates
	}
	return rates
}

// Table maps model names to prices.
type Table struct {
	prices map[string]Price // keyed by lowercase model name or prefix
}

// Default returns a table of the built-in prices.
func Default() *Table {
	return &Table{prices: maps.Clone(defaultPrices)}
}

// Lookup returns the price of a model, preferring an exact match, then the
// longest matching prefix, then the model family. It reports false if the
// model is unpriced. Matching ignores case.
func (t *Table) Lookup(name string) (Price, bool) {
	name = strings.ToLower(name)
	if p, ok := t.prices[name]; ok {
		return p, true
	}
	var longest string
	for prefix := range t.prices {
		if len(prefix) > len(longest) && strings.HasPrefix(name, prefix) {
			longest = prefix
		}
	}
	if longest != "" {
		return t.prices[longest], true
	}
	for _, f := range families {
		if strings.Contains(name, f.name) {
			return f.price, true
		}
	}
	return Price{}, false
}

// Estimate is the API-equivalent cost of some usage, in USD.
type Estimate struct {
	Cost float64
	// CacheSaved is the net cost avoided by caching: the discount on cache reads
	// less the surcharge on cache writes. It can be negative.
	CacheSaved float64
	// Unpriced lists the models excluded from Cost, in sorted order. If it is
	// not empty, Cost is only partial and must not be shown as exact.
	Unpriced []string
}

// Partial reports whether Cost excludes some usage.
func (e Estimate) Partial() bool { return len(e.Unpriced) > 0 }

// Add returns the sum of e and f.
func (e Estimate) Add(f Estimate) Estimate {
	unpriced := slices.Concat(e.Unpriced, f.Unpriced)
	slices.Sort(unpriced)
	return Estimate{
		Cost:       e.Cost + f.Cost,
		CacheSaved: e.CacheSaved + f.CacheSaved,
		Unpriced:   slices.Compact(unpriced),
	}
}

// Estimate returns the combined cost of turns. It prices each turn on its own
// because tiered rates depend on the context size of the individual turn. Turns
// without tokens cost nothing whatever their model, so they are never unpriced.
func (t *Table) Estimate(turns []model.Turn) Estimate {
	var e Estimate
	unpriced := make(map[string]bool)
	for _, turn := range turns {
		if turn.Usage.Total() == 0 {
			continue
		}
		p, ok := t.Lookup(turn.Model)
		if !ok {
			unpriced[turn.Model] = true
			continue
		}
		r := p.on(turn.Timestamp).RatesFor(turn.Usage.Context())
		e.Cost += r.cost(turn.Usage)
		e.CacheSaved += r.cacheSaved(turn.Usage)
	}
	e.Unpriced = slices.Sorted(maps.Keys(unpriced))
	return e
}
