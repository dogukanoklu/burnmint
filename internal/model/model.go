// Package model defines the provider-independent usage types shared by all
// burnmint packages.
package model

import "time"

// Context sizes, in tokens, at which a turn counts as bloated.
const (
	Bloat150k = 150_000
	Bloat200k = 200_000
)

// Usage holds token counts by billing category.
type Usage struct {
	InputTokens      int64
	OutputTokens     int64
	CacheWriteTokens int64 // all cache writes, whatever their lifetime
	// CacheWrite1hTokens is the part of CacheWriteTokens written to a one-hour
	// cache. The remainder has the default five-minute lifetime.
	CacheWrite1hTokens int64
	CacheReadTokens    int64
}

// Add returns the sum of u and v.
func (u Usage) Add(v Usage) Usage {
	return Usage{
		InputTokens:        u.InputTokens + v.InputTokens,
		OutputTokens:       u.OutputTokens + v.OutputTokens,
		CacheWriteTokens:   u.CacheWriteTokens + v.CacheWriteTokens,
		CacheWrite1hTokens: u.CacheWrite1hTokens + v.CacheWrite1hTokens,
		CacheReadTokens:    u.CacheReadTokens + v.CacheReadTokens,
	}
}

// Context returns the number of tokens sent to the model, cached or not.
func (u Usage) Context() int64 {
	return u.InputTokens + u.CacheWriteTokens + u.CacheReadTokens
}

// Total returns the number of tokens across all categories.
func (u Usage) Total() int64 {
	return u.Context() + u.OutputTokens
}

// Turn is a single model response.
type Turn struct {
	Timestamp time.Time // UTC; zero if the log has no valid timestamp
	Model     string
	Usage     Usage
	ToolNames []string
	// IsCompaction reports whether the context was compacted immediately
	// before this turn.
	IsCompaction bool
}

// Session is the normalized content of one log file.
type Session struct {
	ID           string
	Provider     string
	Project      string    // human-readable project path
	StartedAt    time.Time // UTC; zero if unknown
	LastActiveAt time.Time // UTC
	Turns        []Turn
	PeakContext  int64
	Over150k     int // turns with a context of at least Bloat150k
	Over200k     int // turns with a context of at least Bloat200k
	Compactions  int
	Usage        Usage
	// ByModel holds token totals only. Prices can depend on the context size of
	// each turn, so costs must be computed from Turns.
	ByModel    map[string]Usage
	ToolCounts map[string]int
}

// AddTurn appends t and updates the usage and context aggregates. It does not
// update ToolCounts, because logs may record tool calls apart from turns.
func (s *Session) AddTurn(t Turn) {
	s.Turns = append(s.Turns, t)
	s.Usage = s.Usage.Add(t.Usage)
	if s.ByModel == nil {
		s.ByModel = make(map[string]Usage)
	}
	s.ByModel[t.Model] = s.ByModel[t.Model].Add(t.Usage)

	context := t.Usage.Context()
	s.PeakContext = max(s.PeakContext, context)
	if context >= Bloat150k {
		s.Over150k++
	}
	if context >= Bloat200k {
		s.Over200k++
	}
}
