package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"burnmint/internal/analytics"
)

const usageText = `burnmint shows token usage from local AI coding assistant logs.

Usage:
  burnmint [command] [flags]

Commands:
  latest      Show the most recent session (default)
  sessions    List recent sessions
  projects    Group usage and cost by project
  tools       Show tool call counts
  window      Show a rolling usage window
  today       Show daily usage for the last 24 hours
  week        Show daily usage for the last 7 days
  all         Show daily usage for all recorded sessions
  watch       Follow the most recent session live

Flags:
  -p, --project           Only sessions of the current directory, if it has any
  -s, --session ID        Show the session whose ID starts with ID
  -n, --limit N           Number of sessions listed by 'sessions' (default 12)
      --sort KEY          Order of 'sessions' and 'projects': date, cost, or
                          tokens (default date)
      --since YYYY-MM-DD  Only activity on or after this local date
      --model NAME        Only models whose name contains NAME
      --hours H           Length of 'window' in hours (default 5)
  -i, --interval SEC      Polling interval of 'watch' in seconds (default 3)
      --alert-cost USD    Alert in 'watch' when the session cost reaches USD
      --alert-ctx TOKENS  Alert in 'watch' when the context reaches TOKENS
      --prices FILE       JSON file overriding the built-in prices
      --json              Write JSON (all commands except 'watch')
      --csv               Write CSV (sessions, projects, tools, today, week, all)
      --no-color          Disable colors; also set by the NO_COLOR variable
  -h, --help              Show this help

Costs are API-equivalent estimates. "~" marks a total that excludes models
without a known price.

Examples:
  burnmint -p
  burnmint sessions -n 20 --sort cost
  burnmint week --model opus --json
  burnmint watch --alert-cost 50 --alert-ctx 250000
`

var (
	commands    = []string{"latest", "sessions", "projects", "tools", "window", "today", "week", "all", "watch"}
	csvCommands = []string{"sessions", "projects", "tools", "today", "week", "all"}
	sortKeys    = []analytics.SortKey{analytics.SortDate, analytics.SortCost, analytics.SortTokens}
)

type config struct {
	command      string
	projectOnly  bool
	session      string
	limit        int
	sort         analytics.SortKey
	since        time.Time
	model        string
	hours        float64
	interval     time.Duration
	alertCost    float64
	alertContext int64
	prices       string
	json         bool
	csv          bool
	noColor      bool
}

func parseArgs(args []string) (config, error) {
	var cfg config
	fs := flag.NewFlagSet("burnmint", flag.ContinueOnError)
	fs.SetOutput(io.Discard) // run reports errors and usage
	for _, name := range []string{"p", "project"} {
		fs.BoolVar(&cfg.projectOnly, name, false, "")
	}
	for _, name := range []string{"s", "session"} {
		fs.StringVar(&cfg.session, name, "", "")
	}
	for _, name := range []string{"n", "limit"} {
		fs.IntVar(&cfg.limit, name, 12, "")
	}
	seconds := 3.0
	for _, name := range []string{"i", "interval"} {
		fs.Float64Var(&seconds, name, seconds, "")
	}
	cfg.sort = analytics.SortDate
	fs.Func("sort", "", func(s string) error {
		cfg.sort = analytics.SortKey(s)
		if !slices.Contains(sortKeys, cfg.sort) {
			return errors.New("must be date, cost, or tokens")
		}
		return nil
	})
	fs.Func("since", "", func(s string) error {
		t, err := time.ParseInLocation(time.DateOnly, s, time.Local)
		if err != nil {
			return errors.New("must have the form YYYY-MM-DD")
		}
		cfg.since = t
		return nil
	})
	fs.StringVar(&cfg.model, "model", "", "")
	fs.Float64Var(&cfg.hours, "hours", 5, "")
	fs.Float64Var(&cfg.alertCost, "alert-cost", 0, "")
	fs.Int64Var(&cfg.alertContext, "alert-ctx", 0, "")
	fs.StringVar(&cfg.prices, "prices", "", "")
	fs.BoolVar(&cfg.json, "json", false, "")
	fs.BoolVar(&cfg.csv, "csv", false, "")
	fs.BoolVar(&cfg.noColor, "no-color", false, "")

	// Package flag stops at the first positional argument. Resume after it so
	// that flags may appear on both sides of the command.
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return config{}, err
		}
		if fs.NArg() == 0 {
			break
		}
		positional = append(positional, fs.Arg(0))
		args = fs.Args()[1:]
	}
	set := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

	cfg.command = "latest"
	if len(positional) > 0 {
		cfg.command = positional[0]
	}
	// The negated comparisons also reject NaN.
	switch {
	case len(positional) > 1:
		return config{}, fmt.Errorf("unexpected argument %q", positional[1])
	case !slices.Contains(commands, cfg.command):
		return config{}, fmt.Errorf("unknown command %q (want one of %s)", cfg.command, strings.Join(commands, ", "))
	case cfg.limit < 1:
		return config{}, errors.New("--limit must be at least 1")
	case !(cfg.hours > 0 && cfg.hours <= 1e6):
		return config{}, errors.New("--hours must be positive and at most 1000000")
	case !(seconds >= 0.5 && seconds <= 86400):
		return config{}, errors.New("--interval must be between 0.5 and 86400 seconds")
	case set["alert-cost"] && !(cfg.alertCost > 0):
		return config{}, errors.New("--alert-cost must be positive")
	case set["alert-ctx"] && cfg.alertContext <= 0:
		return config{}, errors.New("--alert-ctx must be positive")
	case cfg.session != "" && cfg.command != "latest":
		return config{}, fmt.Errorf("--session cannot be combined with %q", cfg.command)
	case cfg.json && cfg.csv:
		return config{}, errors.New("--json and --csv are mutually exclusive")
	case cfg.json && cfg.command == "watch":
		return config{}, errors.New(`--json is not supported by "watch"`)
	case cfg.csv && !slices.Contains(csvCommands, cfg.command):
		return config{}, fmt.Errorf("--csv is not supported by %q", cfg.command)
	}
	cfg.interval = time.Duration(seconds * float64(time.Second))
	return cfg, nil
}
