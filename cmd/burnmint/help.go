package main

import (
	"fmt"
	"regexp"
	"runtime/debug"
	"strings"
)

// helpText returns the help of the named command, or an overview if name is
// empty.
func helpText(name string) string {
	var b strings.Builder
	cmd, ok := findCommand(name)
	if !ok {
		overview(&b)
		return b.String()
	}
	usage := cmd.name
	if cmd.name == "config" {
		usage += " " + configArgs
	}
	fmt.Fprintf(&b, "%s.\n\nUsage:\n  burnmint %s [flags]\n\nFlags:\n", cmd.summary, usage)
	for _, specific := range []bool{true, false} {
		for _, o := range options {
			if o.appliesTo(name) && (len(o.commands) > 0) == specific {
				writeOption(&b, o, optionHelp(o, cmd))
			}
		}
	}
	if len(cmd.examples) > 0 {
		b.WriteString("\nExamples:\n")
		for _, e := range cmd.examples {
			fmt.Fprintf(&b, "  %s\n", e)
		}
	}
	return b.String()
}

func overview(b *strings.Builder) {
	b.WriteString("burnmint shows token usage from local AI coding assistant logs.\n\nUsage:\n  burnmint [command] [flags]\n")
	for _, group := range groups {
		fmt.Fprintf(b, "\n%s:\n", group)
		for _, c := range commands {
			if c.group == group {
				fmt.Fprintf(b, "  %-10s  %s\n", c.name, c.summary)
			}
		}
	}
	b.WriteString("\nCommon flags:\n")
	for _, o := range options {
		if len(o.commands) == 0 {
			writeOption(b, o, o.help)
		}
	}
	writeOption(b, option{name: "format", short: "f", arg: "LIST"},
		"Output format: table, json, or csv; for 'mintmark': png, jpeg, gif, svg, or html")
	b.WriteString(`
Costs are API-equivalent estimates. "~" marks a total that excludes models
without a known price.

Examples:
  burnmint                         the most recent session
  burnmint week                    the last 7 days
  burnmint mintmark --open         shareable PNG cards
  burnmint report --open           detailed HTML report
  burnmint live --open             the same report, kept up to date

Run 'burnmint help COMMAND' for the flags of a command.
`)
}

// optionHelp returns the description of o for cmd.
func optionHelp(o option, cmd command) string {
	switch o.name {
	case "format":
		if len(cmd.formats) == 1 {
			return "Output format: " + cmd.formats[0]
		}
		last := len(cmd.formats) - 1
		text := fmt.Sprintf("Output format: %s, or %s (default %s)", strings.Join(cmd.formats[:last], ", "), cmd.formats[last], cmd.formats[0])
		if cmd.name == "mintmark" {
			text += "; separate several with commas. gif covers the animated cards, and html is a gallery page. png, jpeg, and gif need Chrome, Edge, Chromium, or Brave"
		}
		return text
	case "out":
		if cmd.name == "mintmark" {
			return "Output directory (default " + defaultCardDir + ")"
		}
		return "Output file (default " + defaultReport + ")"
	default:
		return o.help
	}
}

// writeOption writes a flag and its description, wrapped to 80 columns.
func writeOption(b *strings.Builder, o option, help string) {
	const indent, width = 26, 80
	left := "      --" + o.name
	if o.short != "" {
		left = "  -" + o.short + ", --" + o.name
	}
	if o.arg != "" {
		left += " " + o.arg
	}
	line := fmt.Sprintf("%-*s", indent, left)
	column := indent
	for i, word := range strings.Fields(help) {
		if i > 0 && column+1+len(word) > width {
			b.WriteString(line + "\n")
			line, column = strings.Repeat(" ", indent), indent
		} else if i > 0 {
			line, column = line+" ", column+1
		}
		line, column = line+word, column+len(word)
	}
	b.WriteString(line + "\n")
}

func versionText() string { return "burnmint " + programVersion() + "\n" }

var pseudoVersion = regexp.MustCompile(`^v[0-9.]+-(?:[0-9a-z.]+\.)?[0-9]{14}-([0-9a-f]{7})[0-9a-f]{5}`)

// shortVersion prepares a version for display in a report. Builds between two
// releases are named by their commit, and others without a version not at all.
func shortVersion(version string) string {
	if m := pseudoVersion.FindStringSubmatch(version); m != nil {
		return m[1]
	}
	if !strings.HasPrefix(version, "v") {
		return ""
	}
	version, _, _ = strings.Cut(version, "+")
	return version
}

// programVersion returns the version recorded by the Go toolchain.
func programVersion() string {
	version, revision := "(devel)", ""
	if info, ok := debug.ReadBuildInfo(); ok {
		if info.Main.Version != "" {
			version = info.Main.Version
		}
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" && version == "(devel)" {
				revision = " " + s.Value[:min(12, len(s.Value))]
			}
		}
	}
	return version + revision
}
