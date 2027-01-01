package export

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/dogukanoklu/burnmint/internal/analytics"
)

const timeLayout = "2006-01-02 15:04"

func writeCSV(w io.Writer, header []string, rows [][]any) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(header); err != nil {
		return err
	}
	for _, row := range rows {
		record := make([]string, len(row))
		for i, v := range row {
			if f, ok := v.(float64); ok {
				record[i] = strconv.FormatFloat(f, 'f', -1, 64)
			} else {
				record[i] = fmt.Sprint(v)
			}
		}
		if err := cw.Write(record); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// SessionsCSV writes one row per session, with times in loc.
func SessionsCSV(w io.Writer, sessions []analytics.SessionStats, loc *time.Location) error {
	rows := make([][]any, len(sessions))
	for i, s := range sessions {
		u, c := s.Usage, cost(s.Cost)
		rows[i] = []any{
			s.LastActiveAt.In(loc).Format(timeLayout), s.ID, len(s.Turns), s.PeakContext,
			s.Over200k, s.Compactions, u.OutputTokens, u.CacheWriteTokens, u.CacheReadTokens,
			round(analytics.CacheHitPercent(u), 2), u.Total(), c.Cost, c.CacheSaved, s.Project,
			s.Over150k, s.CacheMisses, u.InputTokens, u.CacheWrite1hTokens, c.Partial, s.Provider,
		}
	}
	return writeCSV(w, []string{
		"date", "session_id", "turns", "peak_ctx",
		"over_200k", "compactions", "out", "cache_write", "cache_read",
		"hit_pct", "total", "cost_usd", "cache_saved_usd", "project",
		"over_150k", "cache_misses", "input", "cache_write_1h", "cost_is_partial", "provider",
	}, rows)
}

// ProjectsCSV writes one row per project, with times in loc.
func ProjectsCSV(w io.Writer, projects []analytics.ProjectStats, loc *time.Location) error {
	rows := make([][]any, len(projects))
	for i, p := range projects {
		c := cost(p.Cost)
		rows[i] = []any{
			p.Project, p.Sessions, p.Turns, p.LastActiveAt.In(loc).Format(timeLayout),
			round(analytics.CacheHitPercent(p.Usage), 2), p.Usage.Total(), c.Cost, c.CacheSaved, c.Partial,
		}
	}
	return writeCSV(w, []string{
		"project", "sessions", "turns", "last_activity",
		"hit_pct", "total_tokens", "cost_usd", "cache_saved_usd", "cost_is_partial",
	}, rows)
}

// ToolsCSV writes one row per tool.
func ToolsCSV(w io.Writer, stats analytics.ToolStats) error {
	rows := make([][]any, len(stats.Tools))
	for i, t := range stats.Tools {
		rows[i] = []any{t.Name, t.Calls, round(stats.Percent(t.Calls), 2)}
	}
	return writeCSV(w, []string{"tool", "calls", "share_pct"}, rows)
}

// SummaryCSV writes one row per day.
func SummaryCSV(w io.Writer, sum analytics.Summary) error {
	rows := make([][]any, len(sum.Days))
	for i, d := range sum.Days {
		u, c := d.Usage, cost(d.Cost)
		rows[i] = []any{
			d.Date, u.InputTokens, u.OutputTokens, u.CacheWriteTokens, u.CacheReadTokens,
			u.Total(), c.Cost, d.Turns, u.CacheWrite1hTokens, c.Partial,
		}
	}
	return writeCSV(w, []string{
		"date", "input_tokens", "output_tokens", "cache_write", "cache_read",
		"total", "cost_usd", "turns", "cache_write_1h", "cost_is_partial",
	}, rows)
}
