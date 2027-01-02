package model

import "time"

// WindowKind names how long a usage limit window lasts.
type WindowKind string

// The kinds of windows that are known. Others have no known length.
const (
	WindowFiveHours WindowKind = "5h"
	WindowDaily     WindowKind = "daily"
	WindowWeekly    WindowKind = "weekly"
)

// Length returns how long a window of this kind lasts, or 0 if unknown.
func (k WindowKind) Length() time.Duration {
	switch k {
	case WindowFiveHours:
		return 5 * time.Hour
	case WindowDaily:
		return 24 * time.Hour
	case WindowWeekly:
		return 7 * 24 * time.Hour
	default:
		return 0
	}
}

// LimitWindow is how much of one usage limit of a subscription is used.
type LimitWindow struct {
	Kind     WindowKind
	Model    string    // set if only one model family counts, such as "Opus"
	Used     float64   // percent
	ResetsAt time.Time // zero if the window has not started
}

// LimitPool is a set of limits that the same usage counts against. A tool may
// have several, with separate ones for groups of models.
type LimitPool struct {
	Group     string    // the group of models; empty if the tool has one pool
	Models    []string  // prefixes of the names of those models; empty for all
	Plan      string    // subscription as named by the tool; may be empty
	FetchedAt time.Time // when the tool learned the values
	Windows   []LimitWindow
}
