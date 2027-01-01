// Package term renders usage reports for terminals.
package term

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dogukanoklu/burnmint/internal/analytics"
	"github.com/dogukanoklu/burnmint/internal/model"
)

type style string

const (
	plain   style = ""
	bold    style = "\x1b[1m"
	dim     style = "\x1b[2m"
	red     style = "\x1b[31m"
	green   style = "\x1b[32m"
	yellow  style = "\x1b[33m"
	magenta style = "\x1b[35m"
	cyan    style = "\x1b[36m"
	reset         = "\x1b[0m"
)

const (
	labelWidth = 14
	valueWidth = 18
	barWidth   = 16
	topTools   = 6
)

// Options configures a Renderer.
type Options struct {
	Color    bool           // emit ANSI styles
	Bell     bool           // ring the terminal bell on alerts
	Location *time.Location // time zone of displayed times
	Home     string         // shown as "~" in project paths; empty to disable
}

// Renderer writes reports to a terminal.
type Renderer struct {
	w    io.Writer
	opts Options
}

// New returns a Renderer that writes to w.
func New(w io.Writer, opts Options) *Renderer {
	return &Renderer{w: w, opts: opts}
}

func (r *Renderer) paint(s style, text string) string {
	if !r.opts.Color || s == plain || text == "" {
		return text
	}
	return string(s) + text + reset
}

func (r *Renderer) time(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.In(r.opts.Location).Format(timeLayout)
}

func (r *Renderer) project(path string) string { return clean(ShortenHome(path, r.opts.Home)) }

// ShortenHome replaces the directory home at the start of a project path by
// "~". An empty home changes nothing.
func ShortenHome(path, home string) string {
	if home == "" || len(path) < len(home) || !strings.EqualFold(path[:len(home)], home) {
		return path
	}
	if rest := path[len(home):]; rest == "" || rest[0] == '/' {
		return "~" + rest
	}
	return path
}

// flush writes a finished report in one call.
func (r *Renderer) flush(b *strings.Builder) error {
	_, err := io.WriteString(r.w, b.String())
	return err
}

type column struct {
	title string
	right bool
	style style
}

// table writes rows aligned to the widest cell of each column. A nil row
// draws a rule.
func (r *Renderer) table(b *strings.Builder, columns []column, rows [][]string) {
	widths := make([]int, len(columns))
	total := 2 * (len(columns) - 1)
	for i, c := range columns {
		widths[i] = utf8.RuneCountInString(c.title)
		for _, row := range rows {
			if row != nil {
				widths[i] = max(widths[i], utf8.RuneCountInString(row[i]))
			}
		}
		total += widths[i]
	}
	rule := r.paint(dim, strings.Repeat("-", total)) + "\n"

	line := func(cell func(i int) (string, style)) {
		for i, c := range columns {
			text, s := cell(i)
			if i > 0 {
				b.WriteString("  ")
			}
			if i < len(columns)-1 || c.right {
				text = pad(text, widths[i], c.right)
			}
			b.WriteString(r.paint(s, text))
		}
		b.WriteByte('\n')
	}
	line(func(i int) (string, style) { return columns[i].title, bold })
	b.WriteString(rule)
	for _, row := range rows {
		if row == nil {
			b.WriteString(rule)
			continue
		}
		line(func(i int) (string, style) { return row[i], columns[i].style })
	}
}

func (r *Renderer) rule(b *strings.Builder) {
	b.WriteString(r.paint(dim, strings.Repeat("-", labelWidth+1+valueWidth)) + "\n")
}

func (r *Renderer) metric(b *strings.Builder, label, value string, s style) {
	b.WriteString(pad(label, labelWidth, false) + " " + r.paint(s, pad(value, valueWidth, true)) + "\n")
}

func (r *Renderer) field(b *strings.Builder, label, value string) {
	b.WriteString(r.paint(bold, pad(label, 8, false)+":") + " " + value + "\n")
}

func bloat(over150k, over200k, compactions, misses int) string {
	return fmt.Sprintf("150k+=%d  200k+=%d  compactions=%d  cache misses=%d",
		over150k, over200k, compactions, misses)
}

// Session renders the details of one session.
func (r *Renderer) Session(s analytics.SessionStats, models []analytics.ModelStats, top analytics.TopTurns) error {
	var b strings.Builder
	r.session(&b, s, models)
	r.topTurns(&b, "Top turns by cost:", top.ByCost)
	r.topTurns(&b, "Top turns by cache write:", top.ByCacheWrite)
	return r.flush(&b)
}

func (r *Renderer) session(b *strings.Builder, s analytics.SessionStats, models []analytics.ModelStats) {
	names := make([]string, len(models))
	for i, m := range models {
		names[i] = clean(m.Model)
	}
	if len(names) == 0 {
		names = []string{"unknown"}
	}
	length := "-"
	if !s.StartedAt.IsZero() {
		length = duration(s.LastActiveAt.Sub(s.StartedAt))
	}

	r.field(b, "Project", r.project(s.Project))
	r.field(b, "Session", fmt.Sprintf("%s  (Last activity: %s, Duration: %s)", shortID(s.ID), r.time(s.LastActiveAt), length))
	r.field(b, "Model", strings.Join(names, ", "))
	r.field(b, "Turns", fmt.Sprintf("%d  (Peak context: %s)", len(s.Turns), short(s.PeakContext)))
	if s.Over150k+s.Compactions+s.CacheMisses > 0 {
		r.field(b, "Bloat", bloat(s.Over150k, s.Over200k, s.Compactions, s.CacheMisses))
	}
	r.rule(b)
	r.metric(b, "Input", number(s.Usage.InputTokens), plain)
	r.metric(b, "Output", number(s.Usage.OutputTokens), plain)
	r.metric(b, "Cache Write", number(s.Usage.CacheWriteTokens), plain)
	r.metric(b, "Cache Read", number(s.Usage.CacheReadTokens), plain)
	r.metric(b, "Cache Hit", percent(analytics.CacheHitPercent(s.Usage)), plain)
	r.rule(b)
	r.metric(b, "Total", number(s.Usage.Total()), green)
	r.metric(b, "API Equiv.", cost(s.Cost), yellow)
	if s.Cost.CacheSaved != 0 || s.Cost.Partial() {
		r.metric(b, "Cache Saved", saved(s.Cost), magenta)
	}

	if len(s.ToolCounts) > 0 {
		tools := analytics.Tools([]model.Session{s.Session}).Tools
		var parts []string
		for _, t := range tools[:min(topTools, len(tools))] {
			parts = append(parts, fmt.Sprintf("%s=%d", clean(t.Name), t.Calls))
		}
		b.WriteString("\n" + r.paint(bold, "Top tools:") + " " + strings.Join(parts, ", ") + "\n")
	}
	if len(models) > 1 {
		r.models(b, models)
	}
}

func (r *Renderer) topTurns(b *strings.Builder, title string, turns []analytics.TurnStats) {
	if len(turns) == 0 {
		return
	}
	b.WriteString("\n" + r.paint(bold, title) + "\n")
	rows := make([][]string, len(turns))
	for i, t := range turns {
		note := ""
		if t.CacheMiss {
			note = "[cache miss]"
		} else if t.IsCompaction {
			note = "after compaction"
		}
		rows[i] = []string{
			fmt.Sprintf("#%d", t.Number), r.time(t.Timestamp), clean(t.Model),
			short(t.Usage.Context()), short(t.Usage.OutputTokens),
			short(t.Usage.CacheWriteTokens), short(t.Usage.CacheReadTokens),
			cost(t.Cost), note,
		}
	}
	r.table(b, []column{
		{title: "Turn", right: true}, {title: "Time"}, {title: "Model", style: cyan},
		{title: "Context", right: true}, {title: "Out", right: true},
		{title: "C.Write", right: true}, {title: "C.Read", right: true},
		{title: "Cost", right: true, style: yellow}, {title: "Note", style: red},
	}, rows)
}

func (r *Renderer) models(b *strings.Builder, models []analytics.ModelStats) {
	if len(models) == 0 {
		return
	}
	b.WriteString("\n" + r.paint(bold, "By model:") + "\n")
	rows := make([][]string, len(models))
	for i, m := range models {
		rows[i] = []string{
			clean(m.Model), number(int64(m.Turns)), short(m.Usage.OutputTokens),
			short(m.Usage.CacheWriteTokens), short(m.Usage.CacheReadTokens),
			short(m.Usage.Total()), cost(m.Cost),
		}
	}
	r.table(b, []column{
		{title: "Model", style: cyan}, {title: "Turns", right: true},
		{title: "Out", right: true}, {title: "C.Write", right: true},
		{title: "C.Read", right: true}, {title: "Total", right: true, style: green},
		{title: "Cost", right: true, style: yellow},
	}, rows)
}

// Sessions renders a table of sessions.
func (r *Renderer) Sessions(sessions []analytics.SessionStats) error {
	mixed := slices.ContainsFunc(sessions, func(s analytics.SessionStats) bool { return s.Provider != sessions[0].Provider })
	rows := make([][]string, len(sessions))
	for i, s := range sessions {
		rows[i] = []string{
			r.time(s.LastActiveAt), shortID(s.ID), number(int64(len(s.Turns))),
			short(s.PeakContext), number(int64(s.Over150k)), number(int64(s.Over200k)),
			number(int64(s.Compactions)), number(int64(s.CacheMisses)),
			short(s.Usage.OutputTokens), short(s.Usage.CacheWriteTokens), short(s.Usage.CacheReadTokens),
			percent(analytics.CacheHitPercent(s.Usage)), short(s.Usage.Total()), cost(s.Cost), r.project(s.Project),
		}
		if mixed {
			rows[i] = append(rows[i], clean(s.Provider))
		}
	}
	columns := []column{
		{title: "Date"}, {title: "Session", style: cyan}, {title: "Turns", right: true},
		{title: "Peak", right: true}, {title: "150k+", right: true}, {title: "200k+", right: true},
		{title: "Cmpct", right: true}, {title: "Miss", right: true},
		{title: "Out", right: true}, {title: "C.Write", right: true}, {title: "C.Read", right: true},
		{title: "Hit%", right: true}, {title: "Total", right: true, style: green},
		{title: "Cost", right: true, style: yellow}, {title: "Project"},
	}
	if mixed {
		columns = append(columns, column{title: "Tool"})
	}
	var b strings.Builder
	r.table(&b, columns, rows)
	return r.flush(&b)
}

// Projects renders a table of projects.
func (r *Renderer) Projects(projects []analytics.ProjectStats) error {
	rows := make([][]string, len(projects))
	for i, p := range projects {
		rows[i] = []string{
			truncateLeft(r.project(p.Project), 48), number(int64(p.Sessions)), number(int64(p.Turns)),
			percent(analytics.CacheHitPercent(p.Usage)), short(p.Usage.Total()),
			cost(p.Cost), saved(p.Cost), r.time(p.LastActiveAt),
		}
	}
	var b strings.Builder
	r.table(&b, []column{
		{title: "Project", style: cyan}, {title: "Sess", right: true}, {title: "Turns", right: true},
		{title: "Hit%", right: true}, {title: "Total", right: true, style: green},
		{title: "Cost", right: true, style: yellow}, {title: "Saved", right: true, style: magenta},
		{title: "Last Active"},
	}, rows)
	return r.flush(&b)
}

// Tools renders tool call counts.
func (r *Renderer) Tools(stats analytics.ToolStats) error {
	var b strings.Builder
	if stats.Calls == 0 {
		b.WriteString("No tool calls found.\n")
		return r.flush(&b)
	}
	fmt.Fprintf(&b, "%s (%s calls across %d sessions)\n\n",
		r.paint(bold, "Tool Usage"), number(int64(stats.Calls)), stats.Sessions)
	rows := make([][]string, len(stats.Tools))
	for i, t := range stats.Tools {
		rows[i] = []string{
			clean(t.Name), number(int64(t.Calls)), percent(stats.Percent(t.Calls)),
			bar(float64(t.Calls), float64(stats.Tools[0].Calls), barWidth),
		}
	}
	r.table(&b, []column{
		{title: "Tool", style: cyan}, {title: "Calls", right: true},
		{title: "Share", right: true}, {title: "Distribution", style: green},
	}, rows)
	return r.flush(&b)
}

// Window renders the totals of a rolling window.
func (r *Renderer) Window(sum analytics.Summary, hours float64, since time.Time) error {
	var b strings.Builder
	fmt.Fprintf(&b, "%s (since %s)\n", r.paint(bold, fmt.Sprintf("Rolling Window: last %gh", hours)), r.time(since))
	r.rule(&b)
	r.metric(&b, "Sessions", number(int64(sum.Sessions)), plain)
	r.metric(&b, "Turns", number(int64(sum.Turns)), plain)
	r.metric(&b, "Peak Context", number(sum.PeakContext), plain)
	r.metric(&b, "150k+ Turns", number(int64(sum.Over150k)), plain)
	r.metric(&b, "200k+ Turns", number(int64(sum.Over200k)), plain)
	r.metric(&b, "Compactions", number(int64(sum.Compactions)), plain)
	r.metric(&b, "Cache Misses", number(int64(sum.CacheMisses)), plain)
	r.metric(&b, "Input", number(sum.Usage.InputTokens), plain)
	r.metric(&b, "Output", number(sum.Usage.OutputTokens), plain)
	r.metric(&b, "Cache Write", number(sum.Usage.CacheWriteTokens), plain)
	r.metric(&b, "Cache Read", number(sum.Usage.CacheReadTokens), plain)
	r.metric(&b, "Cache Hit", percent(analytics.CacheHitPercent(sum.Usage)), plain)
	r.rule(&b)
	r.metric(&b, "Total", number(sum.Usage.Total()), green)
	r.metric(&b, "API Equiv.", cost(sum.Cost), yellow)
	if sum.Cost.CacheSaved != 0 || sum.Cost.Partial() {
		r.metric(&b, "Cache Saved", saved(sum.Cost), magenta)
	}
	r.models(&b, sum.Models)
	return r.flush(&b)
}

// Summary renders usage per day.
func (r *Renderer) Summary(sum analytics.Summary, label string) error {
	var highest float64
	for _, d := range sum.Days {
		highest = max(highest, d.Cost.Cost)
	}
	var rows [][]string
	for _, d := range sum.Days {
		rows = append(rows, []string{
			d.Date, number(int64(d.Turns)), short(d.Usage.InputTokens), short(d.Usage.OutputTokens),
			short(d.Usage.CacheWriteTokens), short(d.Usage.CacheReadTokens), short(d.Usage.Total()),
			cost(d.Cost), bar(d.Cost.Cost, highest, barWidth),
		})
	}
	rows = append(rows, nil, []string{
		"TOTAL", number(int64(sum.Turns)), short(sum.Usage.InputTokens), short(sum.Usage.OutputTokens),
		short(sum.Usage.CacheWriteTokens), short(sum.Usage.CacheReadTokens), short(sum.Usage.Total()),
		cost(sum.Cost), "",
	})

	var b strings.Builder
	fmt.Fprintf(&b, "%s (%d sessions, cache hit: %s, saved: %s)\n",
		r.paint(bold, "Summary: "+label), sum.Sessions,
		percent(analytics.CacheHitPercent(sum.Usage)), r.paint(magenta, saved(sum.Cost)))
	fmt.Fprintf(&b, "Peak context: %s  %s\n\n", short(sum.PeakContext),
		bloat(sum.Over150k, sum.Over200k, sum.Compactions, sum.CacheMisses))
	r.table(&b, []column{
		{title: "Date"}, {title: "Turns", right: true}, {title: "Input", right: true},
		{title: "Output", right: true}, {title: "C.Write", right: true}, {title: "C.Read", right: true},
		{title: "Total", right: true, style: green}, {title: "Cost", right: true, style: yellow},
		{title: "Spend", style: green},
	}, rows)
	r.models(&b, sum.Models)
	return r.flush(&b)
}
