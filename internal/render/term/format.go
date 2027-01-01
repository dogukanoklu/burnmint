package term

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/dogukanoklu/burnmint/internal/pricing"
	"github.com/dogukanoklu/burnmint/internal/render/i18n"
)

const timeLayout = "2006-01-02 15:04"

// Terminal output is always in English.

func number(n int64) string           { return i18n.English.Number(n) }
func short(n int64) string            { return i18n.English.Short(n) }
func dollars(v float64) string        { return i18n.English.Dollars(v) }
func cost(e pricing.Estimate) string  { return i18n.English.Cost(e) }
func percent(v float64) string        { return i18n.English.Percent(v) }
func saved(e pricing.Estimate) string { return i18n.English.Saved(e) }

// escapes matches terminal control sequences: CSI, OSC, and short escapes.
var escapes = regexp.MustCompile(`\x1b(\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(\x07|\x1b\\)?|.)`)

// clean removes control sequences and characters from text that comes from
// logs, so that it cannot restyle or rewrite the terminal.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, escapes.ReplaceAllString(s, ""))
}

func duration(d time.Duration) string {
	if d <= 0 {
		return "-"
	}
	hours, minutes, seconds := int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60
	switch {
	case hours > 0:
		return fmt.Sprintf("%dh %dm", hours, minutes)
	case minutes > 0:
		return fmt.Sprintf("%dm %ds", minutes, seconds)
	default:
		return fmt.Sprintf("%ds", seconds)
	}
}

// bar draws value relative to maximum. Every positive value is visible.
func bar(value, maximum float64, width int) string {
	if value <= 0 || maximum <= 0 {
		return ""
	}
	return strings.Repeat("#", max(1, int(math.Round(value/maximum*float64(width)))))
}

// truncateLeft shortens s to width runes, keeping its end.
func truncateLeft(s string, width int) string {
	r := []rune(s)
	if len(r) <= width {
		return s
	}
	return "..." + string(r[len(r)-width+3:])
}

// shortID abbreviates a session ID to a prefix accepted by --session.
func shortID(id string) string {
	id = clean(id)
	return id[:min(8, len(id))]
}

func pad(s string, width int, right bool) string {
	fill := strings.Repeat(" ", max(0, width-utf8.RuneCountInString(s)))
	if right {
		return fill + s
	}
	return s + fill
}
