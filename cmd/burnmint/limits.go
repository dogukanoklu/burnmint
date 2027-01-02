package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dogukanoklu/burnmint/internal/limits"
	"github.com/dogukanoklu/burnmint/internal/render/export"
	"github.com/dogukanoklu/burnmint/internal/settings"
)

var errNoLimits = errors.New("no usage limits: neither Claude Code nor the Antigravity CLI (agy) could tell them")

// limitSources returns the tools of the selected providers that can tell their
// limits.
func (a *app) limitSources() []limits.Source {
	if a.limiters != nil {
		return a.limiters
	}
	return limits.Sources(a.providers)
}

// limitsHint tells a user who has not chosen yet that there are limits to show.
const limitsHint = "Usage limits are off. Turn them on with: burnmint config set limits on"

// liveLimits returns the tools to ask for the live report, if the user wants
// their limits: by --limits, or else by the saved setting. Unchosen reports that
// neither says whether to.
func (a *app) liveLimits() (sources []limits.Source, unchosen bool) {
	wanted := a.config.limits
	if wanted == nil {
		path, err := a.settingsPath()
		if err != nil {
			return nil, false // there is no place to save a choice
		}
		saved, err := settings.Load(path)
		if err != nil {
			// With --port, damaged settings do not stop the report.
			fmt.Fprintf(a.stderr, "burnmint: %v\n", err)
			return nil, false
		}
		if wanted = saved.Limits; wanted == nil {
			return nil, len(a.limitSources()) > 0
		}
	}
	if !*wanted {
		return nil, false
	}
	return a.limitSources(), false
}

// titles lists the tools of sources, such as "Claude Code and Antigravity".
func titles(sources []limits.Source) string {
	names := make([]string, len(sources))
	for i, s := range sources {
		names[i] = s.Title
	}
	return strings.Join(names, " and ")
}

// showLimits asks the tools once and prints their limits.
func (a *app) showLimits(ctx context.Context) error {
	sources := a.limitSources()
	if a.progress && len(sources) > 0 {
		fmt.Fprintf(a.stderr, "Asking %s...\n", titles(sources))
	}
	reports := limits.Ask(ctx, sources)
	if ctx.Err() != nil {
		return nil // stopped while asking
	}
	found := false
	for _, r := range reports {
		found = found || len(r.Pools) > 0
		if r.Err != nil {
			fmt.Fprintf(a.stderr, "burnmint: %s: %v\n", r.Title, r.Err)
		}
	}
	if !found {
		return errNoLimits
	}
	if a.wants(formatJSON) {
		return export.LimitsJSON(a.stdout, reports, time.Now())
	}
	return a.term.Limits(reports, time.Now())
}
