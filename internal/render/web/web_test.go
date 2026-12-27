package web

import (
	"bytes"
	"encoding/xml"
	"errors"
	"html/template"
	"io"
	"math"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"burnmint/internal/analytics"
	"burnmint/internal/model"
	"burnmint/internal/pricing"
	"burnmint/internal/render/i18n"
)

const hostileProject = `/dev/<script>alert("x")</script>`

// testData returns a session with a cache miss, a tool, and every badge
// except those that depend on the clock.
func testData(t *testing.T, lang string) Data {
	t.Helper()
	locale, err := i18n.Get(lang)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	s := model.Session{
		ID: "session-1", Provider: "claude", Project: hostileProject,
		LastActiveAt: start.AddDate(0, 0, 2), ToolCounts: map[string]int{"Read": 3},
	}
	for i, u := range []model.Usage{
		{CacheWriteTokens: 210_000, OutputTokens: 100},
		{CacheReadTokens: 210_000, OutputTokens: 100},
		{CacheReadTokens: 10_000, CacheWriteTokens: 230_000},
	} {
		s.AddTurn(model.Turn{Timestamp: start.AddDate(0, 0, i), Model: "claude-opus-5-6", Usage: u})
	}
	prices := pricing.Default()
	sessions := analytics.Sessions([]model.Session{s}, prices, analytics.SortDate)
	return Data{
		Sessions:  sessions,
		Summary:   analytics.Summarize(sessions, prices, time.UTC),
		Tools:     analytics.Tools([]model.Session{s}),
		Prices:    prices,
		Provider:  "claude",
		Generated: start,
		Location:  time.UTC,
		Locale:    locale,
	}
}

func render(t *testing.T, f func(io.Writer, Data) error, d Data) string {
	t.Helper()
	var b bytes.Buffer
	if err := f(&b, d); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func checkXML(t *testing.T, document string) {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(document))
	for {
		if _, err := dec.Token(); errors.Is(err, io.EOF) {
			return
		} else if err != nil {
			t.Fatalf("invalid XML: %v", err)
		}
	}
}

var external = regexp.MustCompile(`(?i)(https?:)?//[a-z0-9.-]+\.[a-z]{2,}|@import|\burl\([^#]`)

func renderCards(t *testing.T, d Data) []Card {
	t.Helper()
	cards, err := WrappedCards(d)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cards {
		checkXML(t, string(c.SVG))
	}
	return cards
}

func TestOutputIsSelfContained(t *testing.T) {
	for _, lang := range i18n.Codes() {
		d := testData(t, lang)
		cards := renderCards(t, d)
		if len(cards) != 12 {
			t.Errorf("%s: %d cards, want 12", lang, len(cards))
		}
		outputs := map[string]string{"report.html": render(t, ReportHTML, d)}
		outputs["index.html"] = render(t, func(w io.Writer, d Data) error { return WrappedIndex(w, d, cards, []string{"png"}) }, d)
		for _, c := range cards {
			outputs[c.Name+".svg"] = string(c.SVG)
			if !strings.Contains(outputs["index.html"], `href="`+c.Name+`.png"`) {
				t.Errorf("%s: the gallery lacks %s", lang, c.Name)
			}
		}
		for name, out := range outputs {
			for _, match := range external.FindAllString(out, -1) {
				if match != "http://www.w3.org" { // SVG namespace
					t.Errorf("%s %s refers to %q", lang, name, match)
				}
			}
			for _, bad := range []string{"ZgotmplZ", "NaN", "Inf", "%!"} {
				if strings.Contains(out, bad) {
					t.Errorf("%s %s contains %q", lang, name, bad)
				}
			}
		}
		badge := d.Locale.Text.BadgeTexts["Context Hoarder"].Name
		for _, name := range []string{"report.html", "06-persona.svg", "09-share.svg", "10-summary.svg"} {
			if !strings.Contains(outputs[name], badge) {
				t.Errorf("%s %s lacks the badge %q", lang, name, badge)
			}
		}
	}
}

func TestProjectNames(t *testing.T) {
	d := testData(t, "en")
	for _, c := range renderCards(t, d) {
		if out := string(c.SVG); strings.Contains(out, "/dev") || strings.Contains(out, "<script") {
			t.Errorf("%s contains a project path or markup", c.Name)
		}
	}
	out := render(t, ReportHTML, d)
	if strings.Contains(out, hostileProject) {
		t.Error("the report contains an unescaped project name")
	}
	if !strings.Contains(out, "/dev/&lt;script&gt;") {
		t.Error("the report lacks the escaped project name")
	}
}

func TestTopicName(t *testing.T) {
	for project, want := range map[string]string{
		"/home/dev/web-client":                 "WebClient",
		`C:\Users\dev\api_server`:              "ApiServer",
		"/home/dev":                            "~",
		`C:\Users\dev`:                         "~",
		"/":                                    "~",
		"":                                     "~",
		"/srv/a-project-with-a-very-long-name": "AProjectWithAVeryLo…",
	} {
		if got := topicName(project); got != want {
			t.Errorf("topicName(%q) = %q, want %q", project, got, want)
		}
	}
}

func TestTopics(t *testing.T) {
	d := testData(t, "en")
	base := d.Sessions[0]
	d.Sessions = nil
	for i, project := range []string{"/a/app", "/b/app", "/c/web", "/d/one", "/e/two"} {
		s := base
		s.Project = project
		s.Usage.CacheReadTokens += int64(10-i) * 1000
		d.Sessions = append(d.Sessions, s)
	}
	topics := d.topics()
	var names []string
	for _, topic := range topics {
		names = append(names, topic.Name)
	}
	if want := []string{"App", "App (2)", "Web", "Others"}; !slices.Equal(names, want) {
		t.Fatalf("topics = %q, want %q", names, want)
	}
	if got := topics[3]; got.Sessions != 2 || got.Turns != 6 || got.LongestSession != 3 {
		t.Errorf("others = %d sessions, %d turns, longest %d; want 2, 6, 3", got.Sessions, got.Turns, got.LongestSession)
	}
	if d.Sessions[4].Project != "/e/two" {
		t.Error("topics changed its input")
	}
	d.Sessions = d.Sessions[:4]
	if got := d.topics(); len(got) != 4 || got[3].Name != "One" {
		t.Errorf("4 projects: %d topics, want each with its own name", len(got))
	}
}

func TestClock(t *testing.T) {
	d := testData(t, "en")
	at := func(hour, minute int) topic {
		var tp topic
		tp.LastActiveAt = time.Date(2026, 1, 1, hour, minute, 0, 0, time.UTC)
		return tp
	}
	c := newClock(d, []topic{at(15, 0), at(3, 5), at(14, 55), at(9, 0)})
	if m := c.Marks[0]; m.X != c.CenterX+dialRadius || m.Y != clockY || m.Left {
		t.Errorf("15:00 is at %v, %v (left: %v)", m.X, m.Y, m.Left)
	}
	if !c.Marks[3].Left || c.LabelsRight || c.CenterX != 540 {
		t.Errorf("9:00 does not center the dial: %+v", c)
	}
	for i, a := range c.Marks[:3] {
		for _, b := range c.Marks[i+1 : 3] {
			if math.Abs(a.LabelY-b.LabelY) < labelSpacing {
				t.Errorf("labels %s and %s overlap", a.Time, b.Time)
			}
		}
	}

	tl := newTimeline(d, []topic{at(1, 0), at(4, 0)})
	if tl.End != "" || tl.Start != "00:00" || tl.Marks[0].X != 306 || tl.Marks[1].X != 1008 {
		t.Errorf("night timeline = %+v", tl)
	}
	if tl := newTimeline(d, []topic{at(12, 0)}); tl.End != "24:00" || tl.Marks[0].X != 540 {
		t.Errorf("day timeline = %+v", tl)
	}
}

func TestFit(t *testing.T) {
	if got := fit("short", 40, 900, "black"); got != 40 {
		t.Errorf("fit(short) = %v, want 40", got)
	}
	long := strings.Repeat("m", 50)
	if got := fit(long, 40, 900, "black"); got >= 40 || textWidth(long, got, "black") > 900 {
		t.Errorf("fit(long) = %v, which is too wide", got)
	}
}

func TestReportSessionTurns(t *testing.T) {
	d := testData(t, "en")
	row := d.reportSession(d.Sessions[0])
	if len(row.CostliestTurns) != 3 || row.CostliestTurns[0].Number != "#3" {
		t.Errorf("CostliestTurns = %+v, want 3 turns led by #3", row.CostliestTurns)
	}
	if len(row.MissedTurns) != 1 || row.MissedTurns[0].Number != "#3" {
		t.Errorf("MissedTurns = %+v, want only #3", row.MissedTurns)
	}
}

func TestWrappedWithoutBadgesOrPrices(t *testing.T) {
	d := testData(t, "en")
	d.Summary.Over200k, d.Summary.Usage.CacheReadTokens = 0, 0
	d.Summary.Days, d.Tools = d.Summary.Days[:1], analytics.ToolStats{}
	d.Summary.TurnsByHour = [24]int{}
	d.Summary.Cost = pricing.Estimate{Unpriced: []string{"mystery"}}
	cards := renderCards(t, d)
	if out := string(cards[5].SVG); !strings.Contains(out, d.Locale.Text.NoBadges) {
		t.Error("the persona card lacks the note about missing badges")
	}
	receipt := string(cards[6].SVG)
	if !strings.Contains(receipt, "n/a") || strings.Contains(receipt, d.Locale.Text.Cards.Discount) {
		t.Error("the receipt shows a price or discount for unpriced usage")
	}
}

func TestRightToLeft(t *testing.T) {
	d := testData(t, "ckb")
	if got := (cardView{Locale: d.Locale, Width: cardWidth}).X(88); got != 992 {
		t.Errorf("X(88) = %v, want 992", got)
	}
	if out := string(renderCards(t, d)[2].SVG); !strings.Contains(out, `direction="rtl"`) || !strings.Contains(out, "scale(-1 1)") {
		t.Error("the card is not mirrored")
	}
	if out := render(t, ReportHTML, d); !strings.Contains(out, `<html lang="ckb" dir="rtl">`) {
		t.Error("the report is not marked as right-to-left")
	}
}

func TestChart(t *testing.T) {
	day := func(date string, tokens int64) analytics.DayStats {
		return analytics.DayStats{Date: date, Turns: 1, Usage: model.Usage{OutputTokens: tokens}}
	}
	chart, err := newChart([]analytics.DayStats{day("2026-02-27", 10), day("2026-03-02", 40)}, nil, i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	if len(chart.Bars) != 4 || chart.Weekly || chart.Bars[1].HasUsage || !chart.Bars[3].Peak {
		t.Errorf("chart = %+v, want 4 daily bars with a gap and the last as peak", chart)
	}

	chart, err = newChart([]analytics.DayStats{day("2025-01-01", 10), day("2025-01-07", 5), day("2026-01-01", 40)}, nil, i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	if len(chart.Bars) != 53 || !chart.Weekly || chart.Bars[0].Tokens != "15" {
		t.Errorf("weekly = %v with %d bars, first %q; want 53 weekly bars, first 15",
			chart.Weekly, len(chart.Bars), chart.Bars[0].Tokens)
	}
}

func TestNiceStep(t *testing.T) {
	for v, want := range map[float64]float64{0: 1, 1.5: 2, 13e6: 20e6, 50: 50, 51: 100} {
		if got := niceStep(v); math.Abs(got-want) > 1e-6*want {
			t.Errorf("niceStep(%v) = %v, want %v", v, got, want)
		}
	}
}

func TestChartStacksModels(t *testing.T) {
	stats := func(name string, tokens int64) analytics.ModelStats {
		return analytics.ModelStats{Model: name, Usage: model.Usage{OutputTokens: tokens}}
	}
	models := []analytics.ModelStats{stats("a", 50), stats("b", 40), stats("c", 30), stats("d", 20), stats("e", 10)}
	day := analytics.DayStats{Date: "2026-01-01", Usage: model.Usage{OutputTokens: 150}, Models: models}
	chart, err := newChart([]analytics.DayStats{day}, models, i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	var series []int
	for _, s := range chart.Bars[0].Segments {
		series = append(series, s.Series)
	}
	if want := []int{0, 1, 2, lastSeries}; !slices.Equal(series, want) {
		t.Errorf("series = %v, want %v", series, want)
	}
	if !strings.Contains(chart.Bars[0].Tip, "b: 40") {
		t.Errorf("tooltip %q lacks a model", chart.Bars[0].Tip)
	}
}

func TestStreaks(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 1, d, 0, 0, 0, 0, time.UTC) }
	dates := []time.Time{day(1), day(2), day(3), day(6), day(7)}
	for now, want := range map[int]int{7: 2, 8: 2, 9: 0} {
		if current, longest := streaks(dates, day(now).Add(time.Hour)); current != want || longest != 3 {
			t.Errorf("streaks on day %d = %d, %d; want %d, 3", now, current, longest, want)
		}
	}
	if current, longest := streaks(nil, day(1)); current != 0 || longest != 0 {
		t.Errorf("streaks without usage = %d, %d", current, longest)
	}
}

func TestHeatmaps(t *testing.T) {
	d := testData(t, "en") // January 10 to 12, 2026: Saturday to Monday
	dates, err := usageByDate(d.Summary.Days)
	if err != nil {
		t.Fatal(err)
	}
	used := func(m heatmap) (n int) {
		for _, c := range m.Cells {
			if c.Level > 0 {
				n++
			}
		}
		return n
	}
	calendar := newCalendar(d, dates)
	if len(calendar.Cells) != 29*7+1 || used(calendar) != 3 {
		t.Errorf("calendar has %d cells, %d used; want 204 and 3", len(calendar.Cells), used(calendar))
	}
	if last := calendar.Cells[len(calendar.Cells)-1]; last.Level != heatLevels || last.Y != 20 {
		t.Errorf("last day = %+v, want the highest level in the Monday row", last)
	}
	if trend := newTrend(d, dates); len(trend.Rows) != 1 || len(trend.Cells) != 30 || used(trend) != 3 {
		t.Errorf("trend has %d rows, %d cells, %d used; want 1, 30, 3", len(trend.Rows), len(trend.Cells), used(trend))
	}
	if low := heatLevel(1, 1e9); low != 1 {
		t.Errorf("heatLevel of little usage = %d, want 1", low)
	}
}

func TestBanknote(t *testing.T) {
	d := testData(t, "en")
	base := d.Sessions[0]
	for n := 1; n <= 5; n++ {
		d.Sessions = nil
		for i := range n {
			s := base
			s.Project = "/dev/" + strings.Repeat("x", i+1)
			d.Sessions = append(d.Sessions, s)
		}
		view, err := newCardView(d)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"ONE", "TWO", "THREE", "FOUR", "FOUR"}[n-1]
		if note := view.Note; len(note.Buildings) != min(n, maxTopics) || !strings.HasPrefix(note.City, want) {
			t.Errorf("%d projects: %d buildings titled %q", n, len(note.Buildings), note.City)
		}
	}

	note := renderCards(t, testData(t, "en"))[10]
	frame := string(note.Frame(Loop / 2))
	checkXML(t, frame)
	if !note.Animated || !strings.Contains(frame, "--time: 2.000s") || strings.Contains(frame, "prefers-reduced-motion") {
		t.Error("the frame is not stopped at half of the loop")
	}
}

func TestReportOpensGallery(t *testing.T) {
	out := render(t, ReportHTML, testData(t, "en"))
	if n := strings.Count(out, `href="#wrapped"`); n != 3 { // the button and both banknotes
		t.Errorf("%d links to the gallery, want 3", n)
	}
	if strings.Count(out, `<dialog class="gallery" id="wrapped"`) != 1 || strings.Count(out, `data-save="`) != 24 {
		t.Error("the report lacks the gallery or its save buttons")
	}
}

func TestGalleryLinksGIFOnlyForAnimatedCards(t *testing.T) {
	d := testData(t, "en")
	out := render(t, func(w io.Writer, d Data) error { return WrappedIndex(w, d, renderCards(t, d), []string{"gif"}) }, d)
	if strings.Contains(out, "01-intro.gif") || !strings.Contains(out, `href="11-banknote.gif"`) {
		t.Error("the gallery links to missing GIF files")
	}
}

func TestBanknoteThemes(t *testing.T) {
	d := testData(t, "en")
	for theme, want := range map[Theme]string{ThemeOriginal: "#D97757", ThemeBurnmint: "#4ADE80"} {
		d.Theme = theme
		cards := renderCards(t, d)
		for other, colors := range noteThemes {
			for _, c := range cards[10:] {
				if has := strings.Contains(string(c.SVG), ".accent { fill: "+colors.Accent); has != (other == theme) {
					t.Errorf("%s in theme %d: contains accent %s: %v", c.Name, theme, colors.Accent, has)
				}
			}
		}
		if !strings.Contains(string(cards[11].SVG), `fill="`+want+`"`) {
			t.Errorf("theme %d: no building has the color %s", theme, want)
		}
	}
}

func TestCacheSurcharge(t *testing.T) {
	for _, lang := range i18n.Codes() {
		d := testData(t, lang)
		d.Summary.Cost = pricing.Estimate{Cost: 4.5, CacheSaved: -0.9}
		cards := renderCards(t, d)
		text, l := d.Locale.Text, d.Locale
		esc := func(s string) string { return template.HTMLEscapeString(s) }
		receipt := string(cards[6].SVG)
		if !strings.Contains(receipt, esc(text.Cards.CacheSurcharge)) || strings.Contains(receipt, esc(text.Cards.CacheDiscount)) {
			t.Errorf("%s: the receipt does not name a surcharge", lang)
		}
		for name, out := range map[string]string{
			"share": string(cards[8].SVG), "summary": string(cards[9].SVG), "report": render(t, ReportHTML, d),
		} {
			if strings.Contains(out, esc(l.Dollars(-0.9))) || !strings.Contains(out, esc(l.Dollars(0.9))) {
				t.Errorf("%s: %s does not show the surcharge as a positive amount", lang, name)
			}
		}
	}
}

func TestUnpricedSavings(t *testing.T) {
	d := testData(t, "en")
	d.Summary.Cost = pricing.Estimate{Unpriced: []string{"mystery"}}
	cards := renderCards(t, d)
	for name, out := range map[string]string{
		"receipt": string(cards[6].SVG), "share": string(cards[8].SVG), "summary": string(cards[9].SVG),
		"report": render(t, ReportHTML, d),
	} {
		if strings.Contains(out, ">$0.00<") {
			t.Errorf("%s shows $0.00 for unpriced usage", name)
		}
	}
}
