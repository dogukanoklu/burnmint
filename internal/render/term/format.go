package term

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"burnmint/internal/pricing"
)

const timeLayout = "2006-01-02 15:04"

// number formats n with thousands separators.
func number(n int64) string {
	digits := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 && digits[i-1] != '-' {
			b.WriteByte(',')
		}
		b.WriteRune(d)
	}
	return b.String()
}

// short formats n with a k or M suffix.
func short(n int64) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.2fM", float64(n)/1_000_000)
	case n >= 1_000:
		return fmt.Sprintf("%.1fk", float64(n)/1_000)
	default:
		return strconv.FormatInt(n, 10)
	}
}

func dollars(v float64) string {
	if v > 0 && v < 0.01 {
		return fmt.Sprintf("$%.4f", v)
	}
	return fmt.Sprintf("$%.2f", v)
}

// cost formats an estimate. "~" marks a partial cost, and "n/a" one without
// any priced usage.
func cost(e pricing.Estimate) string {
	switch {
	case !e.Partial():
		return dollars(e.Cost)
	case e.Cost == 0:
		return "n/a"
	default:
		return "~" + dollars(e.Cost)
	}
}

func percent(v float64) string {
	return fmt.Sprintf("%.1f%%", v)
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
	return id[:min(8, len(id))]
}

func pad(s string, width int, right bool) string {
	fill := strings.Repeat(" ", max(0, width-utf8.RuneCountInString(s)))
	if right {
		return fill + s
	}
	return s + fill
}
