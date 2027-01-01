package web

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/dogukanoklu/burnmint/internal/analytics"
)

const (
	maxModels      = 4  // models on the comparison card, including "others"
	maxModelLength = 24 // characters of a model name
)

// modelView is a model on the cards about models.
type modelView struct {
	Name, Mark                    string // the mark stands for the name on coins
	Tokens, Share, Cost, CacheHit string
	X                             float64   // center of the stack
	Coins                         []float64 // top of each coin, from the lowest
	Top                           float64   // top of the stack
	Thickness                     float64   // of a coin
}

// mintView is a tool on the card that compares tools, drawn as a mint.
type mintView struct {
	Title, Tokens, Share   string
	Sessions, Turns        string
	Model, ModelTokens     string
	Offset, BarX, BarWidth float64
	Color, Class           string // of shapes and of text
}

// addTopModel describes the model with the most tokens.
func (v *cardView) addTopModel(d Data) {
	l, text := v.Locale, v.Locale.Text
	top := d.Summary.Models[0]
	tokens := top.Usage.Total()
	name := modelName(top.Model)
	v.TopModel = modelView{Name: l.Isolate(name), Mark: l.Isolate(mintMark(name))}
	v.TopModelTitle = capitalize(l, text.TopModel)
	v.ModelRing = d.ring(strings.ToUpper(name))

	var date string
	var most int64
	for _, day := range d.Summary.Days {
		for _, m := range day.Models {
			if n := m.Usage.Total(); m.Model == top.Model && n > most {
				date, most = day.Date, n
			}
		}
	}
	if t, err := time.Parse(time.DateOnly, date); err == nil {
		date = l.Date(t)
	}
	perMillion := ""
	if !top.Cost.Partial() {
		perMillion = capitalize(l, text.CostPerMillion) + ": " + l.Dollars(top.Cost.Cost/float64(tokens)*1e6)
	}
	average := l.Isolate("≈" + approximate(l, tokens/int64(top.Turns)))
	for i, f := range []award{
		{Title: v.T.FactShare, Value: l.Percent(v.share(d, tokens) * 100), Note: l.Short(tokens) + " " + text.Tokens},
		{Title: v.T.FactTurns, Value: l.Number(int64(top.Turns)), Note: capitalize(l, v.T.PerTurn) + ": " + average},
		{Title: v.T.FactCost, Value: l.Cost(top.Cost), Note: perMillion},
		{Title: v.T.BusiestDay, Value: date, Note: l.Short(most) + " " + text.Tokens},
	} {
		f.Column, f.Line = i%2, i/2
		v.ModelFacts = append(v.ModelFacts, f)
	}
}

// share returns the part of all tokens that n makes up.
func (cardView) share(d Data, n int64) float64 {
	return float64(n) / float64(d.Summary.Usage.Total())
}

// addModels compares the largest models as stacks of coins.
func (v *cardView) addModels(d Data) {
	const (
		ground, coinPitch = 1010, 26
		thinCoin          = 8 // for a share too small for a full coin
		columnPitch       = 234
	)
	l := v.Locale
	models := topModels(d.Summary.Models)
	largest := 0.0
	for _, m := range models {
		largest = max(largest, v.share(d, m.Usage.Total())*100)
	}
	// Every coin stands for the same share, chosen for at most 20 coins.
	perCoin := max(1, math.Ceil(largest/20))
	v.CoinNote = fmt.Sprintf(v.T.CoinFormat, l.WholePercent(perCoin))
	used := make(map[string]int)
	for i, m := range models {
		share := v.share(d, m.Usage.Total())
		row := modelView{
			Name: v.T.Others, Mark: "+",
			Tokens: l.Short(m.Usage.Total()), Share: l.Percent(share * 100),
			Cost: l.Cost(m.Cost), CacheHit: l.Percent(analytics.CacheHitPercent(m.Usage)),
			X:         cardWidth/2 + columnPitch*(float64(i)-float64(len(models)-1)/2),
			Thickness: coinPitch,
		}
		if m.Model != "" {
			name := modelName(m.Model)
			row.Mark = l.Isolate(mintMark(name))
			if used[name]++; used[name] > 1 {
				name = fmt.Sprintf("%s (%d)", name, used[name])
			}
			row.Name = l.Isolate(name)
		}
		coins := int(math.Round(share * 100 / perCoin))
		for n := range coins {
			row.Coins = append(row.Coins, ground-coinPitch*float64(n+1))
		}
		if coins == 0 {
			row.Coins, row.Thickness = []float64{ground - thinCoin}, thinCoin
		}
		row.Top = row.Coins[len(row.Coins)-1]
		v.Models = append(v.Models, row)
	}
	v.ModelsRemark = v.T.ModelOnly
	if len(models) > 1 {
		v.ModelsRemark = fmt.Sprintf(v.T.LeaderFormat, v.Models[0].Name)
	}
}

// topModels returns the largest models, followed by the combined remainder,
// which has no name, if there are more than maxModels.
func topModels(models []analytics.ModelStats) []analytics.ModelStats {
	if len(models) <= maxModels {
		return models
	}
	top := slices.Clone(models[:maxModels-1])
	var others analytics.ModelStats
	for _, m := range models[maxModels-1:] {
		others.Turns += m.Turns
		others.Usage = others.Usage.Add(m.Usage)
		others.Cost = others.Cost.Add(m.Cost)
	}
	return append(top, others)
}

// addMints compares the two tools with the most tokens. It adds nothing unless
// at least two were used.
func (v *cardView) addMints(d Data) {
	l, text := v.Locale, v.Locale.Text
	type tool struct {
		title string
		analytics.Summary
	}
	var tools []tool
	for _, p := range d.Providers {
		var sessions []analytics.SessionStats
		for _, s := range d.Sessions {
			if s.Provider == p.Name {
				sessions = append(sessions, s)
			}
		}
		if sum := analytics.Summarize(sessions, d.Prices, d.Location); sum.Usage.Total() > 0 {
			tools = append(tools, tool{p.Title, sum})
		}
	}
	if len(tools) < 2 {
		return
	}
	slices.SortStableFunc(tools, func(a, b tool) int { return cmp.Compare(b.Usage.Total(), a.Usage.Total()) })
	const width, gap = 936, 6
	x := float64(cardWidth-width) / 2
	for i, t := range tools[:2] {
		share := v.share(d, t.Usage.Total())
		m := mintView{
			Title: l.Isolate(t.title), Tokens: l.Short(t.Usage.Total()), Share: l.Percent(share * 100),
			Sessions: l.Number(int64(t.Sessions)), Turns: l.Count(t.Turns, text.Turn),
			Model: l.Isolate(modelName(t.Models[0].Model)), ModelTokens: l.Short(t.Models[0].Usage.Total()) + " " + text.Tokens,
			Offset: 480 * float64(i), BarX: x, BarWidth: max(3, width*share-gap), Color: v.TopicColors()[i], Class: []string{"mint", "amber"}[i],
		}
		x += width * share
		v.Mints = append(v.Mints, m)
	}
	v.MintsTitle = text.Comparison
	v.MintsRemark = fmt.Sprintf(v.T.LeaderFormat, v.Mints[0].Title)
}

// modelName derives a display name from a model ID: "claude-opus-5-6" is
// "Claude Opus 5.6". It drops release dates and the folders of local models.
func modelName(id string) string {
	id = id[strings.LastIndexAny(id, `/\`)+1:]
	var words []string
	number := false // the last word is part of a version
	for _, word := range strings.FieldsFunc(id, func(r rune) bool {
		return strings.ContainsRune("-_@:", r) || unicode.IsSpace(r) || !unicode.IsPrint(r)
	}) {
		digits := strings.Trim(word, "0123456789") == ""
		switch {
		case digits && len(word) >= 6: // a date
			continue
		case digits && number:
			words[len(words)-1] += "." + word
		default:
			first, size := utf8.DecodeRuneInString(word)
			words = append(words, string(unicode.ToUpper(first))+word[size:])
		}
		number = digits
	}
	name := []rune(strings.Join(words, " "))
	switch {
	case len(name) == 0:
		return "?"
	case len(name) > maxModelLength:
		return string(name[:maxModelLength-1]) + "…"
	default:
		return string(name)
	}
}

// mintMark returns up to three initials of a display name, without versions.
func mintMark(name string) string {
	var mark []rune
	for _, word := range strings.Fields(name) {
		if first, _ := utf8.DecodeRuneInString(word); unicode.IsLetter(first) && len(mark) < 3 {
			mark = append(mark, first)
		}
	}
	if len(mark) == 0 {
		return "?"
	}
	return string(mark)
}
