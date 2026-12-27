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

	"burnmint/assets/brand"
	"burnmint/internal/analytics"
	"burnmint/internal/persona"
	"burnmint/internal/pricing"
	"burnmint/internal/render/i18n"
)

//go:embed templates
var templateFiles embed.FS

var templates = template.Must(template.ParseFS(templateFiles, "templates/*.tmpl", "templates/cards/*.tmpl"))

// Data is the input of all reports. It must cover at least one session.
type Data struct {
	Sessions  []analytics.SessionStats // most recent first
	Summary   analytics.Summary
	Tools     analytics.ToolStats
	Prices    *pricing.Table
	Provider  string
	Generated time.Time
	Location  *time.Location
	Locale    *i18n.Locale
	Theme     Theme // colors of the banknotes
}

// badge is a persona badge prepared for display.
type badge struct {
	Icon        template.HTML
	Name        string
	Description string
}

func (d Data) badges() ([]badge, error) {
	var out []badge
	for _, b := range persona.Assign(d.Summary, d.Tools) {
		icon, err := brand.Badge(b)
		if err != nil {
			return nil, err
		}
		text := d.Locale.Text.BadgeTexts[b]
		out = append(out, badge{Icon: svg(icon), Name: text.Name, Description: text.Description})
	}
	return out, nil
}

// title returns the heading of the wrapped cards, such as "2026 WRAPPED".
func (d Data) title() string {
	years := "-"
	if days := d.Summary.Days; len(days) > 0 {
		first, last := days[0].Date[:4], days[len(days)-1].Date[:4]
		years = first
		if last != first {
			years += "–" + last
		}
	}
	return fmt.Sprintf(d.Locale.Text.WrappedFormat, d.Locale.Isolate(years)) +
		" · " + d.Locale.Isolate(strings.ToUpper(d.Provider))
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

// asset returns an embedded stylesheet or script.
func asset(name string) (string, error) {
	data, err := templateFiles.ReadFile("templates/" + name)
	if err != nil {
		return "", fmt.Errorf("load report asset: %w", err)
	}
	return string(data), nil
}

func execute(w io.Writer, name string, data any) error {
	if err := templates.ExecuteTemplate(w, name, data); err != nil {
		return fmt.Errorf("render %s: %w", name, err)
	}
	return nil
}
