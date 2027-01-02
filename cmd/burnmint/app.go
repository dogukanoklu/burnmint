package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/dogukanoklu/burnmint/internal/analytics"
	"github.com/dogukanoklu/burnmint/internal/limits"
	"github.com/dogukanoklu/burnmint/internal/model"
	"github.com/dogukanoklu/burnmint/internal/pricing"
	"github.com/dogukanoklu/burnmint/internal/provider"
	"github.com/dogukanoklu/burnmint/internal/render/export"
	"github.com/dogukanoklu/burnmint/internal/render/term"
	"github.com/dogukanoklu/burnmint/internal/watch"
)

// topTurns is the number of turns listed per ranking in session details.
const topTurns = 5

var errNoFiles = errors.New("no session files found")

// app executes one command.
type app struct {
	config
	providers []provider.Provider
	stdout    io.Writer
	stderr    io.Writer
	prices    *pricing.Table
	term      *term.Renderer
	progress  bool   // announce slow steps on stderr
	settings  string // path of the settings; empty for the default
	// limiters replaces the tools that tell their limits; nil for those of the
	// selected providers.
	limiters []limits.Source
}

func (a *app) run(ctx context.Context) error {
	if a.command == "config" {
		return a.configure()
	}
	var err error
	if a.prices, err = pricing.Load(a.config.prices); err != nil {
		return err
	}
	tty := isTerminal(a.stdout)
	a.term = term.New(a.stdout, term.Options{
		Color:    tty && !a.noColor && os.Getenv("NO_COLOR") == "",
		Bell:     tty,
		Location: time.Local,
		Home:     homeDir(),
	})
	a.progress = isTerminal(a.stderr)

	now := time.Now()
	switch a.command {
	case "latest":
		return a.showSession()
	case "sessions":
		return a.listSessions()
	case "projects":
		return a.listProjects()
	case "tools":
		return a.listTools()
	case "window":
		return a.showWindow(now.Add(-time.Duration(a.hours * float64(time.Hour))))
	case "limits":
		return a.showLimits(ctx)
	case "today":
		return a.showDays("last 24 hours", now.Add(-24*time.Hour))
	case "week":
		return a.showDays("last 7 days", now.Add(-7*24*time.Hour))
	case "all":
		return a.showDays("all time", time.Time{})
	case "watch":
		return a.watch(ctx)
	case "live":
		return a.live(ctx)
	case "mintmark":
		return a.writeMintmark(ctx, now)
	case "report":
		return a.writeReport(now)
	default:
		return fmt.Errorf("unknown command %q", a.command)
	}
}

// homeDir returns the home directory in the notation of project paths, or "" if
// it is unknown.
func homeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.ToSlash(home)
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func (a *app) options() provider.ParseOptions {
	return provider.ParseOptions{Since: a.since, ModelFilter: a.model}
}

func (a *app) discover() ([]provider.File, error) {
	files, allProjects, err := provider.Discover(a.providers, a.projectOnly)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, errNoFiles
	}
	if allProjects {
		fmt.Fprintln(a.stderr, "burnmint: warning: no sessions found for the current directory; using ALL projects")
	}
	return files, nil
}

// sessions parses all logs with activity since the later of cutoff and
// --since. It warns about unreadable logs instead of failing.
func (a *app) sessions(cutoff time.Time) ([]model.Session, error) {
	files, err := a.discover()
	if err != nil {
		return nil, err
	}
	opts := a.options()
	if cutoff.After(opts.Since) {
		opts.Since = cutoff
	}
	var sessions []model.Session
	for _, f := range files {
		if f.ModTime.Before(opts.Since) {
			break // files are sorted, so the remaining ones are older still
		}
		s, err := f.Parse(opts)
		if errors.Is(err, fs.ErrNotExist) {
			continue // deleted since it was listed
		}
		if err != nil {
			fmt.Fprintf(a.stderr, "burnmint: skipped: %v\n", err)
			continue
		}
		sessions = append(sessions, s)
	}
	return sessions, nil
}

// findSession returns the most recent session, restricted to IDs starting with
// --session if it is set.
func (a *app) findSession() (model.Session, error) {
	files, err := a.discover()
	if err != nil {
		return model.Session{}, err
	}
	prefix := strings.ToLower(a.session)
	for _, f := range files {
		s, err := f.Parse(a.options())
		if err != nil {
			fmt.Fprintf(a.stderr, "burnmint: skipped: %v\n", err)
			continue
		}
		if strings.HasPrefix(strings.ToLower(s.ID), prefix) {
			return s, nil
		}
	}
	return model.Session{}, fmt.Errorf("no session found starting with %q", a.session)
}

func (a *app) showSession() error {
	s, err := a.findSession()
	if err != nil {
		return err
	}
	stats := analytics.AnalyzeSession(s, a.prices)
	top := analytics.RankTurns(s.Turns, a.prices, topTurns)
	if a.wants(formatJSON) {
		return export.SessionJSON(a.stdout, stats, top, a.prices)
	}
	return a.term.Session(stats, analytics.Models(s.Turns, a.prices), top)
}

func (a *app) listSessions() error {
	sessions, err := a.sessions(time.Time{})
	if err != nil {
		return err
	}
	stats := analytics.Sessions(sessions, a.prices, a.sort)
	stats = stats[:min(a.limit, len(stats))]
	switch {
	case a.wants(formatJSON):
		return export.SessionsJSON(a.stdout, stats, a.prices)
	case a.wants(formatCSV):
		return export.SessionsCSV(a.stdout, stats, time.Local)
	default:
		return a.term.Sessions(stats)
	}
}

func (a *app) listProjects() error {
	sessions, err := a.sessions(time.Time{})
	if err != nil {
		return err
	}
	stats := analytics.Projects(analytics.Sessions(sessions, a.prices, analytics.SortDate), a.sort)
	switch {
	case a.wants(formatJSON):
		return export.ProjectsJSON(a.stdout, stats)
	case a.wants(formatCSV):
		return export.ProjectsCSV(a.stdout, stats, time.Local)
	default:
		return a.term.Projects(stats)
	}
}

func (a *app) listTools() error {
	sessions, err := a.sessions(time.Time{})
	if err != nil {
		return err
	}
	stats := analytics.Tools(sessions)
	switch {
	case a.wants(formatJSON):
		return export.ToolsJSON(a.stdout, stats)
	case a.wants(formatCSV):
		return export.ToolsCSV(a.stdout, stats)
	default:
		return a.term.Tools(stats)
	}
}

func (a *app) summarize(cutoff time.Time) (analytics.Summary, error) {
	sessions, err := a.sessions(cutoff)
	if err != nil {
		return analytics.Summary{}, err
	}
	stats := analytics.Sessions(sessions, a.prices, analytics.SortDate)
	return analytics.Summarize(stats, a.prices, time.Local), nil
}

func (a *app) showWindow(cutoff time.Time) error {
	sum, err := a.summarize(cutoff)
	if err != nil {
		return err
	}
	if a.since.After(cutoff) {
		cutoff = a.since
	}
	if a.wants(formatJSON) {
		return export.WindowJSON(a.stdout, sum, a.hours, cutoff)
	}
	return a.term.Window(sum, a.hours, cutoff)
}

func (a *app) showDays(label string, cutoff time.Time) error {
	sum, err := a.summarize(cutoff)
	if err != nil {
		return err
	}
	switch {
	case a.wants(formatJSON):
		return export.SummaryJSON(a.stdout, sum, label)
	case a.wants(formatCSV):
		return export.SummaryCSV(a.stdout, sum)
	default:
		return a.term.Summary(sum, label)
	}
}

func (a *app) watch(ctx context.Context) error {
	if a.projectOnly {
		// Warn once about a fallback; having no logs yet is fine here.
		if _, err := a.discover(); err != nil && !errors.Is(err, errNoFiles) {
			return err
		}
	}
	if err := a.term.WatchHeader(a.interval); err != nil {
		return err
	}
	w := watch.New(watch.Config{
		Discover: func() ([]provider.File, error) {
			files, _, err := provider.Discover(a.providers, a.projectOnly)
			return files, err
		},
		Prices:       a.prices,
		Options:      a.options(),
		AlertCost:    a.alertCost,
		AlertContext: a.alertContext,
		Skipped:      func(err error) { fmt.Fprintf(a.stderr, "burnmint: skipped: %v\n", err) },
	})
	err := w.Run(ctx, a.interval, func(e watch.Event) error {
		return a.term.WatchEvent(e, analytics.Models(e.Session.Turns, a.prices), time.Now())
	})
	if err != nil {
		return err
	}
	return a.term.WatchFooter()
}
