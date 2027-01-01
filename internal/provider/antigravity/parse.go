package antigravity

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/dogukanoklu/burnmint/internal/model"
	"github.com/dogukanoklu/burnmint/internal/provider"
	"github.com/dogukanoklu/burnmint/internal/sqlite"
)

const unknownName = "unknown"

// checkpointStep is the type of steps that compact the context.
const checkpointStep = 23

// step is an action of the agent, such as a tool call.
type step struct {
	index    int64
	kind     int64
	at       time.Time
	tools    []string
	metadata message
}

// call is one request to a model.
type call struct {
	position   int64 // index of its first step
	at         time.Time
	model      string
	usage      model.Usage
	steps      []int64
	compaction bool // the call summarized the context to compact it
}

// ParseFile implements provider.Provider. Rows that do not have the expected
// shape are skipped. Antigravity may change the file while it is read, which
// can mix up its content or make it look damaged. In that case, ParseFile tries
// again. If changes never pause, it settles for the last result.
func (p *Provider) ParseFile(path string, opts provider.ParseOptions) (model.Session, error) {
	const attempts, pause = 3, 50 * time.Millisecond
	for attempt := 1; ; attempt++ {
		s, err := parseFile(path, opts)
		if err == nil || errors.Is(err, fs.ErrNotExist) {
			return s, err
		}
		if attempt == attempts {
			if errors.Is(err, sqlite.ErrChanged) {
				err = nil
			}
			return s, err
		}
		time.Sleep(pause)
	}
}

// parseFile reads a conversation once. With sqlite.ErrChanged, it also returns
// what it read.
func parseFile(path string, opts provider.ParseOptions) (model.Session, error) {
	db, err := sqlite.Open(path)
	if err != nil {
		return model.Session{}, fmt.Errorf("open Antigravity conversation: %w", err)
	}
	defer db.Close()

	steps, err := readSteps(db)
	if err != nil {
		return model.Session{}, fmt.Errorf("read Antigravity conversation %s: %w", path, err)
	}
	calls, err := readCalls(db, steps)
	if err != nil {
		return model.Session{}, fmt.Errorf("read Antigravity conversation %s: %w", path, err)
	}
	s := model.Session{
		ID:         conversationID(path),
		Provider:   providerName,
		Project:    project(db, path),
		ByModel:    make(map[string]model.Usage),
		ToolCounts: make(map[string]int),
	}
	addCalls(&s, calls, steps, opts)
	if s.LastActiveAt.IsZero() {
		modTime, _, err := provider.Stat(path)
		if err != nil {
			return model.Session{}, fmt.Errorf("stat Antigravity conversation: %w", err)
		}
		s.LastActiveAt = modTime.UTC()
	}
	return s, db.Unchanged()
}

func readSteps(db *sqlite.DB) (map[int64]step, error) {
	steps := make(map[int64]step)
	err := db.Scan("steps", []string{"idx", "step_type", "metadata"}, func(row []any) error {
		index, ok := row[0].(int64)
		if !ok {
			return nil
		}
		s := step{index: index, metadata: decode(blob(row[2]))}
		s.kind, _ = row[1].(int64)
		s.at = s.metadata.time(1)
		for _, v := range s.metadata[4] {
			if b, ok := v.([]byte); ok {
				s.tools = append(s.tools, cmp.Or(decode(b).text(2), unknownName))
			}
		}
		steps[index] = s
		return nil
	})
	return steps, optional(err)
}

// readCalls returns the model calls in the order they happened.
func readCalls(db *sqlite.DB, steps map[int64]step) ([]call, error) {
	var calls []call
	seen := make(map[string]bool) // response IDs
	last := int64(-1)
	err := db.Scan("gen_metadata", []string{"data"}, func(row []any) error {
		generation := decode(blob(row[0]))
		chat := generation.message(1)
		stats := chat.message(4)
		if id := stats.text(11); id != "" {
			if seen[id] {
				return nil
			}
			seen[id] = true
		}
		c := call{
			position: last, steps: generation.integers(2), usage: usage(stats),
			model: modelName(chat.text(21), chat.text(19), attribute(chat, "model_enum")),
			at:    chat.message(9).time(4),
		}
		if len(c.steps) > 0 {
			c.position = c.steps[0]
			if c.at.IsZero() { // newer versions date only the steps
				c.at = steps[c.position].at
			}
		}
		last = c.position
		if c.usage.Total() > 0 {
			calls = append(calls, c)
		}
		return nil
	})
	if err := optional(err); err != nil {
		return nil, err
	}
	for _, s := range steps {
		// Other steps repeat the usage of the call that produced them.
		if s.kind != checkpointStep {
			continue
		}
		if u := usage(s.metadata.message(9)); u.Total() > 0 {
			info := s.metadata.message(24)
			calls = append(calls, call{
				position: s.index, at: s.at, usage: u, compaction: true,
				model: modelName(info.text(20), info.text(8), ""),
			})
		}
	}
	slices.SortStableFunc(calls, func(a, b call) int { return cmp.Compare(a.position, b.position) })
	for i := range calls {
		// The model of a compaction is often unnamed. It is the one in use.
		if calls[i].model != unknownName {
			continue
		}
		if i > 0 {
			calls[i].model = calls[i-1].model
		} else if len(calls) > 1 {
			calls[i].model = calls[1].model
		}
	}
	return calls, nil
}

// addCalls adds the calls and tool uses that match opts to s.
func addCalls(s *model.Session, calls []call, steps map[int64]step, opts provider.ParseOptions) {
	touch := func(at time.Time) {
		if at.IsZero() {
			return
		}
		if s.StartedAt.IsZero() || at.Before(s.StartedAt) {
			s.StartedAt = at
		}
		if at.After(s.LastActiveAt) {
			s.LastActiveAt = at
		}
	}
	early := func(at time.Time) bool { return !at.IsZero() && at.Before(opts.Since) }
	filter := strings.ToLower(opts.ModelFilter)

	pending := maps.Clone(steps) // steps without a call so far
	compacted := false
	for _, c := range calls {
		var tools []string
		for _, index := range c.steps {
			if s, ok := pending[index]; ok {
				tools = append(tools, s.tools...)
				delete(pending, index)
			}
		}
		if early(c.at) {
			continue
		}
		touch(c.at)
		if c.compaction {
			s.Compactions++
		}
		if strings.Contains(c.model, filter) {
			s.AddTurn(model.Turn{
				Timestamp: c.at, Model: c.model, Usage: c.usage, ToolNames: tools,
				IsCompaction: compacted && !c.compaction,
			})
			for _, name := range tools {
				s.ToolCounts[name]++
			}
			compacted = false
		}
		compacted = compacted || c.compaction
	}
	for _, step := range pending {
		if early(step.at) {
			continue
		}
		touch(step.at)
		if filter == "" {
			for _, name := range step.tools {
				s.ToolCounts[name]++
			}
		}
	}
}

// usage converts token counts. Input excludes cached tokens, and output
// includes thinking.
func usage(stats message) model.Usage {
	return model.Usage{
		InputTokens:      stats.count(2),
		OutputTokens:     cmp.Or(stats.count(3), stats.count(9)+stats.count(10)),
		CacheWriteTokens: stats.count(4),
		CacheReadTokens:  stats.count(5),
	}
}

// attribute returns a value of the key-value list of a call.
func attribute(chat message, key string) string {
	for _, v := range chat[20] {
		if b, ok := v.([]byte); ok {
			if pair := decode(b); pair.text(1) == key {
				return pair.text(2)
			}
		}
	}
	return ""
}

// placeholders maps internal names to models. Antigravity 2.19 records only
// these for some calls. A later version may assign them to other models.
var placeholders = map[string]string{
	"MODEL_PLACEHOLDER_M16":  "gemini-3.1-pro",
	"MODEL_PLACEHOLDER_M18":  "gemini-3-flash",
	"MODEL_PLACEHOLDER_M26":  "claude-opus-4-6",
	"MODEL_PLACEHOLDER_M35":  "claude-sonnet-4-6",
	"MODEL_PLACEHOLDER_M36":  "gemini-3.1-pro",
	"MODEL_PLACEHOLDER_M37":  "gemini-3.1-pro",
	"MODEL_PLACEHOLDER_M84":  "gemini-3.5-flash",
	"MODEL_PLACEHOLDER_M318": "gemini-3.8-flash",
	"MODEL_PLACEHOLDER_M319": "gemini-3.8-flash",
	"MODEL_PLACEHOLDER_M320": "gemini-3.8-flash",
}

// modelName returns the public name of a model. The label names the model that
// answered, such as "Gemini 3.1 Pro (High)", while the ID may be an alias or a
// setting like "gemini-pro-default". All thinking levels of a model share a
// name, as they share a price.
func modelName(label, id, enum string) string {
	label, _, _ = strings.Cut(strings.ToLower(label), "(")
	if name := strings.Join(strings.Fields(label), "-"); name != "" {
		if strings.HasPrefix(name, "claude-") {
			name = strings.ReplaceAll(name, ".", "-")
		}
		return name
	}
	id = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(id)), "-tiered")
	if id == "" || strings.HasSuffix(id, "-default") {
		return cmp.Or(placeholders[enum], id, unknownName)
	}
	if id == "gemini-3-flash-a" { // always seen with the label "Gemini 3.5 Flash"
		return "gemini-3.5-flash"
	}
	for _, level := range []string{"-minimal", "-low", "-medium", "-high", "-thinking"} {
		id = strings.TrimSuffix(id, level)
	}
	return id
}

// optional ignores that a table does not exist.
func optional(err error) error {
	if errors.Is(err, sqlite.ErrNoTable) {
		return nil
	}
	return err
}

func blob(v any) []byte {
	switch v := v.(type) {
	case []byte:
		return v
	case string:
		return []byte(v)
	default:
		return nil
	}
}

func text(v any) string { return string(blob(v)) }
