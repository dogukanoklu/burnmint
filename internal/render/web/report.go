package web

import (
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"maps"
	"math"
	"slices"
	"time"

	"github.com/dogukanoklu/burnmint/assets/brand"
	"github.com/dogukanoklu/burnmint/internal/analytics"
	"github.com/dogukanoklu/burnmint/internal/model"
	"github.com/dogukanoklu/burnmint/internal/persona"
	"github.com/dogukanoklu/burnmint/internal/render/i18n"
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
	Providers []Provider
	Period    string
	Generated string
	Version   string
	Presets   []preset

	Total, Cost, Saved, HitRate string // headline
	SavedLabel                  string

	Live     bool
	Limits   bool // the live report shows the usage limits
	Partial  bool
	Badges   []reportBadge
	NoBadges bool // none is earned
	Data     reportData

	Gallery gallery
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

// reportData is read by the script of the report.
type reportData struct {
	Text     i18n.Text
	Format   i18n.Format
	Run      string `json:",omitempty"` // of a live report
	Interval int64  `json:",omitempty"` // milliseconds between updates of a live report
	usageData
}

// usageData holds sessions and the tables that they refer to. A live report
// receives it again with only the sessions that changed. Times are minutes
// since 1970 on the local clock, so that the script needs no time zone.
type usageData struct {
	Version   int64 `json:",omitempty"`
	Now       int64
	Providers []Provider
	Projects  []string
	Models    []reportModel
	Tools     []string
	Badges    map[string][]persona.Badge // by provider; "" stands for all
	Sessions  []reportSession
	Removed   []int `json:",omitempty"` // keys; to be applied before Sessions
}

type reportModel struct {
	Name   string
	Priced bool
}

type reportSession struct {
	Key      int `json:",omitempty"` // only in a live report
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
	styles, scripts := []string{"base.css", "report.css", "gallery.css"}, []string{"controls.js", "report.js", "gallery.js"}
	withLimits := d.Live != nil && d.Live.Limits
	if withLimits {
		styles, scripts = append(styles, "limits.css"), append([]string{"limits.js"}, scripts...)
	}
	style, err := assets(styles...)
	if err != nil {
		return err
	}
	script, err := assets(scripts...)
	if err != nil {
		return err
	}
	view := reportView{
		Locale:    l,
		Text:      text,
		Favicon:   favicon(),
		Style:     template.CSS(style),
		Script:    template.JS(script),
		Wordmark:  svg(brand.AnimatedWordmark),
		Providers: d.Providers,
		Period:    d.period(),
		Generated: l.Time(d.Generated.In(d.Location)),
		Version:   d.Version,

		Total:      l.Number(sum.Usage.Total()),
		Cost:       l.Cost(sum.Cost),
		HitRate:    l.Percent(analytics.CacheHitPercent(sum.Usage)),
		SavedLabel: text.CacheSaved,

		Live:    d.Live != nil,
		Limits:  withLimits,
		Partial: sum.Cost.Partial(),
		Data:    d.reportData(),
		Gallery: d.gallery(cards, nil),
	}
	view.Gallery.Note = text.CardScope
	for _, days := range []int{7, 30, 90} {
		view.Presets = append(view.Presets, preset{days, l.Count(days, text.Day)})
	}
	saving := sum.Cost
	if saving.CacheSaved < 0 {
		saving.CacheSaved = -saving.CacheSaved
		view.SavedLabel = text.CacheSurcharge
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
	return execute(w, "report.html.tmpl", view)
}

// ReportChanges writes what a live report needs to catch up as JSON: the
// sessions for whose index changed returns true, and the keys of removed ones.
// Unlike in ReportHTML, there may be no sessions.
func ReportChanges(w io.Writer, d Data, changed func(int) bool, removed []int) error {
	data := d.usageData(changed)
	data.Removed = removed
	return writeJSON(w, data)
}

// ReportCards writes the images of the cards as JSON, in the order of the
// gallery of a live report.
func ReportCards(w io.Writer, d Data) error {
	cards, err := MintmarkCards(d)
	if err != nil {
		return err
	}
	data := struct {
		Version int64
		Period  string
		Titles  []string
		Images  []template.URL
	}{Version: d.Live.Version, Period: d.period()}
	for _, c := range cards {
		data.Titles = append(data.Titles, c.Title)
		data.Images = append(data.Images, c.Image())
	}
	return writeJSON(w, data)
}

func writeJSON(w io.Writer, data any) error {
	if err := json.NewEncoder(w).Encode(data); err != nil {
		return fmt.Errorf("write report data: %w", err)
	}
	return nil
}

func (d Data) reportData() reportData {
	data := reportData{Text: d.Locale.Text, Format: d.Locale.Format(), usageData: d.usageData(func(int) bool { return true })}
	if d.Live != nil {
		data.Run = d.Live.Run
		data.Interval = d.Live.Interval.Milliseconds()
	}
	return data
}

// usageData includes the sessions for whose index include returns true.
func (d Data) usageData(include func(int) bool) usageData {
	data := usageData{
		Now: d.minutes(d.Generated), Providers: d.Providers,
		Badges: map[string][]persona.Badge{"": persona.Assign(d.Summary, d.Tools)},
	}
	if d.Live != nil {
		data.Version = d.Live.Version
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
	for i, s := range d.Sessions {
		if !include(i) {
			continue
		}
		row := reportSession{
			ID: s.ID, Provider: s.Provider, Project: int(projects.of(s.Project)), Last: d.minutes(s.LastActiveAt),
			Compactions: s.Compactions,
		}
		if d.Live != nil {
			row.Key = d.Live.Keys[i]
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
