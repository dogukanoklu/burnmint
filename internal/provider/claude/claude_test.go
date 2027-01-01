package claude

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dogukanoklu/burnmint/internal/model"
	"github.com/dogukanoklu/burnmint/internal/provider"
)

const sessionID = "00000000-0000-4000-8000-000000000001"

var (
	fixtureRoot = filepath.Join("..", "..", "..", "testdata", "claude", "projects")
	fixture     = filepath.Join(fixtureRoot, "-home-dev-sample-app", sessionID+".jsonl")
)

func at(hour, minute, second int) time.Time {
	return time.Date(2026, 1, 10, hour, minute, second, 0, time.UTC)
}

func parse(t *testing.T, root, path string, opts provider.ParseOptions) model.Session {
	t.Helper()
	s, err := New(root).ParseFile(path, opts)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestParseFile(t *testing.T) {
	got := parse(t, fixtureRoot, fixture, provider.ParseOptions{})
	opus, sonnet := "claude-opus-5-6", "claude-sonnet-5-6"
	want := model.Session{
		ID:           sessionID,
		Provider:     "claude",
		Project:      "/home/dev/sample-app",
		StartedAt:    at(9, 0, 0),
		LastActiveAt: at(9, 31, 0),
		Turns: []model.Turn{
			{
				Timestamp: at(9, 0, 5), Model: opus,
				Usage:     model.Usage{InputTokens: 10, OutputTokens: 100, CacheWriteTokens: 2000, CacheWrite1hTokens: 1500},
				ToolNames: []string{"Read", "Bash"},
			},
			{
				Timestamp: at(9, 10, 0), Model: opus,
				Usage:     model.Usage{OutputTokens: 50, CacheWriteTokens: 10000, CacheReadTokens: 140000},
				ToolNames: []string{"Read"},
			},
			{
				Timestamp: at(9, 20, 0), Model: sonnet,
				Usage: model.Usage{InputTokens: 5, OutputTokens: 20, CacheReadTokens: 199995},
			},
			{
				Timestamp: at(9, 31, 0), Model: opus,
				Usage:        model.Usage{InputTokens: 1, OutputTokens: 2, CacheWriteTokens: 3, CacheReadTokens: 4},
				IsCompaction: true,
			},
		},
		PeakContext: 200000,
		Over150k:    2,
		Over200k:    1,
		Compactions: 1,
		Usage:       model.Usage{InputTokens: 16, OutputTokens: 172, CacheWriteTokens: 12003, CacheWrite1hTokens: 1500, CacheReadTokens: 339999},
		ByModel: map[string]model.Usage{
			opus:   {InputTokens: 11, OutputTokens: 152, CacheWriteTokens: 12003, CacheWrite1hTokens: 1500, CacheReadTokens: 140004},
			sonnet: {InputTokens: 5, OutputTokens: 20, CacheReadTokens: 199995},
		},
		ToolCounts: map[string]int{"Read": 2, "Bash": 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParseFile mismatch\n got: %+v\nwant: %+v", got, want)
	}
}

func TestParseFileOptions(t *testing.T) {
	tests := []struct {
		name            string
		opts            provider.ParseOptions
		turns, compacts int
		tools           map[string]int
	}{
		{"since", provider.ParseOptions{Since: at(9, 10, 0)}, 3, 1, map[string]int{"Read": 1}},
		{"since after compaction", provider.ParseOptions{Since: at(9, 31, 0)}, 1, 0, map[string]int{}},
		{"model", provider.ParseOptions{ModelFilter: "SONNET"}, 1, 1, map[string]int{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := parse(t, fixtureRoot, fixture, tt.opts)
			if len(s.Turns) != tt.turns || s.Compactions != tt.compacts {
				t.Errorf("turns, compactions = %d, %d; want %d, %d", len(s.Turns), s.Compactions, tt.turns, tt.compacts)
			}
			if !reflect.DeepEqual(s.ToolCounts, tt.tools) {
				t.Errorf("ToolCounts = %v, want %v", s.ToolCounts, tt.tools)
			}
		})
	}
}

func TestParseSubagentKeepsProject(t *testing.T) {
	path := filepath.Join(fixtureRoot, "-home-dev-sample-app", sessionID, "subagents", "agent-1.jsonl")
	s := parse(t, fixtureRoot, path, provider.ParseOptions{})
	if s.Project != "/home/dev/sample-app" || s.ID != "agent-1" {
		t.Errorf("Project, ID = %q, %q; want the parent project and agent-1", s.Project, s.ID)
	}
}

// writeLog creates a log file under root and sets its modification time.
func writeLog(t *testing.T, root, folder, name, content string, modTime time.Time) string {
	t.Helper()
	path := filepath.Join(root, folder, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, modTime, modTime); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestParseFileWithoutTimestamps(t *testing.T) {
	root := t.TempDir()
	// The oversized line exceeds the default bufio.Scanner limit, and the last
	// line has no trailing newline.
	content := `{"message":{"content":"` + strings.Repeat("x", 1<<20) + `"}}` + "\n" +
		`{"cwd":"c:\\dev\\my-app","message":{"usage":{"output_tokens":7}}}`
	path := writeLog(t, root, "C--dev-my-app", "s.jsonl", content, at(12, 0, 0))

	s := parse(t, root, path, provider.ParseOptions{Since: at(11, 0, 0)})
	if !s.StartedAt.IsZero() || !s.LastActiveAt.Equal(at(12, 0, 0)) {
		t.Errorf("StartedAt, LastActiveAt = %v, %v; want zero and the file time", s.StartedAt, s.LastActiveAt)
	}
	if got := s.ByModel["unknown"].OutputTokens; got != 7 {
		t.Errorf("unknown model output = %d, want 7", got)
	}
	if s.Project != "C:/dev/my-app" {
		t.Errorf("Project = %q, want C:/dev/my-app", s.Project)
	}
}

func TestNormalizeCacheWrites(t *testing.T) {
	var splitOnly usage
	splitOnly.CacheCreation.Ephemeral5mInputTokens = 3
	splitOnly.CacheCreation.Ephemeral1hInputTokens = 4
	tests := []struct {
		name string
		in   usage
		want model.Usage
	}{
		{"total only", usage{CacheCreationInputTokens: 7}, model.Usage{CacheWriteTokens: 7}},
		{"split only", splitOnly, model.Usage{CacheWriteTokens: 7, CacheWrite1hTokens: 4}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.in.normalize(); got != tt.want {
				t.Errorf("normalize() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestDecodeFolder(t *testing.T) {
	for folder, want := range map[string]string{
		"c--dev-app":    "C:/dev/app",
		"-home-dev-app": "/home/dev/app",
	} {
		if got := decodeFolder(folder); got != want {
			t.Errorf("decodeFolder(%q) = %q, want %q", folder, got, want)
		}
	}
}

func TestDiscoverFiles(t *testing.T) {
	root := t.TempDir()
	t.Chdir(t.TempDir())
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	key := encodePath(cwd)

	other := writeLog(t, root, "other", "a.jsonl", "", at(3, 0, 0))
	sibling := writeLog(t, root, key+"2", "b.jsonl", "", at(4, 0, 0))
	writeLog(t, root, "other", "notes.txt", "", at(5, 0, 0))

	check := func(projectOnly bool, want ...string) {
		t.Helper()
		got, err := New(root).DiscoverFiles(projectOnly)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, want) {
			t.Errorf("DiscoverFiles(%v) = %v, want %v", projectOnly, got, want)
		}
	}

	check(true) // no logs for the current directory yet

	session := writeLog(t, root, key, "c.jsonl", "", at(1, 0, 0))
	agent := writeLog(t, root, key, filepath.Join("c", "subagents", "d.jsonl"), "", at(2, 0, 0))
	check(true, agent, session)
	check(false, sibling, other, agent, session)
}

func TestDiscoverFilesMissingRoot(t *testing.T) {
	files, err := New(filepath.Join(t.TempDir(), "absent")).DiscoverFiles(false)
	if err != nil || len(files) != 0 {
		t.Errorf("DiscoverFiles = %v, %v; want no files and no error", files, err)
	}
}

func TestRegistered(t *testing.T) {
	registry := provider.Registry()
	if len(registry) != 1 || registry[0].Name() != "claude" {
		t.Errorf("Registry() = %v, want only claude", registry)
	}
}

func TestGuessProjectKeepsHomeWhole(t *testing.T) {
	home := filepath.Join(t.TempDir(), "Jane Doe.Smith-Lee")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	want := provider.NormalizePath(filepath.ToSlash(home))
	key := nonAlphanumeric.ReplaceAllString(want, "-")
	for folder, project := range map[string]string{key: want, key + "-code-app": want + "/code/app"} {
		if got := guessProject(folder); got != project {
			t.Errorf("guessProject(%q) = %q, want %q", folder, got, project)
		}
	}

	root := t.TempDir()
	path := writeLog(t, root, key, "s.jsonl", "", at(1, 0, 0))
	if s := parse(t, root, path, provider.ParseOptions{}); s.Project != want {
		t.Errorf("Project = %q, want %q", s.Project, want)
	}
}

// Reading a log piece by piece must give the same session as reading it once.
func TestFollow(t *testing.T) {
	content, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "-home-dev-sample-app", sessionID+".jsonl")
	if err := os.Mkdir(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	root := filepath.Dir(filepath.Dir(path))
	r, err := New(root).Follow(path, provider.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	check := func(step string) {
		t.Helper()
		got, err := r.Read()
		if err != nil {
			t.Fatal(err)
		}
		if want := parse(t, root, path, provider.ParseOptions{}); !reflect.DeepEqual(got, want) {
			t.Fatalf("%s\n got: %+v\nwant: %+v", step, got, want)
		}
	}
	for end := 0; end < len(content); end += 97 { // mostly within a line
		write(content[:end])
		check("partial log")
	}
	write(content)
	check("whole log")
	if offset := r.(*logReader).offset; offset != int64(len(content)) {
		t.Errorf("offset = %d, want the size %d", offset, len(content))
	}
	check("unchanged log")

	lines := strings.SplitAfter(string(content), "\n")
	write([]byte(strings.Join(lines[:3], "")))
	check("shorter log")
	write([]byte(strings.Join(lines[3:], "") + strings.Join(lines, "")))
	check("replaced by a longer log")
}
