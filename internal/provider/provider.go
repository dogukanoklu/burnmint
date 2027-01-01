// Package provider defines the interface implemented by log adapters and the
// registry that makes them available to the CLI.
package provider

import (
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/dogukanoklu/burnmint/internal/model"
)

// ParseOptions restricts which log records contribute to a session.
type ParseOptions struct {
	Since       time.Time // ignore records before this time; zero means no limit
	ModelFilter string    // case-insensitive substring of the model name
}

// Provider reads the logs of one AI coding tool.
type Provider interface {
	// Name returns the unique identifier of the provider.
	Name() string
	// Title returns the name of the tool for display.
	Title() string
	// At returns a provider that reads logs under root instead of the default
	// location.
	At(root string) Provider
	// DiscoverFiles returns session log paths, most recently modified first.
	// With projectOnly, it returns only those of the current directory.
	// If projectOnly is set, it prefers logs of the current directory.
	DiscoverFiles(projectOnly bool) ([]string, error)
	// ParseFile normalizes the session log at path.
	ParseFile(path string, opts ParseOptions) (model.Session, error)
}

// Follower is implemented by providers whose logs only grow, so that an open
// view does not have to read them from the start after each change.
type Follower interface {
	// Follow returns a reader of the session log at path.
	Follow(path string, opts ParseOptions) (LogReader, error)
}

// LogReader reads a growing session log. It is not safe for concurrent use.
type LogReader interface {
	// Read parses what was added since the last call and returns the whole
	// session, which shares memory with later results. If the log was replaced,
	// it starts over.
	Read() (model.Session, error)
}

var registered = make(map[string]Provider)

// Register adds p to the registry. Adapters call it from an init function, so
// importing an adapter package enables it. Register is not safe for concurrent
// use and panics if the name is already taken.
func Register(p Provider) {
	name := p.Name()
	if _, ok := registered[name]; ok {
		panic(fmt.Sprintf("provider: %q registered twice", name))
	}
	registered[name] = p
}

// Registry returns the registered providers sorted by name.
func Registry() []Provider {
	providers := make([]Provider, 0, len(registered))
	for _, name := range slices.Sorted(maps.Keys(registered)) {
		providers = append(providers, registered[name])
	}
	return providers
}
