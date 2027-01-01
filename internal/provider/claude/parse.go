package claude

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dogukanoklu/burnmint/internal/model"
	"github.com/dogukanoklu/burnmint/internal/provider"
)

const (
	unknownName     = "unknown"
	compactBoundary = "compact_boundary"
)

// record is the subset of a log line needed for usage accounting.
type record struct {
	Type      string  `json:"type"`
	Subtype   string  `json:"subtype"`
	Timestamp string  `json:"timestamp"`
	CWD       string  `json:"cwd"`
	RequestID string  `json:"requestId"`
	Message   message `json:"message"`
}

type message struct {
	ID    string `json:"id"`
	Model string `json:"model"`
	// Content is either a string or a list of blocks.
	Content json.RawMessage `json:"content"`
	Usage   *usage          `json:"usage"`
}

type usage struct {
	InputTokens              int64 `json:"input_tokens"`
	OutputTokens             int64 `json:"output_tokens"`
	CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
	// CacheCreation splits cache writes by lifetime. Older logs omit it.
	CacheCreation struct {
		Ephemeral5mInputTokens int64 `json:"ephemeral_5m_input_tokens"`
		Ephemeral1hInputTokens int64 `json:"ephemeral_1h_input_tokens"`
	} `json:"cache_creation"`
}

func (u usage) normalize() model.Usage {
	split := u.CacheCreation
	return model.Usage{
		InputTokens:  u.InputTokens,
		OutputTokens: u.OutputTokens,
		// The total normally equals the split; max covers logs with only one.
		CacheWriteTokens: max(u.CacheCreationInputTokens,
			split.Ephemeral5mInputTokens+split.Ephemeral1hInputTokens),
		CacheWrite1hTokens: split.Ephemeral1hInputTokens,
		CacheReadTokens:    u.CacheReadInputTokens,
	}
}

type toolUse struct {
	id   string
	name string
}

// ParseFile implements provider.Provider. Malformed lines are skipped.
func (p *Provider) ParseFile(path string, opts provider.ParseOptions) (model.Session, error) {
	r, err := p.Follow(path, opts)
	if err != nil {
		return model.Session{}, err
	}
	return r.Read()
}

// Follow implements provider.Follower.
func (p *Provider) Follow(path string, opts provider.ParseOptions) (provider.LogReader, error) {
	root, err := p.rootDir()
	if err != nil {
		return nil, err
	}
	return &logReader{path: path, folder: projectFolder(root, path), opts: opts}, nil
}

// tailSize is the number of bytes that identify the part of a log already read.
const tailSize = 64

// logReader implements provider.LogReader.
type logReader struct {
	path, folder string
	opts         provider.ParseOptions
	parser       *sessionParser
	offset       int64  // end of the part already read
	tail         []byte // the last bytes before offset
}

func (r *logReader) Read() (model.Session, error) {
	f, err := os.Open(r.path)
	if err != nil {
		return model.Session{}, fmt.Errorf("open Claude log: %w", err)
	}
	defer f.Close()

	if r.parser == nil || !r.continues(f) {
		r.parser = newSessionParser(r.path, r.folder, r.opts)
		r.offset, r.tail = 0, nil
	}
	if _, err := f.Seek(r.offset, io.SeekStart); err != nil {
		return model.Session{}, fmt.Errorf("read Claude log %s: %w", r.path, err)
	}
	in := bufio.NewReaderSize(f, 64<<10)
	var line []byte // reused, because lines can be megabytes long
	for {
		line, err = readLine(in, line[:0])
		if err != nil && !errors.Is(err, io.EOF) {
			return model.Session{}, fmt.Errorf("read Claude log %s: %w", r.path, err)
		}
		var rec record
		valid := json.Unmarshal(line, &rec) == nil
		if valid {
			r.parser.add(rec)
		}
		// A last line that is still being written is read again next time.
		if err == nil || valid {
			r.offset += int64(len(line))
			r.tail = append(r.tail[:0], line[max(0, len(line)-tailSize):]...)
		}
		if err != nil {
			break
		}
	}

	s := r.parser.session
	if s.LastActiveAt.IsZero() {
		info, err := f.Stat()
		if err != nil {
			return model.Session{}, fmt.Errorf("stat Claude log: %w", err)
		}
		s.LastActiveAt = info.ModTime().UTC()
	}
	return s, nil
}

// continues reports whether f still contains what was read last.
func (r *logReader) continues(f *os.File) bool {
	tail := make([]byte, len(r.tail))
	_, err := f.ReadAt(tail, r.offset-int64(len(tail)))
	return (err == nil || errors.Is(err, io.EOF)) && bytes.Equal(tail, r.tail)
}

// readLine appends the next line to line, including its end.
func readLine(r *bufio.Reader, line []byte) ([]byte, error) {
	for {
		part, err := r.ReadSlice('\n')
		line = append(line, part...)
		if !errors.Is(err, bufio.ErrBufferFull) {
			return line, err
		}
	}
}

// sessionParser accumulates the records of one log file.
type sessionParser struct {
	session     model.Session
	since       time.Time
	modelFilter string // lowercase
	folderKey   string // lowercase project folder name
	hasCWD      bool
	compacted   bool           // a compaction awaits its following turn
	turnByID    map[string]int // message or request ID to index in session.Turns
	seenTools   map[string]bool
}

func newSessionParser(path, folder string, opts provider.ParseOptions) *sessionParser {
	return &sessionParser{
		session: model.Session{
			ID:         strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)),
			Provider:   providerName,
			Project:    guessProject(folder),
			ByModel:    make(map[string]model.Usage),
			ToolCounts: make(map[string]int),
		},
		since:       opts.Since,
		modelFilter: strings.ToLower(opts.ModelFilter),
		folderKey:   strings.ToLower(folder),
		turnByID:    make(map[string]int),
		seenTools:   make(map[string]bool),
	}
}

func (sp *sessionParser) add(rec record) {
	s := &sp.session

	// The folder name is lossy, so prefer the directory it was derived from.
	// The working directory can change mid-session; ignore any other value.
	if !sp.hasCWD && rec.CWD != "" && encodePath(rec.CWD) == sp.folderKey {
		s.Project = provider.NormalizePath(rec.CWD)
		sp.hasCWD = true
	}

	// A missing or invalid timestamp leaves ts zero; such records are kept.
	ts, err := time.Parse(time.RFC3339, rec.Timestamp)
	if err == nil {
		ts = ts.UTC()
		if ts.Before(sp.since) {
			return
		}
		if s.StartedAt.IsZero() || ts.Before(s.StartedAt) {
			s.StartedAt = ts
		}
		if ts.After(s.LastActiveAt) {
			s.LastActiveAt = ts
		}
	}

	if rec.Type == compactBoundary || rec.Subtype == compactBoundary {
		s.Compactions++
		sp.compacted = true
	}

	msg := rec.Message
	modelName := msg.Model
	if modelName == "" {
		modelName = unknownName
	}
	if !strings.Contains(strings.ToLower(modelName), sp.modelFilter) {
		return
	}

	// One response spans several records that share an ID and repeat its usage,
	// while its tool calls may be spread across them. Count usage once per
	// response but collect tool calls from every record.
	id := msg.ID
	if id == "" {
		id = rec.RequestID
	}
	turn, known := -1, false
	if id != "" {
		if i, ok := sp.turnByID[id]; ok {
			turn, known = i, true
		}
	}
	if msg.Usage != nil && !known {
		s.AddTurn(model.Turn{
			Timestamp:    ts,
			Model:        modelName,
			Usage:        msg.Usage.normalize(),
			IsCompaction: sp.compacted,
		})
		sp.compacted = false
		turn = len(s.Turns) - 1
		if id != "" {
			sp.turnByID[id] = turn
		}
	}

	for _, tool := range toolUses(msg.Content) {
		if tool.id != "" {
			if sp.seenTools[tool.id] {
				continue
			}
			sp.seenTools[tool.id] = true
		}
		s.ToolCounts[tool.name]++
		if turn >= 0 {
			s.Turns[turn].ToolNames = append(s.Turns[turn].ToolNames, tool.name)
		}
	}
}

// toolUses returns the tool calls in message content, ignoring blocks that do
// not have the expected shape.
func toolUses(content json.RawMessage) []toolUse {
	if !bytes.HasPrefix(content, []byte("[")) {
		return nil
	}
	var blocks []json.RawMessage
	if json.Unmarshal(content, &blocks) != nil {
		return nil
	}
	var tools []toolUse
	for _, raw := range blocks {
		var block struct {
			Type string `json:"type"`
			ID   string `json:"id"`
			Name string `json:"name"`
		}
		if json.Unmarshal(raw, &block) != nil || block.Type != "tool_use" {
			continue
		}
		if block.Name == "" {
			block.Name = unknownName
		}
		tools = append(tools, toolUse{id: block.ID, name: block.Name})
	}
	return tools
}
