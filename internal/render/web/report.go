package web

import (
	"html/template"
	"io"
	"time"

	"burnmint/assets/brand"
	"burnmint/internal/analytics"
	"burnmint/internal/pricing"
	"burnmint/internal/render/i18n"
)

// topTurns is the number of costliest turns listed per session.
const topTurns = 5

type reportMetric struct {
	Label, Value, Class string
}

type reportTurn struct {
	Number, Time, Model         string
	Context, Output             string
	CacheWrite, CacheRead, Cost string
	CacheMiss                   string // label of the marker; empty if not a miss
}

// reportSession is a table row. The Sort fields hold the raw column values.
type reportSession struct {
	ID, ShortID, Project, Date string
	Turns, Peak, HitRate       string
	Misses, Tokens, Cost       string

	SortDate                    int64
	SortTurns, SortMisses       int
	SortPeak, SortTokens        int64
	SortHitRate, SortCost       float64
	CostliestTurns, MissedTurns []reportTurn
}

type reportView struct {
	Locale    *i18n.Locale
	Text      i18n.Text
	Favicon   template.URL
	Style     template.CSS
	Script    template.JS
	Wordmark  template.HTML
	Provider  string
	Period    string
	Generated string

	Total, Cost, Saved, HitRate string // headline
	SavedLabel, SavedClass      string
	Recent                      string // tokens of the last 24 hours; empty if none

	Projects, Models, Tools []track
	Activity                []reportMetric
	Calendar, Trend         heatmap
	Chart                   chartView
	Hours                   hourChart
	Metrics                 []reportMetric
	Partial                 bool
	Badges                  []badge
	Sessions                []reportSession

	Gallery gallery
	Notes   []reportNote
}

// reportNote is a banknote that leads to the wrapped cards.
type reportNote struct {
	Card
	Index int
}

// Heading formats a section label.
func (v reportView) Heading(text string) string { return v.Locale.Upper(text) }

// HeatLevels lists the steps of the heatmap legend.
func (reportView) HeatLevels() []int { return []int{0, 1, 2, 3, 4} }

// ReportHTML writes the detailed report.
func ReportHTML(w io.Writer, d Data) error {
	badges, err := d.badges()
	if err != nil {
		return err
	}
	l, text, sum := d.Locale, d.Locale.Text, d.Summary
	chart, err := newChart(sum.Days, sum.Models, l)
	if err != nil {
		return err
	}
	dates, err := usageByDate(sum.Days)
	if err != nil {
		return err
	}
	cards, err := WrappedCards(d)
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

	topTool := "-"
	if len(d.Tools.Tools) > 0 {
		topTool = d.Tools.Tools[0].Name
	}
	topModel := "-"
	if len(sum.Models) > 0 {
		topModel = sum.Models[0].Model
	}
	costliestSession, costliestTurn := d.costliest()
	current, longest := streaks(dates, d.Generated.In(d.Location))
	recent := ""
	if n := d.tokensSince(d.Generated.Add(-24 * time.Hour)); n > 0 {
		recent = l.Short(n)
	}
	view := reportView{
		Locale:    l,
		Text:      text,
		Favicon:   favicon(),
		Style:     template.CSS(style),
		Script:    template.JS(script),
		Wordmark:  svg(brand.AnimatedWordmark),
		Provider:  d.Provider,
		Period:    d.period(),
		Generated: l.Time(d.Generated.In(d.Location)),

		Total:   l.Number(sum.Usage.Total()),
		Cost:    l.Cost(sum.Cost),
		HitRate: l.Percent(analytics.CacheHitPercent(sum.Usage)),
		Recent:  recent,

		Projects: d.projectTracks(),
		Models:   d.modelTracks(),
		Tools:    d.toolTracks(),
		Activity: []reportMetric{
			{text.ActiveDays, l.Number(int64(len(dates))), ""},
			{text.CurrentStreak, l.Count(current, text.Day), ""},
			{text.LongestStreak, l.Count(longest, text.Day), ""},
			{text.Session.Other, l.Number(int64(sum.Sessions)), ""},
		},
		Calendar: newCalendar(d, dates),
		Trend:    newTrend(d, dates),
		Chart:    chart,
		Hours:    newHourChart(sum.TurnsByHour, l),
		Metrics: []reportMetric{
			{text.Turn.Other, l.Number(int64(sum.Turns)), ""},
			{text.PeakContext, l.Short(sum.PeakContext), ""},
			{text.CacheMisses, l.Number(int64(sum.CacheMisses)), ""},
			{text.Output, l.Short(sum.Usage.OutputTokens), ""},
			{text.TopModel, l.Isolate(topModel), ""},
			{text.TopTool, l.Isolate(topTool), ""},
			{text.TopSession, l.Cost(costliestSession), "amber"},
			{text.TopTurn, l.Cost(costliestTurn), "amber"},
		},
		Partial: sum.Cost.Partial(),
		Badges:  badges,
		Gallery: d.gallery(cards, nil),
	}
	for i, c := range cards {
		if c.Animated {
			view.Notes = append(view.Notes, reportNote{c, i})
		}
	}
	saving := sum.Cost
	view.SavedLabel, view.SavedClass = text.CacheSaved, "mint"
	if saving.CacheSaved < 0 {
		saving.CacheSaved = -saving.CacheSaved
		view.SavedLabel, view.SavedClass = text.CacheSurcharge, "amber"
	}
	view.Saved = l.Saved(saving)
	for _, s := range d.Sessions {
		view.Sessions = append(view.Sessions, d.reportSession(s))
	}
	return execute(w, "report.html.tmpl", view)
}

// costliest returns the highest cost of a single session and a single turn.
func (d Data) costliest() (session, turn pricing.Estimate) {
	for i, s := range d.Sessions {
		if i == 0 || s.Cost.Cost > session.Cost {
			session = s.Cost
		}
		if top := analytics.RankTurns(s.Turns, d.Prices, 1).ByCost; len(top) > 0 && top[0].Cost.Cost > turn.Cost {
			turn = top[0].Cost
		}
	}
	return session, turn
}

func (d Data) reportSession(s analytics.SessionStats) reportSession {
	l := d.Locale
	hit := analytics.CacheHitPercent(s.Usage)
	row := reportSession{
		ID:      s.ID,
		ShortID: s.ID[:min(8, len(s.ID))],
		Project: s.Project,
		Date:    l.Time(s.LastActiveAt.In(d.Location)),
		Turns:   l.Number(int64(len(s.Turns))),
		Peak:    l.Short(s.PeakContext),
		HitRate: l.Percent(hit),
		Misses:  l.Number(int64(s.CacheMisses)),
		Tokens:  l.Short(s.Usage.Total()),
		Cost:    l.Cost(s.Cost),

		SortDate:    s.LastActiveAt.Unix(),
		SortTurns:   len(s.Turns),
		SortMisses:  s.CacheMisses,
		SortPeak:    s.PeakContext,
		SortTokens:  s.Usage.Total(),
		SortHitRate: hit,
		SortCost:    s.Cost.Cost,
	}
	for _, t := range analytics.RankTurns(s.Turns, d.Prices, topTurns).ByCost {
		row.CostliestTurns = append(row.CostliestTurns, d.reportTurn(t))
	}
	for _, t := range analytics.AnalyzeTurns(s.Turns, d.Prices) {
		if t.CacheMiss {
			row.MissedTurns = append(row.MissedTurns, d.reportTurn(t))
		}
	}
	return row
}

func (d Data) reportTurn(t analytics.TurnStats) reportTurn {
	l := d.Locale
	when := t.Timestamp
	if !when.IsZero() {
		when = when.In(d.Location)
	}
	miss := ""
	if t.CacheMiss {
		miss = l.Text.CacheMisses
	}
	return reportTurn{
		Number:     l.Isolate("#" + l.Number(int64(t.Number))),
		Time:       l.Time(when),
		Model:      t.Model,
		Context:    l.Short(t.Usage.Context()),
		Output:     l.Short(t.Usage.OutputTokens),
		CacheWrite: l.Short(t.Usage.CacheWriteTokens),
		CacheRead:  l.Short(t.Usage.CacheReadTokens),
		Cost:       l.Cost(t.Cost),
		CacheMiss:  miss,
	}
}
