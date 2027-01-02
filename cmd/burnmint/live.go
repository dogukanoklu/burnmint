package main

import (
	"context"
	"fmt"
	"runtime/debug"
	"time"

	"github.com/dogukanoklu/burnmint/internal/analytics"
	"github.com/dogukanoklu/burnmint/internal/limits"
	"github.com/dogukanoklu/burnmint/internal/live"
	"github.com/dogukanoklu/burnmint/internal/model"
	"github.com/dogukanoklu/burnmint/internal/provider"
	"github.com/dogukanoklu/burnmint/internal/render/term"
	"github.com/dogukanoklu/burnmint/internal/render/web"
	"github.com/dogukanoklu/burnmint/internal/settings"
)

// live serves the report on this machine until ctx is canceled.
func (a *app) live(ctx context.Context) error {
	ports, err := a.livePorts()
	if err != nil {
		return err
	}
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
	// Problems with the port should show before the logs are read.
	server, err := a.listen(store, ports)
	if err != nil {
		return err
	}
	defer server.Close()
	sources, unchosen := a.liveLimits()
	if len(sources) > 0 {
		tracker := limits.NewTracker(sources)
		tracker.Warn = func(title string, err error) { fmt.Fprintf(a.stderr, "burnmint: %s: %v\n", title, err) }
		server.FollowLimits(tracker, projectOnly || a.model != "" || !a.since.IsZero())
	}
	if a.progress {
		fmt.Fprintln(a.stderr, "Reading logs...")
	}
	if err := store.Poll(ctx); ctx.Err() != nil {
		return nil // stopped while reading
	} else if err != nil {
		return err
	}
	if len(store.Sessions()) == 0 {
		return errNoUsage
	}
	debug.FreeOSMemory() // reading all logs once needs far more than following them

	fmt.Fprintf(a.stdout, "Live report at %s\nOnly this computer can open it. Press Ctrl+C to stop.\n", server.URL())
	if len(sources) > 0 {
		fmt.Fprintf(a.stdout, "Usage limits come from %s, which contact their vendors for them.\n", titles(sources))
	}
	if unchosen {
		fmt.Fprintln(a.stdout, limitsHint)
	}
	if a.open {
		if err := openTarget(server.URL()); err != nil {
			fmt.Fprintf(a.stderr, "burnmint: %v\n", err) // the address still works
		}
	}
	return server.Serve(ctx)
}

// livePorts returns the ports to try, in order.
func (a *app) livePorts() ([]int, error) {
	if len(a.ports) > 0 {
		return a.ports, nil
	}
	path, err := a.settingsPath()
	if err != nil {
		return settings.DefaultPorts, nil // without a place for settings, there are none
	}
	saved, err := settings.Load(path)
	if err != nil {
		return nil, repairHint(err)
	}
	if len(saved.Ports) > 0 {
		return saved.Ports, nil
	}
	return settings.DefaultPorts, nil
}

// listen opens the first usable port. Only ports of --port are binding.
// Otherwise, it falls back to any free port.
func (a *app) listen(store *live.Store, ports []int) (*live.Server, error) {
	data := func(sessions []analytics.SessionStats) web.Data { return a.pageData(sessions, time.Now()) }
	server, err := live.Listen(store, a.interval, ports, data)
	if err != nil && len(a.ports) == 0 {
		server, err = live.Listen(store, a.interval, []int{settings.AnyPort}, data)
	}
	if err != nil {
		return nil, err
	}
	if port := server.Port(); ports[0] != settings.AnyPort && port != ports[0] {
		fmt.Fprintf(a.stderr, "burnmint: port %d is in use; using %d\n", ports[0], port)
	}
	return server, nil
}
