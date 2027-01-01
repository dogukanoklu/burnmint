package export

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"io"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dogukanoklu/burnmint/internal/analytics"
	"github.com/dogukanoklu/burnmint/internal/model"
	"github.com/dogukanoklu/burnmint/internal/pricing"
)

const project = `/home/dev/a "b", c`

var (
	prices = pricing.Default()
	loc    = time.FixedZone("UTC+3", 3*60*60)
	start  = time.Date(2026, 1, 10, 22, 0, 0, 0, time.UTC) // the next day in loc
)

// sessions returns one session with known prices, and one with an unpriced
// model and no start time.
func sessions() []analytics.SessionStats {
	first := model.Session{
		ID: "one", Provider: "claude", Project: project, StartedAt: start, LastActiveAt: start.Add(time.Hour),
		Compactions: 1, ToolCounts: map[string]int{"Read": 3, "Bash": 1},
	}
	first.AddTurn(model.Turn{Timestamp: start, Model: "claude-opus-5-6", Usage: model.Usage{
		InputTokens: 100_000, OutputTokens: 10_000, CacheWriteTokens: 50_000, CacheWrite1hTokens: 50_000,
	}})
	first.AddTurn(model.Turn{Timestamp: start.Add(time.Hour), Model: "claude-opus-5-6", IsCompaction: true, Usage: model.Usage{CacheReadTokens: 50_000}})
	second := model.Session{ID: "two", Provider: "antigravity", Project: "/home/dev/z", LastActiveAt: start}
	second.AddTurn(model.Turn{Model: "mystery", Usage: model.Usage{InputTokens: 7}})
	return analytics.Sessions([]model.Session{first, second}, prices, analytics.SortDate)
}

func write(t *testing.T, f func(io.Writer) error) string {
	t.Helper()
	var b bytes.Buffer
	if err := f(&b); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// records returns the rows of a CSV document by column name.
func records(t *testing.T, document string) []map[string]string {
	t.Helper()
	rows, err := csv.NewReader(strings.NewReader(document)).ReadAll() // also checks the number of fields
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]string
	for _, row := range rows[1:] {
		record := map[string]string{}
		for i, name := range rows[0] {
			if _, ok := record[name]; ok {
				t.Errorf("column %s is repeated", name)
			}
			record[name] = row[i]
		}
		out = append(out, record)
	}
	return out
}

func check(t *testing.T, got, want map[string]string) {
	t.Helper()
	for _, name := range slices.Sorted(maps.Keys(want)) {
		if got[name] != want[name] {
			t.Errorf("%s = %q, want %q", name, got[name], want[name])
		}
	}
}

func TestSessionsCSV(t *testing.T) {
	rows := records(t, write(t, func(w io.Writer) error { return SessionsCSV(w, sessions(), loc) }))
	if len(rows) != 2 {
		t.Fatalf("%d rows, want 2", len(rows))
	}
	check(t, rows[0], map[string]string{
		"date": "2026-01-11 02:00", "session_id": "one", "provider": "claude", "project": project, "turns": "2",
		"peak_ctx": "150000", "over_150k": "1", "over_200k": "0", "compactions": "1", "cache_misses": "0",
		"input": "100000", "out": "10000", "cache_write": "50000", "cache_write_1h": "50000", "cache_read": "50000",
		"total": "210000", "hit_pct": "25", "cost_usd": "1.01", "cache_saved_usd": "-0.01", "cost_is_partial": "false",
	})
	check(t, rows[1], map[string]string{"provider": "antigravity", "total": "7", "cost_usd": "0", "cost_is_partial": "true"})
}

func TestOtherCSV(t *testing.T) {
	all := sessions()
	projects := records(t, write(t, func(w io.Writer) error {
		return ProjectsCSV(w, analytics.Projects(all, analytics.SortDate), loc)
	}))
	check(t, projects[0], map[string]string{
		"project": project, "sessions": "1", "turns": "2", "last_activity": "2026-01-11 02:00", "total_tokens": "210000", "cost_is_partial": "false",
	})
	check(t, projects[1], map[string]string{"project": "/home/dev/z", "cost_is_partial": "true"})

	tools := records(t, write(t, func(w io.Writer) error { return ToolsCSV(w, analytics.Tools([]model.Session{all[0].Session})) }))
	check(t, tools[0], map[string]string{"tool": "Read", "calls": "3", "share_pct": "75"})

	days := records(t, write(t, func(w io.Writer) error { return SummaryCSV(w, analytics.Summarize(all, prices, loc)) }))
	if len(days) != 1 {
		t.Fatalf("%d days, want both sessions on one", len(days))
	}
	check(t, days[0], map[string]string{
		"date": "2026-01-11", "turns": "3", "input_tokens": "100007", "total": "210007", "cost_usd": "1.01", "cost_is_partial": "true",
	})

	if got := write(t, func(w io.Writer) error { return SessionsCSV(w, nil, loc) }); strings.Count(got, "\n") != 1 {
		t.Errorf("without sessions = %q, want only the header", got)
	}
}

func decode[T any](t *testing.T, document string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(document), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

type object = map[string]any

func TestSessionsJSON(t *testing.T) {
	out := decode[[]object](t, write(t, func(w io.Writer) error { return SessionsJSON(w, sessions(), prices) }))
	if len(out) != 2 {
		t.Fatalf("%d sessions, want 2", len(out))
	}
	one, two := out[0], out[1]
	want := object{
		"provider": "claude", "project": project, "session_id": "one", "first_ts": "2026-01-10T22:00:00Z", "last_ts": "2026-01-10T23:00:00Z",
		"turns": 2.0, "total_tokens": 210_000.0, "cache_hit_pct": 25.0, "estimated_cost_usd": 1.01, "cost_is_partial": false,
	}
	for name, want := range want {
		if one[name] != want {
			t.Errorf("%s = %v, want %v", name, one[name], want)
		}
	}
	if used := one["by_model"].(object)["claude-opus-5-6"].(object); used["turns"] != 2.0 || used["cache_creation_1h_input_tokens"] != 50_000.0 {
		t.Errorf("by_model = %v", used)
	}
	if two["first_ts"] != nil || two["cost_is_partial"] != true {
		t.Errorf("session two: first_ts %v, cost_is_partial %v; want null and true", two["first_ts"], two["cost_is_partial"])
	}
	if got := write(t, func(w io.Writer) error { return SessionsJSON(w, nil, prices) }); got != "[]\n" {
		t.Errorf("without sessions = %q, want an empty list", got)
	}
}

func TestSessionJSON(t *testing.T) {
	s := sessions()[0]
	top := analytics.RankTurns(s.Turns, prices, 5)
	out := decode[object](t, write(t, func(w io.Writer) error { return SessionJSON(w, s, top, prices) }))
	byCost, byWrite := out["top_turns_by_cost"].([]any), out["top_turns_by_cache_write"].([]any)
	if len(byCost) != 2 || len(byWrite) != 1 {
		t.Fatalf("%d turns by cost, %d by cache write; want 2, 1", len(byCost), len(byWrite))
	}
	if second := byCost[1].(object); second["turn"] != 2.0 || second["after_compaction"] != true || second["context_tokens"] != 50_000.0 {
		t.Errorf("second turn = %v", second)
	}
}

func TestOtherJSON(t *testing.T) {
	all := sessions()
	sum := analytics.Summarize(all, prices, loc)
	for name, tt := range map[string]struct {
		write func(io.Writer) error
		want  object
	}{
		"window":  {func(w io.Writer) error { return WindowJSON(w, sum, 5, start.In(loc)) }, object{"window_hours": 5.0, "since": "2026-01-10T22:00:00Z", "sessions": 2.0}},
		"summary": {func(w io.Writer) error { return SummaryJSON(w, sum, "all time") }, object{"label": "all time", "session_count": 2.0, "cost_is_partial": true}},
		"tools":   {func(w io.Writer) error { return ToolsJSON(w, analytics.ToolStats{}) }, object{"sessions": 0.0, "total_calls": 0.0}},
	} {
		out := decode[object](t, write(t, tt.write))
		for key, want := range tt.want {
			if out[key] != want {
				t.Errorf("%s: %s = %v, want %v", name, key, out[key], want)
			}
		}
	}
	projects := decode[[]object](t, write(t, func(w io.Writer) error { return ProjectsJSON(w, analytics.Projects(all, analytics.SortDate)) }))
	if len(projects) != 2 || projects[0]["project"] != project || projects[0]["last_activity"] != "2026-01-10T23:00:00Z" {
		t.Errorf("projects = %v", projects)
	}
}
