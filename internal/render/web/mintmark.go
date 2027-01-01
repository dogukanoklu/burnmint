package web

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"fmt"
	"html/template"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/dogukanoklu/burnmint/assets/brand"
	"github.com/dogukanoklu/burnmint/internal/analytics"
	"github.com/dogukanoklu/burnmint/internal/persona"
	"github.com/dogukanoklu/burnmint/internal/render/i18n"
)

// Card is one rendered card of the mintmark set.
type Card struct {
	Name          string // file name without an extension
	Title         string
	Width, Height int
	Animated      bool
	SVG           []byte
}

// Image returns the card as a data URL.
func (c Card) Image() template.URL {
	return template.URL("data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(c.SVG))
}

// cardView is the input of the card templates. Its text is ready for display.
type cardView struct {
	Locale *i18n.Locale
	T      i18n.CardText
	Number int // position in the set, starting at 1
	Title  string

	Width, Height int

	Ring                          string // circular text of the coin
	Total, TurnAverage            string
	Sessions, SessionsLabel       string
	Turns, TurnsLabel             string
	Cost, Uncached, Saved, Rebate string
	ShortSaved, RebateLabel       string // "saved" or "surcharge"
	Discount                      string // share saved by the cache; empty if none
	ReceiptRemark, SavingsRate    string
	Estimate                      string // notes on the accuracy of costs
	Generated, Date               string

	Topics    []topicView
	Top       topicView
	SleeveTag string // name on the record sleeve
	Facts     []fact
	Remark    string
	Answer    string
	Awards    []award

	Persona cardPersona
	Clock   clock
	Meters  []meter

	Novels, SpineNote string
	Donut             []arc

	TurnsTitle, SummaryTitle, Activity, Leader, CostLabel, SavedLabel, Costliest string
	Timeline                                                                     timeline

	Period                   string // month or years, without the days
	ModelRing, TopModelTitle string
	TopModel                 modelView
	ModelFacts               []award
	Models                   []modelView
	ModelsRemark, CoinNote   string
	Mints                    []mintView // empty unless several tools were used
	MintsTitle, MintsRemark  string

	Note   banknote
	Colors noteColors
}

type topicView struct {
	Name, Letter                   string
	Tokens, Turns, Cost            string
	Share, ShareRounded, Breakdown string
	Column, Line                   int     // position in a grid of two columns
	Fraction                       float64 // share of all tokens
	Shelves                        []float64
	Novels                         string
	ThinBook                       bool
}

type fact struct{ Number, Label, Value string }

type award struct {
	Title, Value, Note, Winner string
	Column, Line               int
}

type cardPersona struct {
	Name, Description string
	Icon              template.HTML // empty without a badge
	Moon              bool          // show a moon instead of the icon
}

type meter struct {
	Label, Value, Note string
	Width              float64
}

type arc struct{ Length, Offset float64 }

// shareCard is the name of the card that sums up the others for sharing.
const shareCard = "09-share"

// MintmarkCards renders the set of shareable cards. The cards name projects by
// their folder, but never show paths.
func MintmarkCards(d Data) ([]Card, error) {
	view, err := newCardView(d)
	if err != nil {
		return nil, err
	}
	t := view.T
	var cards []Card
	type entry struct{ name, title string }
	list := []entry{
		{"01-intro", t.IntroTitle + " " + t.IntroAccent},
		{"02-total", t.TotalKicker},
		{"03-top-project", t.TopKicker},
		{"04-guess", t.GuessKicker},
		{"05-awards", t.AwardsTitle},
		{"06-persona", t.PersonaKicker},
		{"07-receipt", t.ReceiptTitle},
		{"08-library", t.LibraryKicker},
		{shareCard, t.ShareKicker},
		{"10-summary", view.SummaryTitle},
		{"11-top-model", view.TopModelTitle},
		{"12-models", t.ModelsTitle},
	}
	if len(view.Mints) > 0 {
		list = append(list, entry{"13-tools", view.MintsTitle})
	}
	list = append(list, entry{"14-banknote", t.NoteTitle}, entry{"15-banknote-back", view.Note.City})
	for i, c := range list {
		note := strings.Contains(c.name, "banknote")
		view.Number, view.Title = i+1, c.title
		view.Width, view.Height = cardWidth, cardHeight
		if note {
			view.Width, view.Height = noteWidth, noteHeight
		}
		var b bytes.Buffer
		if err := execute(&b, c.name+".svg.tmpl", view); err != nil {
			return nil, err
		}
		// Without the card about tools, the banknotes move up by one.
		name := fmt.Sprintf("%02d%s", view.Number, c.name[2:])
		cards = append(cards, Card{
			Name: name, Title: c.title, Width: view.Width, Height: view.Height, Animated: note, SVG: b.Bytes(),
		})
	}
	return cards, nil
}

// gallery is the input of the templates that browse the cards.
type gallery struct {
	Locale   *i18n.Locale
	T        i18n.CardText
	Title    string
	Period   string
	Wordmark template.HTML // only on a page of its own
	Note     string        // only in the report
	Cards    []galleryCard
}

// ShareIndex returns the index of the card made for sharing, which the report
// shows first.
func (g gallery) ShareIndex() int {
	return max(0, slices.IndexFunc(g.Cards, func(c galleryCard) bool { return c.Name == shareCard }))
}

// galleryCard is a card and the types of its files next to the page. Without
// files, the page offers to save the embedded card.
type galleryCard struct {
	Card
	Files []string
}

func (d Data) gallery(cards []Card, formats []string) gallery {
	g := gallery{
		Locale: d.Locale, T: d.Locale.Text.Cards, Title: d.title(), Period: d.period(),
	}
	for _, c := range cards {
		var files []string
		for _, f := range formats {
			if f != "gif" || c.Animated {
				files = append(files, f)
			}
		}
		g.Cards = append(g.Cards, galleryCard{c, files})
	}
	return g
}

// MintmarkIndex writes a page to browse the cards. Formats lists the file types
// of the cards that exist next to the page and can be opened from it. GIF
// files exist only for animated cards.
func MintmarkIndex(w io.Writer, d Data, cards []Card, formats []string) error {
	style, err := assets("base.css", "gallery.css")
	if err != nil {
		return err
	}
	script, err := assets("gallery.js")
	if err != nil {
		return err
	}
	g := d.gallery(cards, formats)
	g.Wordmark = svg(brand.AnimatedWordmark)
	return execute(w, "mintmark.html.tmpl", struct {
		gallery
		Favicon template.URL
		Style   template.CSS
		Script  template.JS
	}{g, favicon(), template.CSS(style), template.JS(script)})
}

func newCardView(d Data) (cardView, error) {
	l, text, t, sum := d.Locale, d.Locale.Text, d.Locale.Text.Cards, d.Summary
	topics := d.topics()
	total := sum.Usage.Total()
	hit := analytics.CacheHitPercent(sum.Usage)
	uncached := sum.Cost
	uncached.Cost += uncached.CacheSaved

	v := cardView{
		Locale:        l,
		T:             t,
		Ring:          d.ring("MINTMARK"),
		Total:         l.Headline(total),
		TurnAverage:   l.Isolate("≈" + approximate(l, total/int64(max(1, sum.Turns)))),
		Sessions:      l.Number(int64(sum.Sessions)),
		SessionsLabel: noun(sum.Sessions, text.Session),
		Turns:         l.Number(int64(sum.Turns)),
		TurnsLabel:    noun(sum.Turns, text.Turn),
		Cost:          l.Cost(sum.Cost),
		Uncached:      l.Cost(uncached),
		ShortSaved:    t.Saved,
		RebateLabel:   t.CacheDiscount,
		Estimate:      text.EstimateNote,
		Generated:     l.Time(d.Generated.In(d.Location)),
		Date:          l.Date(d.Generated.In(d.Location)),
		TurnsTitle:    capitalize(l, noun(sum.Turns, text.Turn)),
		SummaryTitle:  fmt.Sprintf(t.SummaryTitleFormat, l.Isolate(capitalize(l, d.source()))),
		Leader:        fmt.Sprintf(t.LeaderFormat, topics[0].Name),
		CostLabel:     t.TotalCost,
	}
	// Caching that cost more than it saved is a surcharge, shown as a positive
	// amount.
	saving, label := sum.Cost, text.CacheSaved
	rebate := sum.Cost
	rebate.CacheSaved = -rebate.CacheSaved
	if saving.CacheSaved < 0 {
		saving, label = rebate, text.CacheSurcharge
		v.ShortSaved, v.RebateLabel = t.Surcharge, t.CacheSurcharge
	}
	v.Saved, v.SavedLabel, v.Rebate = l.Saved(saving), capitalize(l, label), l.Saved(rebate)
	if sum.Cost.Partial() {
		v.Estimate += " " + text.PartialNote
	}
	v.Activity = l.Count(sum.Sessions, text.Session) + comma(l) + l.Count(sum.Turns, text.Turn)
	if sum.Cost.Cost > 0 && sum.Cost.CacheSaved > 0 {
		v.Discount = l.WholePercent(sum.Cost.CacheSaved / uncached.Cost * 100)
		v.ReceiptRemark = fmt.Sprintf(t.ReceiptRemarkFormat, l.Decimal(uncached.Cost/sum.Cost.Cost, 1))
		v.SavingsRate = fmt.Sprintf(t.SavingsRateFormat, l.Decimal(sum.Cost.CacheSaved/sum.Cost.Cost, 1))
	}

	v.addTopics(topics, total)
	v.addFacts(d, topics, total)
	v.addAwards(topics)
	v.addNovels(topics, total)
	v.Donut = donut(topics, total)
	if err := v.addPersona(d); err != nil {
		return cardView{}, err
	}
	v.Clock = newClock(d, topics)
	v.Timeline = newTimeline(d, topics)
	v.addMeters(d, topics[0], hit)
	v.addNote(d, topics)
	v.Period = d.span(l.Month)
	v.addTopModel(d)
	v.addModels(d)
	v.addMints(d)
	return v, nil
}

func (v *cardView) addTopics(topics []topic, total int64) {
	l, text := v.Locale, v.Locale.Text
	for i, t := range topics {
		share := float64(t.Usage.Total()) / float64(total)
		v.Topics = append(v.Topics, topicView{
			Name:         t.Name,
			Letter:       string(rune('A' + i)),
			Tokens:       l.Short(t.Usage.Total()),
			Turns:        l.Number(int64(t.Turns)),
			Cost:         l.Cost(t.Cost),
			Share:        l.Percent(share * 100),
			ShareRounded: l.WholePercent(share * 100),
			Breakdown:    l.Short(t.Usage.Total()) + " " + text.Tokens + " · " + l.Count(t.Turns, text.Turn),
			Column:       i % 2,
			Line:         i / 2,
			Fraction:     share,
		})
	}
	v.Top = v.Topics[0]
	v.SleeveTag = strings.ToUpper(v.Top.Name)
	costliest := best(topics, func(t topic) float64 { return t.Cost.Cost })
	if topics[costliest].Cost.Cost > 0 {
		v.Costliest = fmt.Sprintf(v.T.CostliestFormat, topics[costliest].Name+": "+v.Topics[costliest].Cost)
	}
}

func (v *cardView) addFacts(d Data, topics []topic, total int64) {
	l, t := v.Locale, v.T
	for i, f := range []fact{
		{Label: t.FactTokens, Value: v.Top.Tokens},
		{Label: t.FactShare, Value: v.Top.Share},
		{Label: t.FactTurns, Value: v.Top.Turns},
		{Label: t.FactCost, Value: v.Top.Cost},
		{Label: t.FactCache, Value: l.Percent(analytics.CacheHitPercent(topics[0].Usage))},
	} {
		f.Number = fmt.Sprintf("%02d", i+1)
		v.Facts = append(v.Facts, f)
	}
	top := topics[0].Usage.Total()
	rest := total - top
	switch {
	case len(topics) == 1:
		v.Remark = t.RemarkOnly
	case top*2 >= rest*3: // at least 1.5 times
		v.Remark = fmt.Sprintf(t.RemarkMultipleFormat, l.Decimal(float64(top)/float64(rest), 1))
	default:
		v.Remark = fmt.Sprintf(t.RemarkShareFormat, l.Percent(float64(rest)/float64(d.Summary.Usage.Total())*100))
	}
}

func (v *cardView) addAwards(topics []topic) {
	l, t := v.Locale, v.T
	luxury := best(topics, func(t topic) float64 { return t.CostliestTurn.Cost })
	marathon := best(topics, func(t topic) float64 { return float64(t.LongestSession) })
	memory := best(topics, func(t topic) float64 { return analytics.CacheHitPercent(t.Usage) })
	guest := best(topics, func(t topic) float64 { return -float64(t.Turns) })

	price := l.Isolate("n/a")
	if cost := topics[luxury].CostliestTurn.Cost; cost > 0 {
		price = l.Dollars(cost)
	}
	v.Answer = fmt.Sprintf(t.AnswerFormat, l.Isolate(v.Topics[luxury].Letter)+comma(l)+topics[luxury].Name)
	v.Awards = []award{
		{t.Luxury, price, t.LuxuryNote, topics[luxury].Name, 0, 0},
		{t.Marathon, l.Number(int64(topics[marathon].LongestSession)), t.MarathonNote, topics[marathon].Name, 1, 0},
		{t.Memory, l.WholePercent(analytics.CacheHitPercent(topics[memory].Usage)), t.MemoryNote, topics[memory].Name, 0, 1},
		{t.Guest, l.Number(int64(topics[guest].Turns)), t.GuestNote, topics[guest].Name, 1, 1},
	}
}

func (v *cardView) addPersona(d Data) error {
	badges := persona.Assign(d.Summary, d.Tools)
	if len(badges) == 0 {
		v.Persona = cardPersona{Name: v.T.PersonaNone, Description: v.Locale.Text.NoBadges}
		return nil
	}
	b, err := d.badge(badges[0])
	if err != nil {
		return err
	}
	v.Persona = cardPersona{Name: b.Name, Description: b.Description, Icon: b.Icon, Moon: badges[0] == persona.MidnightCompiler}
	return nil
}

func (v *cardView) addMeters(d Data, top topic, hit float64) {
	const width = 936
	l, t := v.Locale, v.T
	projects := analytics.Projects(d.Sessions, analytics.SortDate)
	night := 0
	for _, p := range projects {
		if p.LastActiveAt.In(d.Location).Hour() < 5 {
			night++
		}
	}
	v.Meters = []meter{
		{t.NightShift, l.Isolate(fmt.Sprintf("%d / %d", night, len(projects))), t.NightNote,
			width * float64(night) / float64(len(projects))},
		{t.Loyalty, v.Top.ShareRounded, fmt.Sprintf(t.LoyaltyNoteFormat, top.Name), width * v.Top.Fraction},
		{t.MemoryPower, l.WholePercent(hit), t.MemoryPowerNote, width * hit / 100},
	}
}

// Dimensions of the bookshelves.
const (
	booksPerShelf = 27
	bookPitch     = 34
	bookWidth     = 30
	thinBook      = 5
)

// addNovels converts tokens to novels. The largest topic may fill two shelves,
// all others one, and every book stands for the same number of novels.
func (v *cardView) addNovels(topics []topic, total int64) {
	l := v.Locale
	novels := func(tokens int64) float64 { return float64(tokens) * 0.75 / 100_000 }
	format := func(n float64) string {
		switch {
		case n >= 1:
			return l.Isolate("≈ " + l.Number(int64(math.Round(n))))
		case n >= 0.1:
			return l.Isolate("≈ " + l.Decimal(n, 1))
		default:
			return l.Isolate("< " + l.Decimal(0.1, 1))
		}
	}
	scale := 1.0
	for i, t := range topics {
		capacity := float64(booksPerShelf)
		if i == 0 {
			capacity *= 2
		}
		// A fraction of a book too many is rounded away below.
		scale = max(scale, math.Ceil(novels(t.Usage.Total())/capacity-0.05))
	}
	v.Novels = format(novels(total))
	// Group separators would run into the line below the large number.
	if n := int64(math.Round(novels(total))); n >= 10_000 {
		v.Novels = l.Isolate("≈ " + approximate(l, n))
	} else if n >= 1000 {
		v.Novels = l.Isolate("≈ " + strconv.FormatInt(n, 10))
	}
	v.SpineNote = fmt.Sprintf(v.T.SpineFormat, l.Number(int64(scale)))
	for i, t := range topics {
		n := novels(t.Usage.Total())
		row := &v.Topics[i]
		row.Novels = format(n)
		books := int(math.Round(n / scale))
		if books == 0 {
			row.ThinBook = true
			row.Shelves = []float64{thinBook}
			continue
		}
		limit := 1
		if i == 0 {
			limit = 2
		}
		for range limit {
			shelf := min(books, booksPerShelf)
			if shelf <= 0 {
				break
			}
			row.Shelves = append(row.Shelves, float64(shelf*bookPitch-(bookPitch-bookWidth)))
			books -= shelf
		}
	}
}

// donut returns the ring segments of the topics.
func donut(topics []topic, total int64) []arc {
	const (
		circumference = 2 * math.Pi * 150
		gap           = 4
	)
	if len(topics) == 1 {
		return []arc{{Length: circumference}}
	}
	var arcs []arc
	offset := 0.0
	for _, t := range topics {
		length := circumference * float64(t.Usage.Total()) / float64(total)
		arcs = append(arcs, arc{Length: max(1.8, length-gap), Offset: -offset})
		offset += length
	}
	return arcs
}

// ring returns the text around a coin with the given name. Letters on a curve
// are placed one by one, which breaks joined scripts, so the name must be Latin
// and Sorani writes the month as a number.
func (d Data) ring(name string) string {
	l := d.Locale
	month := func(t time.Time) string { return l.Upper(l.Month(t)) }
	if l.RTL {
		month = func(t time.Time) string { return t.Format("2006-01") }
	}
	return "BURNMINT ✦ " + name + " ✦ " + d.span(month) + " ✦"
}

// span names the month or the years of the period.
func (d Data) span(month func(time.Time) string) string {
	days := d.Summary.Days
	first, err := time.Parse(time.DateOnly, days[0].Date)
	last, err2 := time.Parse(time.DateOnly, days[len(days)-1].Date)
	if cmp.Or(err, err2) != nil {
		return ""
	}
	switch {
	case first.Year() != last.Year():
		return first.Format("2006") + "–" + last.Format("2006")
	case first.Month() != last.Month():
		return last.Format("2006")
	default:
		return month(last)
	}
}

// best returns the index of the first topic with the highest score.
func best(topics []topic, score func(topic) float64) int {
	winner := 0
	for i, t := range topics {
		if score(t) > score(topics[winner]) {
			winner = i
		}
	}
	return winner
}

// comma returns the separator of items in a sentence.
func comma(l *i18n.Locale) string {
	if l.RTL {
		return "، "
	}
	return ", "
}

func noun(n int, noun i18n.Noun) string {
	if n == 1 {
		return noun.One
	}
	return noun.Other
}

// approximate abbreviates n to three significant digits.
func approximate(l *i18n.Locale, n int64) string {
	unit := int64(1)
	for n/unit >= 1000 {
		unit *= 10
	}
	return l.Tick((n + unit/2) / unit * unit)
}

func capitalize(l *i18n.Locale, s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if !unicode.IsLower(r) {
		return s
	}
	return l.Upper(s[:size]) + s[size:]
}
