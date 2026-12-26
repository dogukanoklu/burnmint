package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"burnmint/internal/analytics"
	"burnmint/internal/provider"
	"burnmint/internal/provider/claude"
)

func TestParseArgs(t *testing.T) {
	cfg, err := parseArgs([]string{"-p", "sessions", "-n", "3", "--sort=cost", "--since", "2026-01-02", "--json"})
	if err != nil {
		t.Fatal(err)
	}
	since := time.Date(2026, 1, 2, 0, 0, 0, 0, time.Local)
	if cfg.command != "sessions" || !cfg.projectOnly || cfg.limit != 3 ||
		cfg.sort != analytics.SortCost || !cfg.since.Equal(since) || !cfg.json {
		t.Errorf("parseArgs = %+v", cfg)
	}

	cfg, err = parseArgs(nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.command != "latest" || cfg.limit != 12 || cfg.hours != 5 || cfg.interval != 3*time.Second {
		t.Errorf("defaults = %+v", cfg)
	}
}

func TestParseArgsErrors(t *testing.T) {
	for args, want := range map[string]string{
		"bogus":                "unknown command",
		"all extra":            "unexpected argument",
		"sessions --sort name": "must be date",
		"--since yesterday":    "YYYY-MM-DD",
		"--hours NaN":          "--hours",
		"watch -i 0.1":         "--interval",
		"watch --alert-cost 0": "--alert-cost",
		"tools -s abc":         "--session",
		"all --json --csv":     "mutually exclusive",
		"window --csv":         "--csv is not supported",
		"watch --json":         "--json is not supported",
	} {
		if _, err := parseArgs(strings.Fields(args)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("parseArgs(%q) error = %v, want it to contain %q", args, err, want)
		}
	}
}

func runFixture(t *testing.T, args string) string {
	t.Helper()
	cfg, err := parseArgs(strings.Fields(args))
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join("..", "..", "testdata", "claude", "projects")
	var stdout, stderr bytes.Buffer
	a := &app{config: cfg, providers: []provider.Provider{claude.New(root)}, stdout: &stdout, stderr: &stderr}
	if err := a.run(t.Context()); err != nil {
		t.Fatalf("%s: %v", args, err)
	}
	if stderr.Len() > 0 {
		t.Errorf("%s: unexpected warnings: %s", args, &stderr)
	}
	return stdout.String()
}

func TestCommandsOnFixture(t *testing.T) {
	for args, want := range map[string]string{
		"-s 00000000":    "Top turns by cache write:",
		"sessions":       "/home/dev/sample-app",
		"projects":       "/home/dev/sample-app",
		"tools":          "4 calls across 2 sessions",
		"window":         "Rolling Window: last 5h",
		"today":          "Summary: last 24 hours",
		"week":           "Summary: last 7 days",
		"all":            "claude-sonnet-5-6",
		"all --model xx": "0 sessions",
	} {
		out := runFixture(t, args)
		if !strings.Contains(out, want) {
			t.Errorf("%s: output lacks %q:\n%s", args, want, out)
		}
		if strings.Contains(out, "\x1b") {
			t.Errorf("%s: ANSI codes in non-terminal output", args)
		}
	}
	for _, args := range []string{
		"-s 00000000 --json", "sessions --json", "projects --json",
		"tools --json", "window --json", "today --json", "all --json",
	} {
		if out := runFixture(t, args); !json.Valid([]byte(out)) {
			t.Errorf("%s: invalid JSON:\n%s", args, out)
		}
	}
	for args, rows := range map[string]int{
		"sessions --csv": 3, "sessions --csv -n 1": 2, "projects --csv": 2, "tools --csv": 4, "all --csv": 2,
	} {
		records, err := csv.NewReader(strings.NewReader(runFixture(t, args))).ReadAll()
		if err != nil || len(records) != rows {
			t.Errorf("%s: %d records, error %v; want %d records", args, len(records), err, rows)
		}
	}
}
