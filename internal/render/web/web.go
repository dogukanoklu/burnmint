// Package web renders self-contained SVG and HTML reports. The output embeds
// all styles, scripts, and images, and loads nothing over the network.
package web

import (
	"embed"
	"encoding/base64"
	"fmt"
	"html/template"
	"io"
	"strings"
	"time"

	"github.com/dogukanoklu/burnmint/assets/brand"
	"github.com/dogukanoklu/burnmint/internal/analytics"
	"github.com/dogukanoklu/burnmint/internal/persona"
	"github.com/dogukanoklu/burnmint/internal/pricing"
	"github.com/dogukanoklu/burnmint/internal/render/i18n"
)

//go:embed templates
var templateFiles embed.FS

var templates = template.Must(template.ParseFS(templateFiles, "templates/*.tmpl", "templates/cards/*.tmpl"))

// Provider names a tool whose logs are part of a report.
type Provider struct {
	Name  string // as in model.Session
	Title string
}

// Data is the input of all reports. It must cover at least one session.
type Data struct {
	Sessions  []analytics.SessionStats // most recent first
	Summary   analytics.Summary
	Tools     analytics.ToolStats
	Prices    *pricing.Table
	Providers []Provider // the tools with usage
	Generated time.Time
	Version   string // of the program; may be empty
	Location  *time.Location
	Locale    *i18n.Locale
	Theme     Theme // colors of the banknotes
	Live      *Live // set if the report is served and follows the logs
}

// Live describes the state of a served report.
type Live struct {
	Run      string        // identifies the server that made the page
	Version  int64         // of the sessions
	Interval time.Duration // between two requests for changes
	Keys     []int         // identify the sessions, in the same order
	Limits   bool          // the page also shows the usage limits
}

// source names the tools of the report. Cards always showed the identifier of
// a single tool, while several need their titles to stay readable.
func (d Data) source() string {
	if len(d.Providers) == 1 {
		return d.Providers[0].Name
	}
	var titles []string
	for _, p := range d.Providers {
		titles = append(titles, p.Title)
	}
	return strings.Join(titles, " + ")
}

// badge is a persona badge prepared for display.
type badge struct {
	Icon        template.HTML
	Name        string
	Description string
}

func (d Data) badge(b persona.Badge) (badge, error) {
	icon, err := brand.Badge(b)
	if err != nil {
		return badge{}, err
	}
	text := d.Locale.Text.BadgeTexts[b]
	return badge{Icon: svg(icon), Name: text.Name, Description: text.Description}, nil
}

// title returns the heading of the mintmark cards, such as "2026 MINTMARK".
func (d Data) title() string {
	years := "-"
	if days := d.Summary.Days; len(days) > 0 {
		first, last := days[0].Date[:4], days[len(days)-1].Date[:4]
		years = first
		if last != first {
			years += "–" + last
		}
	}
	return fmt.Sprintf(d.Locale.Text.MintmarkFormat, d.Locale.Isolate(years)) +
		" · " + d.Locale.Isolate(strings.ToUpper(d.source()))
}

// period returns the first and last active day.
func (d Data) period() string {
	days := d.Summary.Days
	if len(days) == 0 {
		return "-"
	}
	first, last := days[0].Date, days[len(days)-1].Date
	if first == last {
		return d.Locale.Isolate(first)
	}
	return d.Locale.Isolate(first + " – " + last)
}

// svg marks embedded artwork as safe for inlining.
func svg(document string) template.HTML {
	return template.HTML(strings.TrimSpace(document))
}

// favicon returns the logo mark as a data URL.
func favicon() template.URL {
	return template.URL("data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(brand.Mark)))
}

// assets joins embedded stylesheets or scripts in the given order.
func assets(names ...string) (string, error) {
	var joined strings.Builder
	for _, name := range names {
		data, err := templateFiles.ReadFile("templates/" + name)
		if err != nil {
			return "", fmt.Errorf("load report asset: %w", err)
		}
		joined.Write(data)
	}
	return joined.String(), nil
}

func execute(w io.Writer, name string, data any) error {
	if err := templates.ExecuteTemplate(w, name, data); err != nil {
		return fmt.Errorf("render %s: %w", name, err)
	}
	return nil
}
