package main

import (
	"bytes"
	"encoding/binary"
	"encoding/csv"
	"encoding/json"
	"image/gif"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dogukanoklu/burnmint/internal/analytics"
	"github.com/dogukanoklu/burnmint/internal/provider"
	"github.com/dogukanoklu/burnmint/internal/provider/claude"
	"github.com/dogukanoklu/burnmint/internal/sqlite/sqlitetest"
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
		"bogus":                 "unknown command",
		"sesions":               `did you mean "sessions"?`,
		"all extra":             "unexpected argument",
		"config port 9000":      "usage: burnmint config",
		"config set prt 9000":   "unknown setting",
		"config set port 80":    "port must be between 1024",
		"live --port x":         "must be a port",
		"report --port 9000":    "only by live",
		"sessions --sort name":  "must be date",
		"sessions --limt 3":     `did you mean "--limit"?`,
		"--since tomorrow":      "must be a date like",
		"window --hours NaN":    "must be a number above 0",
		"watch -i 0.1":          "must be between",
		"watch --alert-cost 0":  "must be a number above 0",
		"tools -s abc":          `--session is not supported by "tools", only by latest`,
		"all --hours 3":         "only by window",
		"all --lang tr":         "only by mintmark, report",
		"watch --json":          "--json is not supported",
		"window --csv":          "--csv is not supported",
		"all --json --csv":      "one format at a time",
		"all -f png":            "want table, json, csv",
		"report -f png":         "want html",
		"mintmark -f bmp":       "want png, jpeg, gif, svg, html",
		"mintmark --png":        "use --format png",
		"mintmark -o card.svg":  "must name a directory",
		"mintmark --theme neon": "must be original or burnmint",
		"mintmark --lang xx":    "unsupported language",
		"all --provider vim":    "want antigravity or claude",
		"all --logs claude":     "must have the form NAME=DIR",
		"all --logs vim=.":      "unknown tool",
		"all --logs claude=no":  "is not a directory",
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
		"mintmark":                   "png",
		"wrapped":                    "png", // the former name
		"mintmark -f JPG":            "jpeg",
		"mintmark -f png,html,png":   "png,html",
		"mintmark --format=svg":      "svg",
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
		"help":          "mintmark",
		"--help":        "mintmark",
		"help mintmark": "png, jpeg, gif, svg, or html",
		"help wrapped":  "burnmint mintmark [flags]",
		"mintmark -h":   "png, jpeg, gif, svg, or html",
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

func TestShortVersion(t *testing.T) {
	for version, want := range map[string]string{
		"v0.1.0": "v0.1.0", "v0.2.0-rc.1": "v0.2.0-rc.1", "v0.1.0+dirty": "v0.1.0", "(devel)": "", "(devel) 02c5f502225f": "",
		"v0.0.0-20270101160201-02c5f502225f+dirty": "02c5f50", "v0.1.1-0.20270101160201-02c5f502225f": "02c5f50",
	} {
		if got := shortVersion(version); got != want {
			t.Errorf("shortVersion(%q) = %q, want %q", version, got, want)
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

func TestMintmarkImages(t *testing.T) {
	if testing.Short() {
		t.Skip("starts a browser")
	}
	if _, err := findBrowser(); err != nil {
		t.Skip(err)
	}
	t.Parallel()
	dir := t.TempDir()
	runFixture(t, "mintmark -f png,jpeg,gif -o "+dir) // fails unless all images have the right size
	for pattern, want := range map[string]int{"*.png": 14, "*.jpeg": 14, "*.gif": 2} {
		images, err := filepath.Glob(filepath.Join(dir, pattern))
		if err != nil || len(images) != want {
			t.Errorf("%d %s files, error %v; want %d", len(images), pattern, err, want)
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "13-banknote.gif"))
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
	runFixture(t, "mintmark -f svg,html --lang tr --out "+cards)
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

func TestMintmarkWithoutBrowser(t *testing.T) {
	for _, name := range []string{"PATH", "ProgramFiles", "ProgramFiles(x86)", "LocalAppData", "HOME"} {
		t.Setenv(name, "")
	}
	if path, err := findBrowser(); err == nil {
		t.Skipf("found %s in a fixed location", path)
	}
	mintmark := func(args ...string) (dir, warnings string, err error) {
		dir = filepath.Join(t.TempDir(), "cards")
		cfg, err := parseArgs(append([]string{"mintmark", "-o", dir}, args...))
		if err != nil {
			t.Fatal(err)
		}
		root := filepath.Join("..", "..", "testdata", "claude", "projects")
		var stderr bytes.Buffer
		a := &app{config: cfg, providers: []provider.Provider{claude.New(root)}, stdout: io.Discard, stderr: &stderr}
		err = a.run(t.Context())
		return dir, stderr.String(), err
	}

	dir, warnings, err := mintmark()
	if err != nil || !strings.Contains(warnings, "writing SVG files instead") {
		t.Errorf("default format: error %v, warnings %q; want a note about SVG", err, warnings)
	}
	if files, _ := filepath.Glob(filepath.Join(dir, "*.svg")); len(files) != 14 {
		t.Errorf("default format: %d SVG files, want 14", len(files))
	}

	dir, _, err = mintmark("-f", "png")
	if err == nil || !strings.Contains(err.Error(), "--format svg") {
		t.Errorf("-f png: error %v, want a hint about --format svg", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Error("-f png: output was written despite the error")
	}
}

var fixtureLogs = "--logs claude=" + filepath.Join("..", "..", "testdata", "claude", "projects") +
	" --logs antigravity=" + filepath.Join("..", "..", "testdata", "antigravity")

func TestProviders(t *testing.T) {
	for args, want := range map[string]struct{ contains, lacks string }{
		"sessions -n 99":                         {"antigravity", ""},
		"sessions -n 99 --provider antigravity":  {"/home/dev/tide-api", "sample-app"},
		"sessions -n 99 --provider CLAUDE":       {"sample-app", "tide-api"},
		"tools --provider antigravity":           {"763 calls across 13 sessions", "Bash"},
		"all --model gemini-3.5 --csv":           {"2026-11-26", "2026-12"},
		"latest -s e0082857 --model gemini-3.8 ": {"gemini-3.8-flash", "skipped"},
	} {
		var stdout, stderr bytes.Buffer
		if code := run(t.Context(), strings.Fields(args+" "+fixtureLogs), &stdout, &stderr); code != exitOK {
			t.Fatalf("%s: exit code %d: %s", args, code, &stderr)
		}
		out := stdout.String()
		if !strings.Contains(out, want.contains) || want.lacks != "" && strings.Contains(out, want.lacks) {
			t.Errorf("%s: want output with %q and without %q:\n%s", args, want.contains, want.lacks, out)
		}
	}
}

// runLogs runs a command on the logs of both tools below testdata.
func runLogs(t *testing.T, args string) (stdout, stderr string) {
	t.Helper()
	var out, warnings bytes.Buffer
	if code := run(t.Context(), strings.Fields(args+" "+fixtureLogs), &out, &warnings); code != exitOK {
		t.Fatalf("%s: exit code %d: %s", args, code, &warnings)
	}
	return out.String(), warnings.String()
}

func TestSelectProviders(t *testing.T) {
	names := func(args string) string {
		cfg, err := parseArgs(strings.Fields(args))
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, p := range cfg.selectProviders() {
			names = append(names, p.Name())
		}
		return strings.Join(names, " ")
	}
	for args, want := range map[string]string{
		"all": "antigravity claude", "all --provider Claude": "claude", "--provider claude --provider antigravity all": "antigravity",
	} {
		if got := names(args); got != want {
			t.Errorf("providers of %q = %q, want %q", args, got, want)
		}
	}

	// A folder replaces only the logs of its own tool, and the last one counts.
	empty := t.TempDir()
	logs := fixtureLogs + " --logs CLAUDE=" + empty
	var stdout, stderr bytes.Buffer
	if code := run(t.Context(), strings.Fields("sessions -n 99 "+logs), &stdout, &stderr); code != exitOK {
		t.Fatalf("exit code %d: %s", code, &stderr)
	}
	if out := stdout.String(); strings.Contains(out, "sample-app") || !strings.Contains(out, "tide-api") {
		t.Errorf("sessions with an empty Claude folder:\n%s", out)
	}
	if code := run(t.Context(), strings.Fields("sessions --provider claude "+logs), io.Discard, &stderr); code != exitError || !strings.Contains(stderr.String(), errNoFiles.Error()) {
		t.Errorf("an empty folder: exit code %d, %s", code, &stderr)
	}
}

// Gemini 3.5 Flash has no published price. Its usage must never look free.
func TestUnpricedUsage(t *testing.T) {
	if out, _ := runLogs(t, "projects --provider antigravity"); !strings.Contains(out, "~$") {
		t.Errorf("projects: a partial cost lacks the mark ~:\n%s", out)
	}
	for _, command := range []string{"projects", "all", "latest -s 05c6f77b"} {
		out, _ := runLogs(t, command+" --provider antigravity --model gemini-3.5-flash")
		if !strings.Contains(out, "n/a") || strings.Contains(out, "$0.00") {
			t.Errorf("%s: unpriced usage is not shown as n/a:\n%s", command, out)
		}
	}
	out, _ := runLogs(t, "all --provider antigravity --model gemini-3.5-flash --json")
	var sum struct {
		Cost    float64 `json:"estimated_cost_usd"`
		Partial bool    `json:"cost_is_partial"`
		Tokens  int64   `json:"total_tokens"`
	}
	if err := json.Unmarshal([]byte(out), &sum); err != nil || sum.Cost != 0 || !sum.Partial || sum.Tokens == 0 {
		t.Errorf("JSON of unpriced usage = %+v, error %v; want a partial cost of 0", sum, err)
	}

	prices := filepath.Join(t.TempDir(), "prices.json")
	const rates = `{"gemini-3.5-flash": {"input_tokens": 1, "output_tokens": 1, "cache_creation_input_tokens": 1, "cache_read_input_tokens": 1}}`
	if err := os.WriteFile(prices, []byte(rates), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, _ := runLogs(t, "projects --provider antigravity --prices "+prices); strings.Contains(out, "~$") || strings.Contains(out, "n/a") {
		t.Errorf("--prices does not complete the costs:\n%s", out)
	}
}

// Antigravity logs do not record cache writes, so misses show as input.
func TestAntigravityCacheMisses(t *testing.T) {
	out, _ := runLogs(t, "all --provider antigravity --json")
	var sum struct {
		Misses      int `json:"cache_misses"`
		Compactions int `json:"compactions"`
	}
	if err := json.Unmarshal([]byte(out), &sum); err != nil || sum.Misses != 30 || sum.Compactions != 5 {
		t.Errorf("%+v, error %v; want 30 misses and 5 compactions", sum, err)
	}
}

func TestAntigravityProjectOnly(t *testing.T) {
	claudeLogs, err := filepath.Abs(filepath.Join("..", "..", "testdata", "claude", "projects"))
	if err != nil {
		t.Fatal(err)
	}
	root, work := t.TempDir(), t.TempDir()
	field := func(number byte, content string) string {
		return string(binary.AppendUvarint([]byte{number<<3 | 2}, uint64(len(content)))) + content
	}
	dir := filepath.Join(root, "antigravity", "conversations")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for id, folder := range map[string]string{"11111111": work, "22222222": root} {
		uri := "file:///" + strings.TrimPrefix(filepath.ToSlash(folder), "/")
		call := field(1, field(4, "\x10\x64")) // 100 input tokens
		sqlitetest.Write(t, filepath.Join(dir, id+".db"),
			sqlitetest.Table{Name: "trajectory_metadata_blob", SQL: "CREATE TABLE trajectory_metadata_blob (data blob)", Rows: [][]any{{field(1, field(1, uri))}}},
			sqlitetest.Table{Name: "gen_metadata", SQL: "CREATE TABLE gen_metadata (data blob)", Rows: [][]any{{call}}})
	}
	t.Chdir(work)
	var stdout, stderr bytes.Buffer
	args := []string{"sessions", "-p", "--logs", "antigravity=" + root, "--logs", "claude=" + claudeLogs}
	if code := run(t.Context(), args, &stdout, &stderr); code != exitOK || stderr.Len() > 0 {
		t.Fatalf("exit code %d: %s", code, &stderr)
	}
	if out := stdout.String(); !strings.Contains(out, "11111111") || strings.Contains(out, "22222222") || strings.Contains(out, "sample-app") {
		t.Errorf("sessions of the current project:\n%s", out)
	}
	t.Chdir(root) // Windows cannot remove the current directory
}

func TestProjectFallbackWarns(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "testdata", "claude", "projects"))
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir()) // a directory without sessions
	cfg, err := parseArgs([]string{"mintmark", "-p", "-f", "svg", "-o", "cards"})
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
