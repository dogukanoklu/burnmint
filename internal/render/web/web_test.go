package web

import (
	"bytes"
	"encoding/xml"
	"errors"
	"html/template"
	"io"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/dogukanoklu/burnmint/internal/analytics"
	"github.com/dogukanoklu/burnmint/internal/model"
	"github.com/dogukanoklu/burnmint/internal/persona"
	"github.com/dogukanoklu/burnmint/internal/pricing"
	"github.com/dogukanoklu/burnmint/internal/render/i18n"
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
		Providers: []Provider{{Name: "claude", Title: "Claude Code"}},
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
	cards, err := MintmarkCards(d)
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
		if len(cards) != 14 {
			t.Errorf("%s: %d cards, want 14", lang, len(cards))
		}
		outputs := map[string]string{"report.html": render(t, ReportHTML, d)}
		outputs["index.html"] = render(t, func(w io.Writer, d Data) error { return MintmarkIndex(w, d, cards, []string{"png"}) }, d)
		for _, c := range cards {
			outputs[c.Name+".svg"] = string(c.SVG)
			if !strings.Contains(outputs["index.html"], `href="`+c.Name+`.png"`) {
				t.Errorf("%s: the gallery lacks %s", lang, c.Name)
			}
		}
		// The only link that leaves the report; it loads nothing by itself.
		outputs["report.html"] = strings.Replace(outputs["report.html"], `<a class="source" href="https://github.com/dogukanoklu/burnmint"`, "", 1)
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
	if !strings.Contains(out, `/dev/\u003cscript\u003e`) {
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

// The class "extra" falls back to the same wide font as "black".
func TestTextWidthOfHeavyFonts(t *testing.T) {
	if extra, black := textWidth("OrbitDashboard", 40, "extra ink"), textWidth("OrbitDashboard", 40, "black ink"); extra != black {
		t.Errorf("textWidth(extra) = %v, want %v as for black", extra, black)
	}
}

// A misspelled label would show up as "undefined" in every language.
func TestScriptLabelsExist(t *testing.T) {
	script, err := templateFiles.ReadFile("templates/report.js")
	if err != nil {
		t.Fatal(err)
	}
	labels := regexp.MustCompile(`\bT\.([A-Z]\w*)`).FindAllSubmatch(script, -1)
	if len(labels) == 0 {
		t.Fatal("no labels found")
	}
	for _, m := range labels {
		if _, ok := reflect.TypeFor[i18n.Text]().FieldByName(string(m[1])); !ok {
			t.Errorf("report.js uses the unknown label T.%s", m[1])
		}
	}
}

func TestReportData(t *testing.T) {
	d := testData(t, "en")
	d.Location = time.FixedZone("", 2*60*60)
	d.Sessions[0].ToolCounts = map[string]int{"Read": 3, "Bash": 1}
	d.Sessions[0].Turns[1].ToolNames = []string{"Read", "Read"}
	d.Sessions[0].Turns[1].IsCompaction = true
	d.Sessions[0].Compactions = 2
	d.Sessions[0].Turns[2].Timestamp = time.Time{} // counts as the last activity
	data := d.reportData()

	first := time.Date(2026, 1, 10, 14, 0, 0, 0, time.UTC).Unix() / 60 // local time
	want := reportSession{
		ID: "session-1", Provider: "claude", Last: first + 2*24*60, Compactions: 1,
		Tools: []int64{1, 1, 0, 1}, // one call each of Bash and Read
		Turns: []reportTurn{
			{first, 0, 0, 210_000, 0, 100, 1_052_000, -210_000, 0},
			{24 * 60, 0, 0, 0, 210_000, 100, 44_000, 798_000, turnAfterCompaction, 0, 0},
			{24 * 60, 0, 0, 230_000, 10_000, 0, 1_152_000, -192_000, turnMissedCache | turnUndated},
		},
	}
	if len(data.Sessions) != 1 || !reflect.DeepEqual(data.Sessions[0], want) {
		t.Errorf("session data\n got %+v\nwant %+v", data.Sessions, want)
	}
	if !slices.Equal(data.Tools, []string{"Read", "Bash"}) || len(data.Models) != 1 || !data.Models[0].Priced {
		t.Errorf("tools %v, models %v", data.Tools, data.Models)
	}
	if !slices.Contains(data.Badges["claude"], persona.ContextHoarder) {
		t.Errorf("badges = %v, want Context Hoarder", data.Badges)
	}
}

func TestReportSourceFilter(t *testing.T) {
	d := testData(t, "en")
	const comparison = `id="comparison"`
	if out := render(t, ReportHTML, d); strings.Contains(out, comparison) {
		t.Error("a report of one source compares sources")
	}
	d.Providers = append(d.Providers, Provider{Name: "antigravity", Title: "Antigravity"})
	out := render(t, ReportHTML, d)
	for _, want := range []string{comparison, `data-provider="antigravity"`, "Claude Code &#43; Antigravity"} {
		if !strings.Contains(out, want) {
			t.Errorf("a report of two sources lacks %q", want)
		}
	}
	if got := d.title(); !strings.HasSuffix(got, "CLAUDE CODE + ANTIGRAVITY") {
		t.Errorf("title = %q", got)
	}
}

func TestMintmarkWithoutBadgesOrPrices(t *testing.T) {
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

	note := renderCards(t, testData(t, "en"))[12]
	frame := string(note.Frame(Loop / 2))
	checkXML(t, frame)
	if !note.Animated || !strings.Contains(frame, "--time: 2.000s") || strings.Contains(frame, "prefers-reduced-motion") {
		t.Error("the frame is not stopped at half of the loop")
	}
}

func TestReportOpensGallery(t *testing.T) {
	out := render(t, ReportHTML, testData(t, "en"))
	header, main, _ := strings.Cut(out, "<main")
	main, _, _ = strings.Cut(main, "</main>")
	if !strings.Contains(header, `id="share" data-card="8"`) { // the card for sharing
		t.Error("the header lacks the button that opens the gallery")
	}
	if strings.Contains(main, "data:image") || strings.Contains(main, "data-card") {
		t.Error("the dashboard shows mintmark cards outside of the dialog")
	}
	if strings.Count(out, `<dialog class="gallery" id="mintmark"`) != 1 || strings.Count(out, `data-save="`) != 28 || strings.Count(out, `data-copy="`) != 2 {
		t.Error("the report lacks the gallery or its buttons")
	}
}

func TestGalleryLinksGIFOnlyForAnimatedCards(t *testing.T) {
	d := testData(t, "en")
	out := render(t, func(w io.Writer, d Data) error { return MintmarkIndex(w, d, renderCards(t, d), []string{"gif"}) }, d)
	if strings.Contains(out, "01-intro.gif") || !strings.Contains(out, `href="13-banknote.gif"`) {
		t.Error("the gallery links to missing GIF files")
	}
}

func TestBanknoteThemes(t *testing.T) {
	d := testData(t, "en")
	for theme, want := range map[Theme]string{ThemeOriginal: "#D97757", ThemeBurnmint: "#4ADE80"} {
		d.Theme = theme
		cards := renderCards(t, d)
		for other, colors := range noteThemes {
			for _, c := range cards[12:] {
				if has := strings.Contains(string(c.SVG), ".accent { fill: "+colors.Accent); has != (other == theme) {
					t.Errorf("%s in theme %d: contains accent %s: %v", c.Name, theme, colors.Accent, has)
				}
			}
		}
		if !strings.Contains(string(cards[13].SVG), `fill="`+want+`"`) {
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
