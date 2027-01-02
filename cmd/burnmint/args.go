package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dogukanoklu/burnmint/internal/analytics"
	"github.com/dogukanoklu/burnmint/internal/provider"
	"github.com/dogukanoklu/burnmint/internal/render/i18n"
	"github.com/dogukanoklu/burnmint/internal/render/web"
	"github.com/dogukanoklu/burnmint/internal/settings"
)

type config struct {
	command      string
	args         []string // of the config command
	help         bool     // show the help of command, or of the program if it is empty
	projectOnly  bool
	session      string
	limit        int
	sort         analytics.SortKey
	since        time.Time
	model        string
	provider     string            // name of the only provider to use; empty for all
	logs         map[string]string // log folders by provider name
	hours        float64
	interval     time.Duration
	ports        []int // for the live report; empty to use the settings
	limits       *bool // in the live report; nil to use the settings
	alertCost    float64
	alertContext int64
	prices       string
	formats      []string
	defaulted    bool // formats were not chosen by the user
	noColor      bool
	out          string
	open         bool
	locale       *i18n.Locale
	theme        web.Theme
}

// wants reports whether format was requested.
func (c config) wants(format string) bool { return slices.Contains(c.formats, format) }

// Output formats.
const (
	formatTable = "table"
	formatJSON  = "json"
	formatCSV   = "csv"
	formatPNG   = "png"
	formatJPEG  = "jpeg"
	formatGIF   = "gif"
	formatSVG   = "svg"
	formatHTML  = "html"
)

type command struct {
	name, summary string
	group         string
	formats       []string // the first is the default; empty if output is fixed
	examples      []string
}

const (
	groupUsage   = "Sessions"
	groupPeriods = "Periods"
	groupShare   = "Share"
	groupOther   = "Other"
)

var (
	groups = []string{groupUsage, groupPeriods, groupShare, groupOther}

	listFormats = []string{formatTable, formatJSON, formatCSV}
	viewFormats = []string{formatTable, formatJSON}
)

var commands = []command{
	{"latest", "Show the most recent session (default)", groupUsage, viewFormats,
		[]string{"burnmint -p", "burnmint -s a1b2c3d4"}},
	{"sessions", "List recent sessions", groupUsage, listFormats,
		[]string{"burnmint sessions -n 20 --sort cost", "burnmint sessions --since 7d -f csv"}},
	{"projects", "Group usage and cost by project", groupUsage, listFormats,
		[]string{"burnmint projects --sort cost"}},
	{"tools", "Show tool call counts", groupUsage, listFormats, []string{"burnmint tools --since 30d"}},
	{"watch", "Follow the most recent session live", groupUsage, nil,
		[]string{"burnmint watch --alert-cost 50 --alert-ctx 250000"}},
	{"live", "Show the HTML report in a browser and keep it up to date", groupUsage, nil,
		[]string{"burnmint live --open", "burnmint live --open --limits", "burnmint live --open --since 30d -i 10", "burnmint live --port 9000"}},
	{"window", "Show a rolling usage window", groupPeriods, viewFormats, []string{"burnmint window --hours 5"}},
	{"limits", "Show subscription limits, asking claude and agy online", groupPeriods, viewFormats,
		[]string{"burnmint limits", "burnmint limits --provider claude --json"}},
	{"today", "Show daily usage for the last 24 hours", groupPeriods, listFormats, []string{"burnmint today"}},
	{"week", "Show daily usage for the last 7 days", groupPeriods, listFormats,
		[]string{"burnmint week --model opus -f json"}},
	{"all", "Show daily usage for all recorded sessions", groupPeriods, listFormats,
		[]string{"burnmint all --since 2026-12-01"}},
	{"mintmark", "Write a set of shareable cards as images", groupShare,
		[]string{formatPNG, formatJPEG, formatGIF, formatSVG, formatHTML},
		[]string{"burnmint mintmark --open", "burnmint mintmark -f gif", "burnmint mintmark -f jpeg --lang tr", "burnmint mintmark -f png,html -o cards"}},
	{"report", "Write a detailed HTML report", groupShare, []string{formatHTML},
		[]string{"burnmint report --open", "burnmint report --provider antigravity", "burnmint report --since 30d -o december.html"}},
	{"config", "Show or change saved settings, such as the port of 'live'", groupOther, nil,
		[]string{"burnmint config", "burnmint config set port 5715,8080", "burnmint config unset port"}},
	{"help", "Show help for burnmint or a command", groupOther, nil, []string{"burnmint help mintmark"}},
	{"version", "Show the version", groupOther, nil, nil},
}

// aliases maps former command names to their current ones.
var aliases = map[string]string{"wrapped": "mintmark"}

func commandNames() []string {
	names := make([]string, len(commands))
	for i, c := range commands {
		names[i] = c.name
	}
	return names
}

func findCommand(name string) (command, bool) {
	i := slices.IndexFunc(commands, func(c command) bool { return c.name == name })
	if i < 0 {
		return command{}, false
	}
	return commands[i], true
}

// option describes a flag. It applies to the listed commands, or to all
// commands if there are none.
type option struct {
	name, short string
	arg, help   string
	commands    []string
	bind        func(fs *flag.FlagSet, name string, c *config)
}

func (o option) appliesTo(command string) bool {
	if len(o.commands) > 0 {
		return slices.Contains(o.commands, command)
	}
	// The limits are those of the account, so nothing about logs applies.
	return command != "limits" || slices.Contains([]string{"provider", "no-color", "help"}, o.name)
}

var (
	fileCommands = []string{"mintmark", "report"}
	pageCommands = append(slices.Clone(fileCommands), "live")
	dataCommands = []string{"latest", "sessions", "projects", "tools", "window", "today", "week", "all", "limits"}
	csvCommands  = []string{"sessions", "projects", "tools", "today", "week", "all"}
)

var options = []option{
	{"project", "p", "", "Only the current directory's project, if it has sessions", nil,
		func(fs *flag.FlagSet, name string, c *config) { fs.BoolVar(&c.projectOnly, name, false, "") }},
	{"since", "", "WHEN", "Only activity since a date (2026-12-01), an age (7d, 2w), today, or yesterday", nil,
		func(fs *flag.FlagSet, name string, c *config) {
			fs.Func(name, "", func(s string) (err error) {
				c.since, err = parseSince(s, time.Now())
				return err
			})
		}},
	{"model", "", "NAME", "Only models whose name contains NAME", nil,
		func(fs *flag.FlagSet, name string, c *config) { fs.StringVar(&c.model, name, "", "") }},
	{"provider", "", "NAME", "Only logs of one tool: " + strings.Join(providerNames(), " or "), nil,
		func(fs *flag.FlagSet, name string, c *config) {
			fs.Func(name, "", func(s string) error {
				c.provider = strings.ToLower(s)
				return checkProvider(c.provider)
			})
		}},
	{"logs", "", "NAME=DIR", "Read the logs of a tool from DIR; may be repeated", nil,
		func(fs *flag.FlagSet, name string, c *config) {
			fs.Func(name, "", func(s string) error {
				tool, dir, _ := strings.Cut(s, "=")
				tool = strings.ToLower(tool)
				if dir == "" {
					return errors.New("must have the form NAME=DIR")
				}
				if err := checkProvider(tool); err != nil {
					return err
				}
				if info, err := os.Stat(dir); err != nil || !info.IsDir() {
					return fmt.Errorf("%s is not a directory", dir)
				}
				if c.logs == nil {
					c.logs = make(map[string]string)
				}
				c.logs[tool] = dir
				return nil
			})
		}},
	{"session", "s", "ID", "Show the session whose ID starts with ID", []string{"latest"},
		func(fs *flag.FlagSet, name string, c *config) { fs.StringVar(&c.session, name, "", "") }},
	{"limit", "n", "N", "Number of sessions (default 12)", []string{"sessions"},
		func(fs *flag.FlagSet, name string, c *config) {
			c.limit = 12
			fs.Func(name, "", func(s string) error {
				n, err := strconv.Atoi(s)
				if err != nil || n < 1 {
					return errors.New("must be a whole number of at least 1")
				}
				c.limit = n
				return nil
			})
		}},
	{"sort", "", "KEY", "Order: date, cost, or tokens (default date)", []string{"sessions", "projects"},
		func(fs *flag.FlagSet, name string, c *config) {
			c.sort = analytics.SortDate
			fs.Func(name, "", func(s string) error {
				c.sort = analytics.SortKey(s)
				if !slices.Contains([]analytics.SortKey{analytics.SortDate, analytics.SortCost, analytics.SortTokens}, c.sort) {
					return errors.New("must be date, cost, or tokens")
				}
				return nil
			})
		}},
	{"hours", "", "H", "Length of the window in hours (default 5)", []string{"window"},
		func(fs *flag.FlagSet, name string, c *config) {
			c.hours = 5
			fs.Func(name, "", floatRange(&c.hours, 0, 1e6))
		}},
	{"interval", "i", "SEC", "Polling interval in seconds (default 3)", []string{"watch", "live"},
		func(fs *flag.FlagSet, name string, c *config) {
			c.interval = 3 * time.Second
			fs.Func(name, "", func(s string) error {
				seconds, err := strconv.ParseFloat(s, 64)
				if err != nil || !(seconds >= 0.5 && seconds <= 86400) { // also rejects NaN
					return errors.New("must be between 0.5 and 86400")
				}
				c.interval = time.Duration(seconds * float64(time.Second))
				return nil
			})
		}},
	{"port", "", "LIST", "Port of the local server, or several to try in order; 0 is any free port (default: see 'burnmint config')", []string{"live"},
		func(fs *flag.FlagSet, name string, c *config) {
			fs.Func(name, "", func(s string) (err error) {
				c.ports, err = settings.ParsePorts(s)
				return err
			})
		}},
	{"limits", "", "", "Show the usage limits of the subscriptions, by running claude and agy, which contact their vendors (default: see 'burnmint config')", []string{"live"},
		func(fs *flag.FlagSet, name string, c *config) {
			fs.BoolFunc(name, "", func(s string) error {
				on, err := strconv.ParseBool(s)
				c.limits = &on
				return err
			})
		}},
	{"alert-cost", "", "USD", "Alert when the session cost reaches USD", []string{"watch"},
		func(fs *flag.FlagSet, name string, c *config) { fs.Func(name, "", floatRange(&c.alertCost, 0, 1e9)) }},
	{"alert-ctx", "", "TOKENS", "Alert when the context reaches TOKENS", []string{"watch"},
		func(fs *flag.FlagSet, name string, c *config) {
			fs.Func(name, "", func(s string) error {
				n, err := strconv.ParseInt(s, 10, 64)
				if err != nil || n < 1 {
					return errors.New("must be a positive whole number")
				}
				c.alertContext = n
				return nil
			})
		}},
	{"format", "f", "LIST", "", slices.Concat(dataCommands, fileCommands),
		func(fs *flag.FlagSet, name string, c *config) {
			fs.Func(name, "", func(s string) error {
				c.formats = strings.Split(strings.ToLower(s), ",")
				return nil
			})
		}},
	{"json", "", "", "Same as --format json", dataCommands, bindFormat(formatJSON)},
	{"csv", "", "", "Same as --format csv", csvCommands, bindFormat(formatCSV)},
	{"out", "o", "PATH", "", fileCommands,
		func(fs *flag.FlagSet, name string, c *config) { fs.StringVar(&c.out, name, "", "") }},
	{"open", "", "", "Open the result", pageCommands,
		func(fs *flag.FlagSet, name string, c *config) { fs.BoolVar(&c.open, name, false, "") }},
	{"lang", "", "CODE", "Language: en, tr, kmr (Kurmanji), or ckb (Sorani) (default en)", pageCommands,
		func(fs *flag.FlagSet, name string, c *config) {
			c.locale = i18n.English
			fs.Func(name, "", func(s string) (err error) {
				c.locale, err = i18n.Get(s)
				return err
			})
		}},
	{"theme", "", "NAME", "Banknote colors: original or burnmint (default original)", pageCommands,
		func(fs *flag.FlagSet, name string, c *config) {
			fs.Func(name, "", func(s string) (err error) {
				c.theme, err = web.ParseTheme(s)
				return err
			})
		}},
	{"prices", "", "FILE", "JSON file overriding the built-in prices", nil,
		func(fs *flag.FlagSet, name string, c *config) { fs.StringVar(&c.prices, name, "", "") }},
	{"no-color", "", "", "Disable colors; also set by the NO_COLOR variable", nil,
		func(fs *flag.FlagSet, name string, c *config) { fs.BoolVar(&c.noColor, name, false, "") }},
	{"help", "h", "", "Show help; combine with a command for its flags", nil,
		func(fs *flag.FlagSet, name string, c *config) { fs.BoolVar(&c.help, name, false, "") }},
}

func providerNames() []string {
	var names []string
	for _, p := range provider.Registry() {
		names = append(names, p.Name())
	}
	return names
}

func checkProvider(name string) error {
	if names := providerNames(); !slices.Contains(names, name) {
		return fmt.Errorf("unknown tool %q (want %s)", name, strings.Join(names, " or "))
	}
	return nil
}

// selectProviders applies --provider and --logs to the registered providers.
func (c config) selectProviders() []provider.Provider {
	var selected []provider.Provider
	for _, p := range provider.Registry() {
		if c.provider != "" && p.Name() != c.provider {
			continue
		}
		if dir, ok := c.logs[p.Name()]; ok {
			p = p.At(dir)
		}
		selected = append(selected, p)
	}
	return selected
}

func bindFormat(format string) func(*flag.FlagSet, string, *config) {
	return func(fs *flag.FlagSet, name string, c *config) {
		fs.BoolFunc(name, "", func(string) error {
			c.formats = append(c.formats, format)
			return nil
		})
	}
}

// floatRange parses a number above low and up to high into target.
func floatRange(target *float64, low, high float64) func(string) error {
	return func(s string) error {
		v, err := strconv.ParseFloat(s, 64)
		if err != nil || !(v > low && v <= high) { // also rejects NaN
			return fmt.Errorf("must be a number above %g and at most %.0f", low, high)
		}
		*target = v
		return nil
	}
}

// parseSince parses a local date, or an age in days or weeks. All forms refer
// to the start of a day.
func parseSince(s string, now time.Time) (time.Time, error) {
	invalid := errors.New("must be a date like 2026-12-01, an age like 7d or 2w, today, or yesterday")
	year, month, day := now.Date()
	today := time.Date(year, month, day, 0, 0, 0, 0, now.Location())
	switch s {
	case "":
		return time.Time{}, invalid
	case "today":
		return today, nil
	case "yesterday":
		return today.AddDate(0, 0, -1), nil
	}
	if t, err := time.ParseInLocation(time.DateOnly, s, now.Location()); err == nil {
		return t, nil
	}
	n, err := strconv.Atoi(s[:len(s)-1])
	if err != nil || n < 0 || n > 36500 {
		return time.Time{}, invalid
	}
	switch s[len(s)-1] {
	case 'd':
		return today.AddDate(0, 0, -n), nil
	case 'w':
		return today.AddDate(0, 0, -7*n), nil
	default:
		return time.Time{}, invalid
	}
}

func parseArgs(args []string) (config, error) {
	var cfg config
	fs := flag.NewFlagSet("burnmint", flag.ContinueOnError)
	fs.SetOutput(io.Discard) // run reports errors and usage
	for _, o := range options {
		o.bind(fs, o.name, &cfg)
		if o.short != "" {
			o.bind(fs, o.short, &cfg)
		}
	}
	version := fs.Bool("version", false, "")

	// Package flag stops at the first positional argument. Resume after it so
	// that flags may appear on both sides of the command.
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return config{}, flagError(err)
		}
		if fs.NArg() == 0 {
			break
		}
		positional = append(positional, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if *version {
		return config{command: "version"}, nil
	}
	if len(positional) > 0 && positional[0] == "help" {
		cfg.help = true
		positional = positional[1:]
	}
	if len(positional) > 0 && positional[0] == "config" && !cfg.help {
		cfg.args = positional[1:]
		if err := checkConfigArgs(cfg.args); err != nil {
			return config{}, err
		}
		positional = positional[:1]
	}
	if len(positional) > 1 {
		return config{}, fmt.Errorf("unexpected argument %q", positional[1])
	}
	if len(positional) == 1 {
		cfg.command = positional[0]
		if name, ok := aliases[cfg.command]; ok {
			cfg.command = name
		}
	} else if !cfg.help {
		cfg.command = "latest"
	}
	if cfg.help && cfg.command == "" {
		return cfg, nil
	}
	cmd, ok := findCommand(cfg.command)
	if !ok {
		return config{}, fmt.Errorf("unknown command %q%s", cfg.command, suggest(cfg.command, commandNames(), ""))
	}
	if cfg.help {
		return cfg, nil
	}

	var misplaced error
	fs.Visit(func(f *flag.Flag) {
		for _, o := range options {
			if (o.name == f.Name || o.short == f.Name) && !o.appliesTo(cmd.name) && misplaced == nil {
				misplaced = fmt.Errorf("--%s is not supported by %q, only by %s", o.name, cmd.name, strings.Join(o.commands, ", "))
				if len(o.commands) == 0 {
					misplaced = fmt.Errorf("--%s is not supported by %q, as limits are not read from logs", o.name, cmd.name)
				}
			}
		}
	})
	if misplaced != nil {
		return config{}, misplaced
	}
	if err := cfg.setFormats(cmd); err != nil {
		return config{}, err
	}
	if cmd.name == "mintmark" && slices.Contains([]string{".svg", ".png", ".jpg", ".jpeg", ".gif", ".html"}, strings.ToLower(filepath.Ext(cfg.out))) {
		return config{}, errors.New(`--out must name a directory for "mintmark"; choose the file type with --format`)
	}
	return cfg, nil
}

// setFormats checks the requested formats and applies the default of cmd.
func (c *config) setFormats(cmd command) error {
	if len(cmd.formats) == 0 {
		return nil
	}
	if len(c.formats) == 0 {
		c.formats, c.defaulted = cmd.formats[:1], true
		return nil
	}
	var formats []string
	for _, f := range c.formats {
		f = strings.TrimSpace(f)
		if f == "jpg" {
			f = formatJPEG
		}
		if !slices.Contains(cmd.formats, f) {
			return fmt.Errorf("%q does not support the format %q (want %s)", cmd.name, f, strings.Join(cmd.formats, ", "))
		}
		if !slices.Contains(formats, f) {
			formats = append(formats, f)
		}
	}
	if len(formats) > 1 && cmd.name != "mintmark" {
		return fmt.Errorf("%q writes one format at a time", cmd.name)
	}
	c.formats = formats
	return nil
}

// flagError rewrites errors of package flag and suggests corrections.
func flagError(err error) error {
	name, ok := strings.CutPrefix(err.Error(), "flag provided but not defined: -")
	if !ok {
		return err
	}
	name = strings.TrimPrefix(name, "-")
	if slices.Contains([]string{formatPNG, formatJPEG, "jpg", formatGIF, formatSVG, formatHTML}, name) {
		return fmt.Errorf("unknown flag --%s; use --format %s", name, name)
	}
	names := make([]string, len(options))
	for i, o := range options {
		names[i] = o.name
	}
	return fmt.Errorf("unknown flag --%s%s", name, suggest(name, names, "--"))
}

// suggest returns a hint naming the candidate closest to name, if any is close.
func suggest(name string, candidates []string, prefix string) string {
	best, distance := "", 3
	for _, c := range candidates {
		if d := editDistance(name, c); d < distance && d < len(c) {
			best, distance = c, d
		}
	}
	if best == "" {
		return ""
	}
	return fmt.Sprintf("; did you mean %q?", prefix+best)
}

// editDistance returns the number of single-byte edits that turn a into b.
func editDistance(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range len(a) {
		diagonal := row[0]
		row[0] = i + 1
		for j := range len(b) {
			substitution := diagonal
			if a[i] != b[j] {
				substitution++
			}
			diagonal = row[j+1]
			row[j+1] = min(substitution, row[j]+1, row[j+1]+1)
		}
	}
	return row[len(b)]
}
