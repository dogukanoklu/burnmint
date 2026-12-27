package web

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"burnmint/internal/analytics"
	"burnmint/internal/render/i18n"
)

// Heat levels run from 0 (no usage) to heatLevels.
const heatLevels = 4

// heatLevel ranks value relative to highest. Every positive value is visible.
func heatLevel(value, highest int64) int {
	if value <= 0 || highest <= 0 {
		return 0
	}
	return max(1, int(math.Ceil(float64(value)/float64(highest)*heatLevels)))
}

type heatCell struct {
	X, Y  float64
	Level int
	Tip   string // empty without usage
}

type heatLabel struct {
	X, Y       float64
	Text, Full string
}

type heatmap struct {
	Width, Height float64
	Size          float64 // edge length of a cell
	Cells         []heatCell
	Rows, Columns []heatLabel
}

// usageByDate returns the parsed days with usage in ascending order.
func usageByDate(days []analytics.DayStats) ([]time.Time, error) {
	var dates []time.Time
	for _, d := range days {
		if d.Usage.Total() == 0 {
			continue
		}
		date, err := time.Parse(time.DateOnly, d.Date)
		if err != nil {
			return nil, fmt.Errorf("parse usage date: %w", err)
		}
		dates = append(dates, date)
	}
	return dates, nil
}

// newCalendar lays out daily usage with one column per week, starting on
// Monday. It ends with the last active week and covers at most a year.
func newCalendar(d Data, dates []time.Time) heatmap {
	const (
		minWeeks, maxWeeks = 30, 53
		size, pitch        = 12, 15
		left, top          = 46, 20
	)
	if len(dates) == 0 {
		return heatmap{}
	}
	l := d.Locale
	last := dates[len(dates)-1]
	monday := func(t time.Time) time.Time { return t.AddDate(0, 0, -(int(t.Weekday())+6)%7) }
	weeks := int(monday(last).Sub(monday(dates[0])).Hours()/24/7) + 1
	weeks = min(maxWeeks, max(minWeeks, weeks))
	start := monday(last).AddDate(0, 0, -7*(weeks-1))

	byDate := make(map[string]analytics.DayStats, len(d.Summary.Days))
	var highest int64
	for _, day := range d.Summary.Days {
		byDate[day.Date] = day
		if day.Date >= start.Format(time.DateOnly) {
			highest = max(highest, day.Usage.Total())
		}
	}
	m := heatmap{Width: float64(left + weeks*pitch), Height: top + 7*pitch, Size: size}
	for _, row := range []int{0, 2, 4} {
		m.Rows = append(m.Rows, heatLabel{X: left - 8, Y: float64(top + row*pitch + 10), Text: l.Weekday(time.Weekday(row + 1))})
	}
	labelled := -10 // week of the last month label
	for week := range weeks {
		for day := range 7 {
			date := start.AddDate(0, 0, week*7+day)
			if date.After(last) {
				break
			}
			if date.Day() == 1 && week-labelled >= 4 && week < weeks-1 {
				m.Columns = append(m.Columns, heatLabel{X: float64(left + week*pitch), Y: 12, Text: l.ShortMonth(date)})
				labelled = week
			}
			stats := byDate[date.Format(time.DateOnly)]
			cell := heatCell{X: float64(left + week*pitch), Y: float64(top + day*pitch), Level: heatLevel(stats.Usage.Total(), highest)}
			if cell.Level > 0 {
				cell.Tip = tip(l.Date(date), l.Text.Tokens+": "+l.Short(stats.Usage.Total()), l.Text.Cost+": "+l.Cost(stats.Cost),
					l.Text.Turn.Other+": "+l.Number(int64(stats.Turns)))
			}
			m.Cells = append(m.Cells, cell)
		}
	}
	return m
}

// newTrend lays out the daily usage of the largest projects over the last 30
// days of the period, one row per project.
func newTrend(d Data, dates []time.Time) heatmap {
	const (
		days, maxRows = 30, 8
		size, pitch   = 24, 30
		nameLength    = 24
		letterWidth   = 6.7 // of the 11px axis font
	)
	if len(dates) == 0 {
		return heatmap{}
	}
	l := d.Locale
	start := dates[len(dates)-1].AddDate(0, 0, -(days - 1))
	tokens := make(map[string]map[string]int64) // by project and date
	for _, s := range d.Sessions {
		if tokens[s.Project] == nil {
			tokens[s.Project] = make(map[string]int64)
		}
		for _, t := range s.Turns {
			at := t.Timestamp
			if at.IsZero() {
				at = s.LastActiveAt
			}
			if date := at.In(d.Location).Format(time.DateOnly); date >= start.Format(time.DateOnly) {
				tokens[s.Project][date] += t.Usage.Total()
			}
		}
	}
	total := func(project string) (sum int64) {
		for _, n := range tokens[project] {
			sum += n
		}
		return sum
	}
	projects := slices.DeleteFunc(slices.Collect(maps.Keys(tokens)), func(p string) bool { return total(p) == 0 })
	slices.SortFunc(projects, func(a, b string) int {
		return cmp.Or(cmp.Compare(total(b), total(a)), strings.Compare(a, b))
	})
	projects = projects[:min(maxRows, len(projects))]
	var highest int64
	for _, p := range projects {
		for _, n := range tokens[p] {
			highest = max(highest, n)
		}
	}

	longest := 0
	for _, p := range projects {
		longest = max(longest, len([]rune(truncate(folderName(p), nameLength))))
	}
	left := 20 + int(math.Ceil(float64(longest)*letterWidth))
	m := heatmap{Width: float64(left + days*pitch), Height: float64(len(projects)*pitch + 24), Size: size}
	for row, p := range projects {
		y := float64(row * pitch)
		m.Rows = append(m.Rows, heatLabel{X: float64(left - 12), Y: y + 16, Text: truncate(folderName(p), nameLength), Full: p})
		for i := range days {
			date := start.AddDate(0, 0, i)
			n := tokens[p][date.Format(time.DateOnly)]
			cell := heatCell{X: float64(left + i*pitch), Y: y, Level: heatLevel(n, highest)}
			if n > 0 {
				cell.Tip = tip(l.Isolate(folderName(p)), l.Date(date), l.Text.Tokens+": "+l.Short(n))
			}
			m.Cells = append(m.Cells, cell)
		}
	}
	for i := days - 1; i >= 0; i -= 7 {
		date := start.AddDate(0, 0, i)
		m.Columns = append(m.Columns, heatLabel{X: float64(left + i*pitch + size/2), Y: m.Height - 6, Text: date.Format("01-02")})
	}
	return m
}

// folderName returns the last folder of a project path.
func folderName(project string) string {
	if i := strings.LastIndexAny(strings.TrimRight(project, `/\`), `/\`); i >= 0 {
		return project[i+1:]
	}
	return project
}

func truncate(s string, length int) string {
	if r := []rune(s); len(r) > length {
		return string(r[:length-1]) + "…"
	}
	return s
}

// tip joins the lines of a tooltip.
func tip(lines ...string) string { return strings.Join(lines, "\n") }

// streaks returns the number of consecutive active days up to now, and the
// longest such run. A day without usage yet does not end the current streak.
func streaks(dates []time.Time, now time.Time) (current, longest int) {
	run := 0
	for i, date := range dates {
		if i > 0 && date.Equal(dates[i-1].AddDate(0, 0, 1)) {
			run++
		} else {
			run = 1
		}
		longest = max(longest, run)
	}
	if run > 0 {
		yesterday := now.AddDate(0, 0, -1).Format(time.DateOnly)
		if dates[len(dates)-1].Format(time.DateOnly) >= yesterday {
			current = run
		}
	}
	return current, longest
}

// hourChart shows the turns per hour of the day as an area.
type hourChart struct {
	Line, Area string
	Slots      []hourSlot
}

type hourSlot struct {
	X, Center, Y float64
	Label        string // axis label; empty for most hours
	Peak         string // number of turns; empty except for the highest value
	Tip          string
}

// Geometry of the hour chart, a 640x280 drawing.
const (
	hourLeft, hourSlotWidth = 20, 25
	hourTop, hourBottom     = 30, 244
)

func newHourChart(turns [24]int, l *i18n.Locale) hourChart {
	highest := max(1, slices.Max(turns[:]))
	var c hourChart
	var line strings.Builder
	for hour, n := range turns {
		s := hourSlot{X: float64(hourLeft + hour*hourSlotWidth)}
		s.Center = s.X + hourSlotWidth/2.0
		s.Y = hourBottom - float64(n)/float64(highest)*(hourBottom-hourTop)
		if hour%3 == 0 {
			s.Label = fmt.Sprintf("%02d:00", hour)
		}
		if n == highest && !slices.Contains(turns[:hour], n) {
			s.Peak = l.Number(int64(n))
		}
		if n > 0 {
			s.Tip = tip(l.Isolate(fmt.Sprintf("%02d:00–%02d:00", hour, hour+1)), l.Count(n, l.Text.Turn))
		}
		if hour == 0 {
			fmt.Fprintf(&line, "M%.1f %.1f", s.Center, s.Y)
		} else {
			// Horizontal tangents keep the curve between neighboring values.
			previous := c.Slots[hour-1]
			middle := (previous.Center + s.Center) / 2
			fmt.Fprintf(&line, "C%.1f %.1f %.1f %.1f %.1f %.1f", middle, previous.Y, middle, s.Y, s.Center, s.Y)
		}
		c.Slots = append(c.Slots, s)
	}
	c.Line = line.String()
	c.Area = fmt.Sprintf("%sV%dH%.1fZ", c.Line, hourBottom, c.Slots[0].Center)
	return c
}

// track is a row of a ranking with a bar.
type track struct {
	Name, Full  string
	Value, Note string
	Width       float64 // percent of the largest value
	Series      int     // color of the bar
}

const maxTracks = 5

// barWidth returns value as a percentage of highest.
func barWidth(value, highest int64) float64 {
	return float64(value) / float64(max(1, highest)) * 100
}

// projectTracks ranks projects by tokens.
func (d Data) projectTracks() []track {
	l := d.Locale
	projects := analytics.Projects(d.Sessions, analytics.SortTokens)
	highest := projects[0].Usage.Total()
	var tracks []track
	for _, p := range projects[:min(maxTracks, len(projects))] {
		tracks = append(tracks, track{
			Name: folderName(p.Project), Full: p.Project,
			Value: l.Short(p.Usage.Total()), Note: l.Cost(p.Cost),
			Width: barWidth(p.Usage.Total(), highest),
		})
	}
	return tracks
}

// modelTracks ranks models by tokens, in the colors of the usage chart.
func (d Data) modelTracks() []track {
	l := d.Locale
	var tracks []track
	for i, m := range d.Summary.Models {
		tracks = append(tracks, track{
			Name: m.Model, Full: m.Model,
			Value: l.Short(m.Usage.Total()), Note: l.Cost(m.Cost),
			Width:  barWidth(m.Usage.Total(), d.Summary.Models[0].Usage.Total()),
			Series: min(i, lastSeries),
		})
	}
	return tracks
}

// toolTracks ranks tools by calls.
func (d Data) toolTracks() []track {
	l := d.Locale
	var tracks []track
	for _, t := range d.Tools.Tools[:min(maxTracks, len(d.Tools.Tools))] {
		tracks = append(tracks, track{
			Name: t.Name, Full: t.Name,
			Value: l.Number(int64(t.Calls)), Note: l.Percent(d.Tools.Percent(t.Calls)),
			Width: barWidth(int64(t.Calls), int64(d.Tools.Tools[0].Calls)),
		})
	}
	return tracks
}

// tokensSince returns the tokens used in turns after cutoff.
func (d Data) tokensSince(cutoff time.Time) int64 {
	var n int64
	for _, s := range d.Sessions {
		for _, t := range s.Turns {
			if t.Timestamp.After(cutoff) {
				n += t.Usage.Total()
			}
		}
	}
	return n
}
