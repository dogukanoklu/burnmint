package antigravity

import (
	"bytes"
	"encoding/binary"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dogukanoklu/burnmint/internal/model"
	"github.com/dogukanoklu/burnmint/internal/provider"
	"github.com/dogukanoklu/burnmint/internal/sqlite/sqlitetest"
)

var fixtureRoot = filepath.Join("..", "..", "..", "testdata", "antigravity")

func parseAll(t *testing.T, opts provider.ParseOptions) []model.Session {
	t.Helper()
	p := New(fixtureRoot)
	files, err := p.DiscoverFiles(false)
	if err != nil {
		t.Fatal(err)
	}
	var sessions []model.Session
	for _, f := range files {
		s, err := p.ParseFile(f, opts)
		if err != nil {
			t.Fatal(err)
		}
		sessions = append(sessions, s)
	}
	return sessions
}

// The expected totals were computed from the fixture with Python's sqlite3
// module, independently of this package.
func TestParseFixture(t *testing.T) {
	sessions := parseAll(t, provider.ParseOptions{})
	if len(sessions) != 13 {
		t.Fatalf("%d sessions, want 13 without the copy and the encrypted one", len(sessions))
	}
	var total model.Usage
	turns, compactions, tools, afterCompaction := 0, 0, 0, 0
	models := map[string]int{}
	for _, s := range sessions {
		if s.Provider != "antigravity" || !strings.HasPrefix(s.Project, "/home/dev/") || s.StartedAt.IsZero() {
			t.Errorf("session %s: provider %q, project %q, start %v", s.ID, s.Provider, s.Project, s.StartedAt)
		}
		total = total.Add(s.Usage)
		turns += len(s.Turns)
		compactions += s.Compactions
		for _, n := range s.ToolCounts {
			tools += n
		}
		for i, turn := range s.Turns {
			models[turn.Model]++
			if turn.IsCompaction {
				afterCompaction++
			}
			if turn.Timestamp.IsZero() || i > 0 && turn.Timestamp.Before(s.Turns[i-1].Timestamp) {
				t.Errorf("session %s: turn %d at %v is out of order", s.ID, i, turn.Timestamp)
			}
		}
	}
	if want := (model.Usage{InputTokens: 6900645, OutputTokens: 936256, CacheReadTokens: 55602176}); total != want {
		t.Errorf("usage = %+v, want %+v", total, want)
	}
	if turns != 596 || compactions != 5 || afterCompaction != 5 || tools != 763 {
		t.Errorf("turns, compactions, following turns, tools = %d, %d, %d, %d", turns, compactions, afterCompaction, tools)
	}
	for _, name := range []string{"gemini-3.1-pro", "gemini-3.8-flash", "gemini-3.5-flash", "claude-sonnet-4-6"} {
		if models[name] == 0 {
			t.Errorf("no turns of %s in %v", name, models)
		}
		delete(models, name)
	}
	if len(models) > 0 {
		t.Errorf("unexpected models: %v", models)
	}
}

func TestParseOptions(t *testing.T) {
	since := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	turns := 0
	for _, s := range parseAll(t, provider.ParseOptions{Since: since, ModelFilter: "SONNET"}) {
		for _, turn := range s.Turns {
			turns++
			if turn.Timestamp.Before(since) || turn.Model != "claude-sonnet-4-6" {
				t.Errorf("unexpected turn of %s at %v", turn.Model, turn.Timestamp)
			}
		}
	}
	if turns == 0 {
		t.Error("the filters left no turns")
	}
}

func TestDiscoverProjectOnly(t *testing.T) {
	for path, want := range map[string]bool{
		"/home/dev/app": true, "/home/dev/App/web": true, "/home/dev/app-two": false, "/home/dev": false, "unknown": false,
	} {
		if got := within(path, "/home/dev/app"); got != want {
			t.Errorf("within(%q) = %v, want %v", path, got, want)
		}
	}
	root, err := filepath.Abs(fixtureRoot)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	if files, err := New(root).DiscoverFiles(true); err != nil || len(files) != 0 {
		t.Errorf("DiscoverFiles(true) = %v, %v; want no files elsewhere", files, err)
	}
	if files, err := New("absent").DiscoverFiles(false); err != nil || len(files) != 0 {
		t.Errorf("missing root: %v, %v; want no files and no error", files, err)
	}
}

func TestParseFileRejectsOtherFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.db")
	if err := os.WriteFile(path, bytes.Repeat([]byte("encrypted"), 100), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := New("").ParseFile(path, provider.ParseOptions{}); err == nil {
		t.Error("ParseFile succeeded, want an error")
	}
}

func TestModelName(t *testing.T) {
	for _, tt := range []struct{ label, id, enum, want string }{
		{"Gemini 3.1 Pro (High)", "gemini-pro-default", "MODEL_PLACEHOLDER_M16", "gemini-3.1-pro"},
		{"Claude Opus 4.6 (Thinking)", "claude-opus-4-6-thinking", "", "claude-opus-4-6"},
		{"Gemini 3.5 Flash", "gemini-3-flash-a", "", "gemini-3.5-flash"},
		{"", "gemini-3-flash-a", "", "gemini-3.5-flash"},
		{"", "gemini-3.8-flash-high", "", "gemini-3.8-flash"},
		{"", "gemini-pro-default", "MODEL_PLACEHOLDER_M36", "gemini-3.1-pro"},
		{"", "gemini-pro-default", "MODEL_PLACEHOLDER_M999", "gemini-pro-default"},
		{"", "", "", "unknown"},
	} {
		if got := modelName(tt.label, tt.id, tt.enum); got != tt.want {
			t.Errorf("modelName(%q, %q, %q) = %q, want %q", tt.label, tt.id, tt.enum, got, tt.want)
		}
	}
}

func TestPathOf(t *testing.T) {
	for uri, want := range map[string]string{
		"file:///home/dev/my%20app/":  "/home/dev/my app",
		"file:///c%3A/Users/dev/app":  "C:/Users/dev/app",
		"file:///D:/":                 "D:/",
		"vscode-remote://wsl/srv/app": "/srv/app",
		"":                            "",
		"plain text":                  "",
	} {
		if got := pathOf(uri); got != want {
			t.Errorf("pathOf(%q) = %q, want %q", uri, got, want)
		}
	}
}

func TestDecodeMalformed(t *testing.T) {
	valid := []byte{1<<3 | 0, 5, 2<<3 | 2, 2, 'o', 'k'}
	for length := range valid {
		decode(valid[:length]) // must not panic
	}
	m := decode(append(slices.Clone(valid), 3<<3|2, 200))
	if m.count(1) != 5 || m.text(2) != "ok" || len(m) != 2 {
		t.Errorf("decode = %v, want the two valid fields", m)
	}
	huge := binary.AppendUvarint([]byte{1 << 3}, 1<<63)
	if n := decode(huge).count(1); n != 0 {
		t.Errorf("count of an implausible value = %d, want 0", n)
	}
}

// field encodes a protobuf field from an integer, a string, or an encoded
// message.
func field(number uint64, value any) []byte {
	switch v := value.(type) {
	case int:
		return binary.AppendUvarint(binary.AppendUvarint(nil, number<<3), uint64(v))
	case string:
		return field(number, []byte(v))
	case []byte:
		return append(binary.AppendUvarint(binary.AppendUvarint(nil, number<<3|2), uint64(len(v))), v...)
	default:
		panic("unsupported value")
	}
}

func join(parts ...[]byte) []byte { return bytes.Join(parts, nil) }

func at(seconds int) []byte { return field(1, 1_790_000_000+seconds) }

// generation encodes a model call that produced one step.
func generation(id, name string, step int, stats ...[]byte) []byte {
	stats = append(stats, field(11, id))
	return join(field(1, join(field(4, join(stats...)), field(9, field(4, at(step))), field(19, name))), field(2, step))
}

func metadataTable(uri string) sqlitetest.Table {
	return sqlitetest.Table{
		Name: "trajectory_metadata_blob", SQL: "CREATE TABLE trajectory_metadata_blob (id text, data blob)",
		Rows: [][]any{{"main", field(1, field(1, uri))}},
	}
}

func generationTable(rows ...[]any) sqlitetest.Table {
	return sqlitetest.Table{Name: "gen_metadata", SQL: "CREATE TABLE gen_metadata (idx integer, data blob, PRIMARY KEY (idx))", Rows: rows}
}

func stepTable(rows ...[]any) sqlitetest.Table {
	return sqlitetest.Table{Name: "steps", SQL: "CREATE TABLE steps (idx integer NOT NULL PRIMARY KEY, step_type integer, metadata blob)", Rows: rows}
}

// conversation writes a database below root and returns its path.
func conversation(t *testing.T, root, app, id string, tables ...sqlitetest.Table) string {
	t.Helper()
	dir := filepath.Join(root, app, "conversations")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, id+".db")
	sqlitetest.Write(t, path, tables...)
	return path
}

func parse(t *testing.T, path string) model.Session {
	t.Helper()
	s, err := New("").ParseFile(path, provider.ParseOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func folderURI(path string) string {
	return (&url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(path), "/")}).String()
}

func TestDiscoverCurrentProject(t *testing.T) {
	root, work := t.TempDir(), t.TempDir()
	app := filepath.Join(work, "my app")
	if err := os.MkdirAll(filepath.Join(app, "web"), 0o755); err != nil {
		t.Fatal(err)
	}
	conversation(t, root, "antigravity", "here", metadataTable(folderURI(app)))
	conversation(t, root, "antigravity-cli", "below", metadataTable(folderURI(app)+"/web/"))
	conversation(t, root, "antigravity", "sibling", metadataTable(folderURI(app)+"-two"))
	conversation(t, root, "antigravity", "above", metadataTable(folderURI(work)))
	conversation(t, root, "antigravity", "nowhere", generationTable())
	if err := os.WriteFile(filepath.Join(root, "antigravity", "conversations", "damaged.db"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for dir, want := range map[string][]string{app: {"below", "here"}, filepath.Join(app, "web"): {"below"}} {
		t.Chdir(dir)
		files, err := New(root).DiscoverFiles(true)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, f := range files {
			got = append(got, conversationID(f))
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("conversations of %s = %q, want %q", filepath.Base(dir), got, want)
		}
	}
	t.Chdir(root) // Windows cannot remove the current directory
}

// This is the only rule about cached tokens. See "Changing an assumption" in
// FORMAT.md before you adapt it.
func TestUsageCountsCacheReadsApart(t *testing.T) {
	stats := decode(join(field(2, 1000), field(3, 50), field(4, 7), field(5, 9000)))
	want := model.Usage{InputTokens: 1000, OutputTokens: 50, CacheWriteTokens: 7, CacheReadTokens: 9000}
	if got := usage(stats); got != want || got.Context() != 10_007 {
		t.Errorf("usage = %+v with a context of %d, want %+v and 10007", got, got.Context(), want)
	}
	parts := decode(join(field(9, 30), field(10, 20)))
	if got := usage(parts); got.OutputTokens != 50 {
		t.Errorf("output of thinking and response = %d, want 50", got.OutputTokens)
	}
}

func TestParseUnusualRows(t *testing.T) {
	root := t.TempDir()
	path := conversation(t, root, "antigravity", "odd",
		generationTable(
			[]any{nil, generation("a", "gemini-3.8-flash", 1, field(2, 100), field(3, 5))},
			[]any{nil, generation("a", "gemini-3.8-flash", 1, field(2, 100), field(3, 5))}, // repeated response
			[]any{nil, nil},
			[]any{nil, 12345},
			[]any{nil, "text"},
			[]any{nil, []byte{0xff, 0xff}},
			[]any{nil, generation("b", "gemini-3.8-flash", 2, field(2, 1<<62), field(3, 7))}, // implausible input
			[]any{nil, generation("c", "gemini-3.8-flash", 3, field(2, 1<<33), field(3, 1))}, // more than 32 bits
		),
		stepTable(
			[]any{nil, 5, join(field(1, at(1)), field(4, field(2, "view_file")))}, // the row ID is the index
			[]any{"text", 5, []byte{}},
			[]any{int64(1) << 62, 5, field(4, field(1, "nameless"))},
			[]any{9, "text", 1.5},
		),
	)
	s := parse(t, path)
	want := model.Usage{InputTokens: 100 + 1<<33, OutputTokens: 13}
	if len(s.Turns) != 3 || s.Usage != want {
		t.Errorf("%d turns with %+v, want 3 with %+v", len(s.Turns), s.Usage, want)
	}
	if tools := map[string]int{"view_file": 1, "unknown": 1}; !maps.Equal(s.ToolCounts, tools) {
		t.Errorf("tools = %v, want %v", s.ToolCounts, tools)
	}
	if !slices.Equal(s.Turns[0].ToolNames, []string{"view_file"}) || s.Project != "unknown" {
		t.Errorf("first turn uses %v in %q", s.Turns[0].ToolNames, s.Project)
	}
}

func TestParseEmptyConversations(t *testing.T) {
	root := t.TempDir()
	started := filepath.Join(root, "started.db")
	if err := os.WriteFile(started, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for name, path := range map[string]string{
		"empty file":   started,
		"empty tables": conversation(t, root, "antigravity", "a", generationTable(), stepTable()),
		"no tables":    conversation(t, root, "antigravity", "b"),
		"other tables": conversation(t, root, "antigravity", "c", sqlitetest.Table{Name: "x", SQL: "CREATE TABLE x (y)", Rows: [][]any{{1}}}),
	} {
		if s := parse(t, path); len(s.Turns) != 0 || s.LastActiveAt.IsZero() || s.ToolCounts == nil {
			t.Errorf("%s: %+v, want a dated session without turns", name, s)
		}
	}
}

func TestProjectFromIndex(t *testing.T) {
	root := t.TempDir()
	path := conversation(t, root, "antigravity", "a", generationTable())
	sqlitetest.Write(t, filepath.Join(root, "antigravity", "conversation_summaries.db"), sqlitetest.Table{
		Name: "conversation_summaries", SQL: "CREATE TABLE conversation_summaries (conversation_id text, workspace_uris text)",
		Rows: [][]any{{"b", `["file:///srv/b"]`}, {"a", `["file:///srv/added", "file:///srv/a"]`}, {"c", "damaged"}},
	})
	if got := parse(t, path).Project; got != "/srv/a" {
		t.Errorf("project = %q, want /srv/a", got)
	}
}
