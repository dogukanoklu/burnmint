package web

import (
	"html/template"
	"io"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"burnmint/assets/brand"
	"burnmint/internal/analytics"
	"burnmint/internal/model"
	"burnmint/internal/persona"
	"burnmint/internal/render/i18n"
)

// reportView is the input of the report template. The page shows the headline
// and badges as they are, and its script draws everything else from Data.
type reportView struct {
	Locale    *i18n.Locale
	Text      i18n.Text
	Favicon   template.URL
	Style     template.CSS
	Script    template.JS
	Wordmark  template.HTML
	Source    string
	Providers []Provider
	Period    string
	Generated string
	Presets   []preset

	Total, Cost, Saved, HitRate string // headline
	SavedLabel, SavedClass      string

	Partial  bool
	Badges   []reportBadge
	NoBadges bool // none is earned
	Data     reportData

	Gallery gallery
	Notes   []reportNote
}

// preset is a period that ends today.
type preset struct {
	Days  int
	Label string
}

type reportBadge struct {
	badge
	ID     persona.Badge
	Earned bool
}

// reportNote is a banknote that leads to the mintmark cards.
type reportNote struct {
	Card
	Index int
}

// Heading formats a section label.
func (v reportView) Heading(text string) string { return v.Locale.Upper(text) }

// reportData is read by the script of the report. Times are minutes since 1970
// on the local clock, so that the script needs no time zone.
type reportData struct {
	Text      i18n.Text
	Format    i18n.Format
	Now       int64
	Providers []Provider
	Projects  []string
	Models    []reportModel
	Tools     []string
	Badges    map[string][]persona.Badge // by provider
	Sessions  []reportSession
}

type reportModel struct {
	Name   string
	Priced bool
}

type reportSession struct {
	ID       string
	Provider string
	Project  int // index of the project
	Last     int64
	// Compactions and Tools hold only what no turn accounts for.
	Compactions int
	Tools       []int64 // pairs of tool and calls
	Turns       []reportTurn
}

// reportTurn lists the minutes since the previous turn, the model, the input,
// cache write, cache read, and output tokens, the cost and cache savings in
// millionths of a dollar, the flags, and the tools of a turn. It is a list to
// keep reports with many turns small.
type reportTurn []int64

// Flags of a turn.
const (
	turnMissedCache = 1 << iota
	turnAfterCompaction
	turnUndated
)

// ReportHTML writes the detailed report.
func ReportHTML(w io.Writer, d Data) error {
	l, text, sum := d.Locale, d.Locale.Text, d.Summary
	cards, err := MintmarkCards(d)
	if err != nil {
		return err
	}
	var style, script string
	for _, name := range []string{"report", "gallery"} {
		css, err := asset(name + ".css")
		if err != nil {
			return err
		}
		js, err := asset(name + ".js")
		if err != nil {
			return err
		}
		style, script = style+css, script+js
	}
	var titles []string
	for _, p := range d.Providers {
		titles = append(titles, p.Title)
	}
	view := reportView{
		Locale:    l,
		Text:      text,
		Favicon:   favicon(),
		Style:     template.CSS(style),
		Script:    template.JS(script),
		Wordmark:  svg(brand.AnimatedWordmark),
		Source:    strings.Join(titles, " + "),
		Providers: d.Providers,
		Period:    d.period(),
		Generated: l.Time(d.Generated.In(d.Location)),

		Total:      l.Number(sum.Usage.Total()),
		Cost:       l.Cost(sum.Cost),
		HitRate:    l.Percent(analytics.CacheHitPercent(sum.Usage)),
		SavedLabel: text.CacheSaved,
		SavedClass: "mint",

		Partial: sum.Cost.Partial(),
		Data:    d.reportData(),
		Gallery: d.gallery(cards, nil),
	}
	for _, days := range []int{7, 30, 90} {
		view.Presets = append(view.Presets, preset{days, l.Count(days, text.Day)})
	}
	saving := sum.Cost
	if saving.CacheSaved < 0 {
		saving.CacheSaved = -saving.CacheSaved
		view.SavedLabel, view.SavedClass = text.CacheSurcharge, "amber"
	}
	view.Saved = l.Saved(saving)

	earned := persona.Assign(sum, d.Tools)
	view.NoBadges = len(earned) == 0
	for _, id := range persona.All() {
		b, err := d.badge(id)
		if err != nil {
			return err
		}
		view.Badges = append(view.Badges, reportBadge{b, id, slices.Contains(earned, id)})
	}
	for i, c := range cards {
		if c.Animated {
			view.Notes = append(view.Notes, reportNote{c, i})
		}
	}
	return execute(w, "report.html.tmpl", view)
}

func (d Data) reportData() reportData {
	data := reportData{
		Text: d.Locale.Text, Format: d.Locale.Format(), Now: d.minutes(d.Generated), Providers: d.Providers,
		Badges: make(map[string][]persona.Badge),
	}
	for _, p := range d.Providers {
		var stats []analytics.SessionStats
		var sessions []model.Session
		for _, s := range d.Sessions {
			if s.Provider == p.Name {
				stats, sessions = append(stats, s), append(sessions, s.Session)
			}
		}
		data.Badges[p.Name] = persona.Assign(analytics.Summarize(stats, d.Prices, d.Location), analytics.Tools(sessions))
	}

	projects, models, tools := make(index), make(index), make(index)
	for _, s := range d.Sessions {
		row := reportSession{
			ID: s.ID, Provider: s.Provider, Project: int(projects.of(s.Project)), Last: d.minutes(s.LastActiveAt),
			Compactions: s.Compactions,
		}
		remaining := maps.Clone(s.ToolCounts)
		previous := int64(0)
		for _, t := range analytics.AnalyzeTurns(s.Turns, d.Prices) {
			at, flags := d.minutes(t.Timestamp), int64(0)
			if t.Timestamp.IsZero() {
				at, flags = row.Last, turnUndated
			}
			if t.CacheMiss {
				flags |= turnMissedCache
			}
			if t.IsCompaction {
				flags |= turnAfterCompaction
				row.Compactions = max(0, row.Compactions-1)
			}
			turn := reportTurn{
				at - previous, models.of(t.Model),
				t.Usage.InputTokens, t.Usage.CacheWriteTokens, t.Usage.CacheReadTokens, t.Usage.OutputTokens,
				micros(t.Cost.Cost), micros(t.Cost.CacheSaved), flags,
			}
			for _, name := range t.ToolNames {
				turn = append(turn, tools.of(name))
				remaining[name]--
			}
			row.Turns = append(row.Turns, turn)
			previous = at
		}
		for _, name := range slices.Sorted(maps.Keys(remaining)) {
			if n := remaining[name]; n > 0 {
				row.Tools = append(row.Tools, tools.of(name), int64(n))
			}
		}
		data.Sessions = append(data.Sessions, row)
	}
	data.Projects, data.Tools = projects.names(), tools.names()
	for _, name := range models.names() {
		_, priced := d.Prices.Lookup(name)
		data.Models = append(data.Models, reportModel{name, priced})
	}
	return data
}

// minutes converts t to minutes since 1970 on the local clock.
func (d Data) minutes(t time.Time) int64 {
	_, offset := t.In(d.Location).Zone()
	return int64(math.Floor(float64(t.Unix()+int64(offset)) / 60))
}

func micros(dollars float64) int64 { return int64(math.Round(dollars * 1e6)) }

// index numbers names in the order of their first use.
type index map[string]int64

func (x index) of(name string) int64 {
	i, ok := x[name]
	if !ok {
		i = int64(len(x))
		x[name] = i
	}
	return i
}

func (x index) names() []string {
	names := make([]string, len(x))
	for name, i := range x {
		names[i] = name
	}
	return names
}
