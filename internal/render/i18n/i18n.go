// Package i18n provides translated labels and number formats for reports.
package i18n

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/dogukanoklu/burnmint/internal/pricing"
)

// Unicode controls that keep numbers and Latin text intact in right-to-left
// paragraphs.
const (
	leftToRightIsolate = "\u2066"
	popIsolate         = "\u2069"
)

// Locale holds the labels and formatting rules of one language.
type Locale struct {
	Code string // BCP 47 language tag
	RTL  bool   // written from right to left
	Text Text

	decimal, group              string
	thousand, million, billion  string // suffixes of abbreviated numbers
	symbolFirst, percentLeading bool
	months                      [12]string
	weekdays                    [7]string // abbreviated, from Sunday
}

// Dir returns the text direction as an HTML dir value.
func (l *Locale) Dir() string {
	if l.RTL {
		return "rtl"
	}
	return "ltr"
}

// Isolate protects left-to-right text, such as identifiers, from being
// reordered in right-to-left locales.
func (l *Locale) Isolate(s string) string {
	if !l.RTL {
		return s
	}
	return leftToRightIsolate + s + popIsolate
}

// decimalString formats v with the given number of decimals, or with as many
// as needed if digits is negative.
func (l *Locale) decimalString(v float64, digits int) string {
	s := strconv.FormatFloat(v, 'f', digits, 64)
	whole, fraction, _ := strings.Cut(s, ".")
	var b strings.Builder
	for i, d := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteString(l.group)
		}
		b.WriteRune(d)
	}
	if fraction != "" {
		b.WriteString(l.decimal + fraction)
	}
	return b.String()
}

// Number formats n with thousands separators.
func (l *Locale) Number(n int64) string {
	return l.Isolate(l.decimalString(float64(n), 0))
}

// Short abbreviates n to thousands, millions, or billions.
func (l *Locale) Short(n int64) string {
	v, digits, suffix := l.abbreviate(n)
	return l.Isolate(l.decimalString(v, digits) + suffix)
}

// Tick abbreviates n like Short, but without trailing zeros. It suits round
// numbers, such as those on a chart axis.
func (l *Locale) Tick(n int64) string {
	v, _, suffix := l.abbreviate(n)
	return l.Isolate(l.decimalString(v, -1) + suffix)
}

// Headline abbreviates n with one decimal, for display at large sizes.
func (l *Locale) Headline(n int64) string {
	v, digits, suffix := l.abbreviate(n)
	return l.Isolate(l.decimalString(v, min(digits, 1)) + suffix)
}

// Scaled splits a number formatted like Headline from its unit, given as the
// power of a thousand.
func (l *Locale) Scaled(n int64) (number string, power int) {
	v, digits, _ := l.abbreviate(n)
	for scaled := v; scaled < float64(n)*0.99; scaled *= 1000 {
		power++
	}
	return l.Isolate(l.decimalString(v, min(digits, 1))), power
}

// Decimal formats v with the given number of decimals.
func (l *Locale) Decimal(v float64, digits int) string {
	return l.Isolate(l.decimalString(v, digits))
}

func (l *Locale) abbreviate(n int64) (v float64, digits int, suffix string) {
	v = float64(n)
	// The limits account for rounding, so that 999,999 is 1.00M, not 1000.0k.
	switch {
	case v >= 999_995_000:
		return v / 1e9, 2, l.billion
	case v >= 999_950:
		return v / 1e6, 2, l.million
	case v >= 1_000:
		return v / 1e3, 1, l.thousand
	default:
		return v, 0, ""
	}
}

func (l *Locale) dollars(v float64) string {
	if v < 0 {
		return "-" + l.dollars(-v)
	}
	v = max(v, 0) // drop the sign of a negative zero
	digits := 2
	if v > 0 && v < 0.01 {
		digits = 4
	}
	s := l.decimalString(v, digits)
	if l.symbolFirst {
		return "$" + s
	}
	return s + " $"
}

// Dollars formats an amount in USD.
func (l *Locale) Dollars(v float64) string {
	return l.Isolate(l.dollars(v))
}

// Cost formats an estimate. "~" marks a partial cost, and "n/a" one without
// any priced usage.
func (l *Locale) Cost(e pricing.Estimate) string {
	switch {
	case !e.Partial():
		return l.Dollars(e.Cost)
	case e.Cost == 0:
		return l.Isolate("n/a")
	default:
		return l.Isolate("~" + l.dollars(e.Cost))
	}
}

// Percent formats v, given in percent, with one decimal.
func (l *Locale) Percent(v float64) string {
	return l.percent(v, 1)
}

// WholePercent formats v, given in percent, without decimals.
func (l *Locale) WholePercent(v float64) string {
	return l.percent(v, 0)
}

func (l *Locale) percent(v float64, digits int) string {
	s := l.decimalString(v, digits)
	if l.percentLeading {
		return l.Isolate("%" + s)
	}
	return l.Isolate(s + "%")
}

// Count formats n followed by the matching form of noun.
func (l *Locale) Count(n int, noun Noun) string {
	form := noun.Other
	if n == 1 {
		form = noun.One
	}
	return l.Number(int64(n)) + " " + form
}

// Time formats t to the minute, or as "-" if it is unknown.
func (l *Locale) Time(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return l.Isolate(t.Format("2006-01-02 15:04"))
}

// Month formats the month and year of t.
func (l *Locale) Month(t time.Time) string {
	return l.months[t.Month()-1] + " " + strconv.Itoa(t.Year())
}

// ShortMonth names the month of t in little space.
func (l *Locale) ShortMonth(t time.Time) string {
	if r := []rune(l.months[t.Month()-1]); !l.RTL { // Arabic letters change shape if cut
		return string(r[:3])
	}
	return strconv.Itoa(int(t.Month()))
}

// Weekday returns the abbreviated name of d.
func (l *Locale) Weekday(d time.Weekday) string { return l.weekdays[d] }

// Date formats the day of t with the name of the month.
func (l *Locale) Date(t time.Time) string {
	day := strconv.Itoa(t.Day())
	if l == english {
		return l.months[t.Month()-1] + " " + day + ", " + strconv.Itoa(t.Year())
	}
	return day + " " + l.Month(t)
}

// Upper converts s to upper case by the rules of the language.
func (l *Locale) Upper(s string) string {
	if l == turkish {
		return strings.ToUpperSpecial(unicode.TurkishCase, s)
	}
	return strings.ToUpper(s)
}

// Get returns the locale with the given code.
func Get(code string) (*Locale, error) {
	for _, l := range locales {
		if strings.EqualFold(l.Code, code) {
			return l, nil
		}
	}
	return nil, fmt.Errorf("unsupported language %q (want one of %s)", code, strings.Join(Codes(), ", "))
}

// Codes returns the codes of all locales, starting with the default.
func Codes() []string {
	codes := make([]string, 0, len(locales))
	for _, l := range locales {
		codes = append(codes, l.Code)
	}
	return codes
}

// Saved formats the cache savings of an estimate like Cost. It is "n/a" if
// nothing could be priced.
func (l *Locale) Saved(e pricing.Estimate) string {
	switch {
	case !e.Partial():
		return l.Dollars(e.CacheSaved)
	case e.Cost == 0 && e.CacheSaved == 0:
		return l.Isolate("n/a")
	default:
		return l.Isolate("~" + l.dollars(e.CacheSaved))
	}
}

// Format holds the formatting rules of a locale for use by scripts.
type Format struct {
	RTL, SymbolFirst, PercentLeading, MonthFirst bool
	Decimal, Group, Thousand, Million, Billion   string
	Months, ShortMonths                          [12]string
	Weekdays                                     [7]string // from Sunday
}

// Format returns the rules that the methods of l apply.
func (l *Locale) Format() Format {
	f := Format{
		RTL: l.RTL, SymbolFirst: l.symbolFirst, PercentLeading: l.percentLeading, MonthFirst: l == english,
		Decimal: l.decimal, Group: l.group, Thousand: l.thousand, Million: l.million, Billion: l.billion,
		Months: l.months, Weekdays: l.weekdays,
	}
	for i := range f.ShortMonths {
		f.ShortMonths[i] = l.ShortMonth(time.Date(2026, time.Month(i+1), 1, 0, 0, 0, 0, time.UTC))
	}
	return f
}
