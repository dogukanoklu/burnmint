package pricing

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
)

// default1hMultiplier derives an omitted one-hour cache write rate from the
// input rate, following Anthropic's published pricing.
const default1hMultiplier = 2

type ratesJSON struct {
	Input        *float64 `json:"input_tokens"`
	Output       *float64 `json:"output_tokens"`
	CacheWrite5m *float64 `json:"cache_creation_input_tokens"`
	CacheWrite1h *float64 `json:"cache_creation_1h_input_tokens"`
	CacheRead    *float64 `json:"cache_read_input_tokens"`
}

type tierJSON struct {
	AboveTokens int64 `json:"above_tokens"`
	ratesJSON
}

type priceJSON struct {
	ratesJSON
	Tiers []tierJSON `json:"tiers"`
}

// Load returns the built-in prices overridden by the JSON file at path. An
// empty path returns the built-in prices alone.
//
// The file maps model names or prefixes to objects with these fields, in USD
// per million tokens:
//
//	input_tokens
//	output_tokens
//	cache_creation_input_tokens     five-minute cache writes
//	cache_creation_1h_input_tokens  one-hour cache writes; optional, defaults
//	                                to twice input_tokens
//	cache_read_input_tokens
//	tiers                           optional list of long-context rates
//
// Each tier repeats the rate fields and adds above_tokens, the context size
// beyond which it applies. An entry replaces the built-in price of the same
// name completely, including its tiers. Other fields are rejected, and all
// fields not marked optional are required, so that a mistake cannot price
// tokens at zero unnoticed.
func Load(path string) (*Table, error) {
	t := Default()
	if path == "" {
		return t, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read pricing file: %w", err)
	}
	overrides, err := parseOverrides(data)
	if err != nil {
		return nil, fmt.Errorf("parse pricing file %s: %w", path, err)
	}
	maps.Copy(t.prices, overrides)
	return t, nil
}

func parseOverrides(data []byte) (map[string]Price, error) {
	var entries map[string]priceJSON
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&entries); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("unexpected data after the JSON object")
	}
	if entries == nil {
		return nil, errors.New("top-level value must be an object")
	}

	overrides := make(map[string]Price, len(entries))
	for _, name := range slices.Sorted(maps.Keys(entries)) {
		if name == "" {
			return nil, errors.New("model name must not be empty")
		}
		p, err := entries[name].price()
		if err != nil {
			return nil, fmt.Errorf("model %q: %w", name, err)
		}
		overrides[strings.ToLower(name)] = p
	}
	return overrides, nil
}

func (p priceJSON) price() (Price, error) {
	base, err := p.rates()
	if err != nil {
		return Price{}, err
	}
	price := Price{Base: base}
	var previous int64
	for i, t := range p.Tiers {
		if t.AboveTokens <= previous {
			return Price{}, fmt.Errorf("tier %d: above_tokens must be positive and ascending", i+1)
		}
		previous = t.AboveTokens
		rates, err := t.rates()
		if err != nil {
			return Price{}, fmt.Errorf("tier %d: %w", i+1, err)
		}
		price.Tiers = append(price.Tiers, Tier{AboveTokens: t.AboveTokens, Rates: rates})
	}
	return price, nil
}

func (r ratesJSON) rates() (Rates, error) {
	if r.CacheWrite1h == nil && r.Input != nil {
		derived := *r.Input * default1hMultiplier
		r.CacheWrite1h = &derived
	}
	for _, f := range []struct {
		name  string
		value *float64
	}{
		{"input_tokens", r.Input},
		{"output_tokens", r.Output},
		{"cache_creation_input_tokens", r.CacheWrite5m},
		{"cache_creation_1h_input_tokens", r.CacheWrite1h},
		{"cache_read_input_tokens", r.CacheRead},
	} {
		if f.value == nil {
			return Rates{}, fmt.Errorf("missing %s", f.name)
		}
		if *f.value < 0 {
			return Rates{}, fmt.Errorf("%s must not be negative", f.name)
		}
	}
	return Rates{
		Input:        *r.Input,
		Output:       *r.Output,
		CacheWrite5m: *r.CacheWrite5m,
		CacheWrite1h: *r.CacheWrite1h,
		CacheRead:    *r.CacheRead,
	}, nil
}
