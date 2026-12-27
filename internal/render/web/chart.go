package web

import (
	"fmt"
	"math"
	"time"

	"burnmint/internal/analytics"
	"burnmint/internal/render/i18n"
)

// Geometry of the usage chart.
const (
	chartWidth  = 760
	chartHeight = 280
	plotLeft    = 56
	plotRight   = 752
	plotTop     = 24
	plotBottom  = 248
	maxBarWidth = 24
	maxLabels   = 10
	// maxDailyBars is the longest period shown per day. Longer periods are
	// shown per week to keep the bars legible.
	maxDailyBars = 120
	// lastSeries is the color shared by all models beyond the largest ones.
	lastSeries = 3
)

type chartSegment struct {
	Path   string
	Series int
}

type chartBar struct {
	Segments       []chartSegment
	SlotX, SlotW   float64 // full-height hover target
	Center         float64
	AxisLabel      string // empty if omitted to avoid overlaps
	Period         string
	Tokens, Cost   string
	Turns          string
	HitRate        string
	HasUsage, Peak bool
	Tip            string
	Top            float64
}

type chartTick struct {
	Y     float64
	Label string
}

type chartView struct {
	Weekly bool
	Bars   []chartBar
	Ticks  []chartTick
}

// newChart lays out token usage over time, including days without usage. Bars
// are stacked by model, in the order of models.
func newChart(days []analytics.DayStats, models []analytics.ModelStats, l *i18n.Locale) (chartView, error) {
	buckets, weekly, err := fillDays(days)
	if err != nil || len(buckets) == 0 {
		return chartView{}, err
	}
	var highest int64
	peak := 0
	for i, b := range buckets {
		if b.Usage.Total() > highest {
			highest, peak = b.Usage.Total(), i
		}
	}
	step := niceStep(float64(highest) / 4)
	limit := step * math.Max(1, math.Ceil(float64(highest)/step))

	view := chartView{Weekly: weekly}
	y := func(tokens float64) float64 {
		return plotBottom - tokens/limit*(plotBottom-plotTop)
	}
	for v := 0.0; v <= limit+step/2; v += step {
		view.Ticks = append(view.Ticks, chartTick{Y: y(v), Label: l.Tick(int64(v))})
	}

	series := make(map[string]int, len(models))
	for i, m := range models {
		series[m.Model] = min(i, lastSeries)
	}
	slot := float64(plotRight-plotLeft) / float64(len(buckets))
	width := min(maxBarWidth, max(1, slot-2))
	labelEvery := (len(buckets) + maxLabels - 1) / maxLabels
	for i, b := range buckets {
		x := plotLeft + slot*float64(i)
		bar := chartBar{
			SlotX: x, SlotW: slot, Center: x + slot/2,
			Period:   l.Isolate(b.Date),
			Tokens:   l.Short(b.Usage.Total()),
			Cost:     l.Cost(b.Cost),
			Turns:    l.Number(int64(b.Turns)),
			HitRate:  l.Percent(analytics.CacheHitPercent(b.Usage)),
			HasUsage: b.Usage.Total() > 0,
			Peak:     i == peak,
			Top:      y(float64(b.Usage.Total())),
		}
		if i%labelEvery == 0 {
			bar.AxisLabel = b.Date[len("2006-"):]
		}
		if bar.HasUsage {
			bar.Segments = stack(b, series, bar.Center-width/2, width, y)
			lines := []string{bar.Period, l.Text.Tokens + ": " + bar.Tokens, l.Text.Cost + ": " + bar.Cost,
				l.Text.Turn.Other + ": " + bar.Turns, l.Text.CacheHit + ": " + bar.HitRate}
			if len(models) > 1 {
				for _, m := range models[:min(lastSeries, len(models))] {
					var tokens int64
					for _, used := range b.Models { // a week repeats models
						if used.Model == m.Model {
							tokens += used.Usage.Total()
						}
					}
					if tokens > 0 {
						lines = append(lines, l.Isolate(m.Model)+": "+l.Short(tokens))
					}
				}
			}
			bar.Tip = tip(lines...)
		}
		view.Bars = append(view.Bars, bar)
	}
	return view, nil
}

// stack draws the usage of one bucket as segments, largest model at the bottom.
func stack(b analytics.DayStats, series map[string]int, x, width float64, y func(float64) float64) []chartSegment {
	var tokens [lastSeries + 1]int64
	last := 0
	for _, m := range b.Models {
		s := series[m.Model]
		tokens[s] += m.Usage.Total()
		last = max(last, s)
	}
	var segments []chartSegment
	bottom, sum := float64(plotBottom), int64(0)
	for s, n := range tokens {
		if n == 0 {
			continue
		}
		sum += n
		top := min(y(float64(sum)), bottom-1) // keep small values visible
		radius := 0.0
		if s == last {
			radius = min(4, width/2, bottom-top)
		}
		segments = append(segments, chartSegment{barPath(x, top, bottom, width, radius), s})
		bottom = top
		if width > 6 {
			bottom -= 2 // gap between segments
		}
	}
	return segments
}

// barPath draws a bar with rounded upper corners.
func barPath(x, top, bottom, width, r float64) string {
	return fmt.Sprintf("M%.1f %.1fV%.1fq0 %.1f %.1f %.1fh%.1fq%.1f 0 %.1f %.1fV%.1fz",
		x, bottom, top+r, -r, r, -r, width-2*r, r, r, r, bottom)
}

// niceStep rounds v up to 1, 2, or 5 times a power of ten.
func niceStep(v float64) float64 {
	if v <= 1 {
		return 1
	}
	power := math.Pow(10, math.Floor(math.Log10(v)))
	for _, factor := range []float64{1, 2, 5} {
		if v <= factor*power {
			return factor * power
		}
	}
	return 10 * power
}

// fillDays adds the missing days between the first and last day. Long periods
// are combined into weeks, named by their first day.
func fillDays(days []analytics.DayStats) (buckets []analytics.DayStats, weekly bool, err error) {
	if len(days) == 0 {
		return nil, false, nil
	}
	first, err := time.Parse(time.DateOnly, days[0].Date)
	if err != nil {
		return nil, false, fmt.Errorf("parse usage date: %w", err)
	}
	last, err := time.Parse(time.DateOnly, days[len(days)-1].Date)
	if err != nil {
		return nil, false, fmt.Errorf("parse usage date: %w", err)
	}
	byDate := make(map[string]analytics.DayStats, len(days))
	for _, d := range days {
		byDate[d.Date] = d
	}
	weekly = last.Sub(first) >= maxDailyBars*24*time.Hour
	for i, date := 0, first; !date.After(last); i, date = i+1, date.AddDate(0, 0, 1) {
		name := date.Format(time.DateOnly)
		if !weekly || i%7 == 0 {
			buckets = append(buckets, analytics.DayStats{Date: name})
		}
		b, d := &buckets[len(buckets)-1], byDate[name]
		b.Turns += d.Turns
		b.Usage = b.Usage.Add(d.Usage)
		b.Cost = b.Cost.Add(d.Cost)
		b.Models = append(b.Models, d.Models...)
	}
	return buckets, weekly, nil
}
