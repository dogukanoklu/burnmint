package web

import (
	"fmt"
	"html/template"
	"math"
	"strings"
	"unicode"

	"github.com/dogukanoklu/burnmint/assets/brand"
)

// Dimensions of the story cards and of the banknotes in pixels.
const (
	cardWidth, cardHeight = 1080, 1920
	noteWidth, noteHeight = 2000, 1000
)

const (
	storyCards  = 9  // cards that show a progress bar
	minFontSize = 12 // smallest size to which text shrinks
	paper, ink  = "#F3F4F6", "#0a0a0b"
)

// Text places a line of text and returns it as an SVG element. The horizontal
// position counts from the edge where reading starts. The text shrinks if it
// would exceed width.
func (c cardView) Text(x, y, size, width float64, class, text string) template.HTML {
	return template.HTML(fmt.Sprintf(`<text x="%g" y="%g" font-size="%g" class="%s">%s</text>`,
		c.X(x), y, fit(text, size, width, class), class, template.HTMLEscapeString(text)))
}

// Stretch places text like Text, but fills width by scaling the glyphs. It
// limits the distortion of very short and very long text.
func (c cardView) Stretch(x, y, size, width float64, class, text string) template.HTML {
	const widest, narrowest = 1.3, 0.62
	natural := textWidth(text, size, class)
	width = min(width, natural*widest)
	if shrink := width / (natural * narrowest); shrink < 1 {
		size *= shrink
	}
	return template.HTML(fmt.Sprintf(
		`<text x="%g" y="%g" font-size="%.1f" class="%s" textLength="%.1f" lengthAdjust="spacingAndGlyphs">%s</text>`,
		c.X(x), y, size, class, width, template.HTMLEscapeString(text)))
}

// X converts a distance from the reading edge to a coordinate.
func (c cardView) X(x float64) float64 {
	if c.Locale.RTL {
		return float64(c.Width) - x
	}
	return x
}

// At returns the position of item i in an evenly spaced list.
func (c cardView) At(start, step float64, i int) float64 { return start + step*float64(i) }

// Mirror returns the attribute that flips a group of shapes in right-to-left
// locales. Such groups must not contain text.
func (c cardView) Mirror() template.HTMLAttr {
	if c.Locale.RTL {
		return template.HTMLAttr(fmt.Sprintf(`transform="translate(%d 0) scale(-1 1)"`, c.Width))
	}
	return ""
}

type cardHeader struct {
	cardView
	Color, Class string
	Mark         template.HTML
	Bars         []float64 // opacities
	Position     string
}

// Header prepares the logo and the progress bar, or the period on cards that are
// not part of the story. The class is "paper" or "ink".
func (c cardView) Header(class string) cardHeader {
	h := cardHeader{cardView: c, Class: class, Color: ink}
	if class == "paper" {
		h.Color = paper
	}
	h.Mark = svg(strings.Replace(brand.MonoMark, paper, h.Color, 1))
	if c.Number > storyCards {
		h.Position = c.Period
		return h
	}
	for i := range storyCards {
		opacity := 0.25
		if i < c.Number {
			opacity = 1
		}
		h.Bars = append(h.Bars, opacity)
	}
	h.Position = c.Locale.Isolate(fmt.Sprintf("%d / %d", c.Number, storyCards))
	return h
}

// fit returns the largest font size up to size at which text fits into width.
func fit(text string, size, width float64, class string) float64 {
	if natural := textWidth(text, size, class); natural > width {
		size = max(minFontSize, math.Floor(size*width/natural))
	}
	return size
}

// textWidth estimates the width of text. The fonts of the cards vary by
// system, so it assumes the widest of the common fallbacks.
func textWidth(text string, size float64, class string) float64 {
	if strings.Contains(class, "mono") {
		return 0.61 * size * float64(visibleLength(text))
	}
	width := 0.0
	for _, r := range text {
		switch {
		case unicode.Is(unicode.Cf, r): // invisible direction marks
		case strings.ContainsRune("iıjlI.,:;'’!| ()", r):
			width += 0.36
		case strings.ContainsRune("frt/-·", r):
			width += 0.46
		case strings.ContainsRune("MWmw%@…≈", r):
			width += 0.97
		case unicode.IsUpper(r):
			width += 0.8
		case unicode.Is(unicode.Arabic, r):
			width += 0.55
		default:
			width += 0.67
		}
	}
	switch {
	case strings.Contains(class, "serif"):
		width *= 0.86
	case !strings.Contains(class, "black") && !strings.Contains(class, "extra"): // both fall back to Arial Black
		width *= 0.88
	}
	return width * size
}

func visibleLength(text string) int {
	n := 0
	for _, r := range text {
		if !unicode.Is(unicode.Cf, r) {
			n++
		}
	}
	return n
}

// awardColors holds the text classes of an award tile.
type awardColors struct{ Title, Value, Winner string }

// AwardColors matches text colors to the backgrounds of the award tiles.
func (cardView) AwardColors() []awardColors {
	return []awardColors{
		{"mint", "paper", "mint"},
		{"ink", "ink", "deep"},
		{"ink", "ink", "deep"},
		{"paper", "paper", "mint"},
	}
}

// TopicColors returns the fill of each topic in charts.
func (cardView) TopicColors() []string { return []string{"#4ADE80", "#FBBF24", "#2D4E2F", ink} }

// MarkColors returns the text class on top of each topic color.
func (cardView) MarkColors() []string { return []string{"ink", "ink", "paper", "paper"} }

// MeterColors returns the fill of each meter on the persona card.
func (cardView) MeterColors() []string { return []string{"#4ADE80", "#FBBF24", paper} }

// ShelfRows returns the top of the first bookshelf of each topic.
func (cardView) ShelfRows() []float64 { return []float64{680, 1062, 1300, 1538} }

// Rank returns the displayed rank of topic i.
func (c cardView) Rank(i int) string { return c.Locale.Number(int64(i + 1)) }

// Bar returns the length of a ranking bar for a share between 0 and 1.
func (cardView) Bar(fraction float64) float64 { return max(3, 872*fraction) }

// RingSize returns the font size of the text around a coin.
func (cardView) RingSize(ring string) float64 { return fit(ring, 44, 1975, "extra") }
