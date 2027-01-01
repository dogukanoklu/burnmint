package main

import (
	"context"
	"fmt"
	"runtime/debug"
	"time"

	"burnmint/internal/analytics"
	"burnmint/internal/live"
	"burnmint/internal/model"
	"burnmint/internal/provider"
	"burnmint/internal/render/term"
	"burnmint/internal/render/web"
)

// live serves the report on this machine until ctx is canceled.
func (a *app) live(ctx context.Context) error {
	if _, err := a.discover(); err != nil { // also warns about a fallback to all projects
		return err
	}
	// The scope stays the same while the command runs, even if the first logs of
	// the current project appear or its last ones are deleted.
	_, allProjects, err := provider.Discover(a.providers, a.projectOnly)
	if err != nil {
		return err
	}
	projectOnly := a.projectOnly && !allProjects
	if a.progress {
		fmt.Fprintln(a.stderr, "Reading logs...")
	}
	home := homeDir()
	store := live.NewStore(live.Config{
		Discover: func() ([]provider.File, error) {
			files, fellBack, err := provider.Discover(a.providers, projectOnly)
			if fellBack {
				files = nil
			}
			return files, err
		},
		Options: a.options(),
		Prices:  a.prices,
		Prepare: func(s *model.Session) { s.Project = term.ShortenHome(s.Project, home) },
		Skipped: func(err error) { fmt.Fprintf(a.stderr, "burnmint: skipped: %v\n", err) },
	})
	if err := store.Poll(ctx); ctx.Err() != nil {
		return nil // stopped while reading
	} else if err != nil {
		return err
	}
	if len(store.Sessions()) == 0 {
		return errNoUsage
	}
	debug.FreeOSMemory() // reading all logs once needs far more than following them

	server, err := live.Listen(store, a.interval, func(sessions []analytics.SessionStats) web.Data {
		return a.pageData(sessions, time.Now())
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(a.stdout, "Live report at %s\nOnly this computer can open it. Press Ctrl+C to stop.\n", server.URL())
	if a.open {
		if err := openTarget(server.URL()); err != nil {
			fmt.Fprintf(a.stderr, "burnmint: %v\n", err) // the address still works
		}
	}
	return server.Serve(ctx)
}
