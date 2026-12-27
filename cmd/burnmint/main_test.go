package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"image/gif"
	"io"
	"os"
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
		cfg.sort != analytics.SortCost || !cfg.since.Equal(since) || !cfg.wants(formatJSON) {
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
		"sesions":              `did you mean "sessions"?`,
		"all extra":            "unexpected argument",
		"sessions --sort name": "must be date",
		"sessions --limt 3":    `did you mean "--limit"?`,
		"--since tomorrow":     "must be a date like",
		"window --hours NaN":   "must be a number above 0",
		"watch -i 0.1":         "must be between",
		"watch --alert-cost 0": "must be a number above 0",
		"tools -s abc":         `--session is not supported by "tools", only by latest`,
		"all --hours 3":        "only by window",
		"all --lang tr":        "only by wrapped, report",
		"watch --json":         "--json is not supported",
		"window --csv":         "--csv is not supported",
		"all --json --csv":     "one format at a time",
		"all -f png":           "want table, json, csv",
		"report -f png":        "want html",
		"wrapped -f bmp":       "want png, jpeg, gif, svg, html",
		"wrapped --png":        "use --format png",
		"wrapped -o card.svg":  "must name a directory",
		"wrapped --theme neon": "must be original or burnmint",
		"wrapped --lang xx":    "unsupported language",
	} {
		if _, err := parseArgs(strings.Fields(args)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("parseArgs(%q) error = %v, want it to contain %q", args, err, want)
		}
	}
}

func TestFormats(t *testing.T) {
	for args, want := range map[string]string{
		"all":                        "table",
		"all --csv":                  "csv",
		"report":                     "html",
		"wrapped":                    "png",
		"wrapped -f JPG":             "jpeg",
		"wrapped -f png,html,png":    "png,html",
		"wrapped --format=svg":       "svg",
		"sessions -f json --limit 1": "json",
	} {
		cfg, err := parseArgs(strings.Fields(args))
		if got := strings.Join(cfg.formats, ","); err != nil || got != want {
			t.Errorf("formats of %q = %q, error %v; want %q", args, got, err, want)
		}
	}
}

func TestParseSince(t *testing.T) {
	now := time.Date(2026, 3, 10, 15, 30, 0, 0, time.UTC)
	for s, want := range map[string]string{
		"2026-01-02": "2026-01-02", "today": "2026-03-10", "yesterday": "2026-03-09",
		"0d": "2026-03-10", "10d": "2026-02-28", "2w": "2026-02-24",
	} {
		got, err := parseSince(s, now)
		if err != nil || got.Format(time.DateTime) != want+" 00:00:00" {
			t.Errorf("parseSince(%q) = %v, %v; want %s", s, got, err, want)
		}
	}
	for _, s := range []string{"", "d", "7", "-1d", "7m", "é", "2026-13-01"} {
		if got, err := parseSince(s, now); err == nil {
			t.Errorf("parseSince(%q) = %v, want an error", s, got)
		}
	}
}

func TestHelpAndVersion(t *testing.T) {
	for args, want := range map[string]string{
		"help":          "wrapped",
		"--help":        "wrapped",
		"help wrapped":  "png, jpeg, gif, svg, or html",
		"wrapped -h":    "png, jpeg, gif, svg, or html",
		"help sessions": "--limit",
		"version":       "burnmint",
		"--version":     "burnmint",
	} {
		var stdout, stderr bytes.Buffer
		if code := run(t.Context(), strings.Fields(args), &stdout, &stderr); code != exitOK || !strings.Contains(stdout.String(), want) {
			t.Errorf("%s: exit code %d, output lacks %q:\n%s%s", args, code, want, &stdout, &stderr)
		}
		for line := range strings.Lines(stdout.String()) {
			if len(strings.TrimRight(line, "\n")) > 80 {
				t.Errorf("%s: line exceeds 80 columns: %s", args, line)
			}
		}
	}
	for _, c := range commands {
		if help := helpText(c.name); !strings.Contains(help, c.summary) {
			t.Errorf("help of %s lacks its summary", c.name)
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

func TestWrappedImages(t *testing.T) {
	if testing.Short() {
		t.Skip("starts a browser")
	}
	if _, err := findBrowser(); err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	runFixture(t, "wrapped -f png,jpeg,gif -o "+dir) // fails unless all images have the right size
	for pattern, want := range map[string]int{"*.png": 12, "*.jpeg": 12, "*.gif": 2} {
		images, err := filepath.Glob(filepath.Join(dir, pattern))
		if err != nil || len(images) != want {
			t.Errorf("%d %s files, error %v; want %d", len(images), pattern, err, want)
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "11-banknote.gif"))
	if err != nil {
		t.Fatal(err)
	}
	animation, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	// A small first change would mean that the frames do not differ.
	if len(animation.Image) != gifFrames || animation.Config.Width != gifWidth || animation.Image[1].Rect.Dx() < gifWidth/2 {
		t.Errorf("GIF has %d frames of width %d, second frame %v", len(animation.Image), animation.Config.Width, animation.Image[1].Rect)
	}
}

func TestReportFiles(t *testing.T) {
	dir := t.TempDir()
	cards := filepath.Join(dir, "new", "cards")
	runFixture(t, "wrapped -f svg,html --lang tr --out "+cards)
	report := filepath.Join(dir, "report.html")
	runFixture(t, "report --lang ckb -o "+report)

	for path, want := range map[string]string{
		filepath.Join(cards, "01-intro.svg"):   "nereye gitti?",
		filepath.Join(cards, "10-summary.svg"): "SampleApp",
		filepath.Join(cards, "index.html"):     "<!DOCTYPE html>",
		report:                                 `dir="rtl"`,
	} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Error(err)
		} else if !strings.Contains(string(data), want) {
			t.Errorf("%s lacks %q", filepath.Base(path), want)
		}
	}
}

func TestWrappedWithoutBrowser(t *testing.T) {
	for _, name := range []string{"PATH", "ProgramFiles", "ProgramFiles(x86)", "LocalAppData", "HOME"} {
		t.Setenv(name, "")
	}
	if path, err := findBrowser(); err == nil {
		t.Skipf("found %s in a fixed location", path)
	}
	wrapped := func(args ...string) (dir, warnings string, err error) {
		dir = filepath.Join(t.TempDir(), "cards")
		cfg, err := parseArgs(append([]string{"wrapped", "-o", dir}, args...))
		if err != nil {
			t.Fatal(err)
		}
		root := filepath.Join("..", "..", "testdata", "claude", "projects")
		var stderr bytes.Buffer
		a := &app{config: cfg, providers: []provider.Provider{claude.New(root)}, stdout: io.Discard, stderr: &stderr}
		err = a.run(t.Context())
		return dir, stderr.String(), err
	}

	dir, warnings, err := wrapped()
	if err != nil || !strings.Contains(warnings, "writing SVG files instead") {
		t.Errorf("default format: error %v, warnings %q; want a note about SVG", err, warnings)
	}
	if files, _ := filepath.Glob(filepath.Join(dir, "*.svg")); len(files) != 12 {
		t.Errorf("default format: %d SVG files, want 12", len(files))
	}

	dir, _, err = wrapped("-f", "png")
	if err == nil || !strings.Contains(err.Error(), "--format svg") {
		t.Errorf("-f png: error %v, want a hint about --format svg", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Error("-f png: output was written despite the error")
	}
}

func TestProjectFallbackWarns(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "testdata", "claude", "projects"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir()) // a directory without sessions
	cfg, err := parseArgs([]string{"wrapped", "-p", "-f", "svg", "-o", "cards"})
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	a := &app{config: cfg, providers: []provider.Provider{claude.New(root)}, stdout: io.Discard, stderr: &stderr}
	if err := a.run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stderr.String(), "using ALL projects") {
		t.Errorf("warnings = %q, want a note about all projects", &stderr)
	}
}
