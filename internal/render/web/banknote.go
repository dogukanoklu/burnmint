package web

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html/template"
	"slices"
	"strings"
	"time"

	"github.com/dogukanoklu/burnmint/internal/persona"
	"github.com/dogukanoklu/burnmint/internal/render/i18n"
)

// Loop is the time after which the animated cards repeat.
const Loop = 4 * time.Second

// Theme selects the colors of the banknotes.
type Theme int

// Themes of the banknotes. The first is the default.
const (
	ThemeOriginal Theme = iota
	ThemeBurnmint
)

var themeNames = []string{"original", "burnmint"}

// ParseTheme returns the theme called name.
func ParseTheme(name string) (Theme, error) {
	i := slices.Index(themeNames, strings.ToLower(name))
	if i < 0 {
		return 0, fmt.Errorf("must be %s", strings.Join(themeNames, " or "))
	}
	return Theme(i), nil
}

type noteColors struct {
	Base, Light, Ink, Muted string // Base is the paper of the front side
	Accent, Second, Third   string
	Label, Detail           string // small headings; eyes, beak, and feet
	Seal, SealMark          string
	StripText               string
	Foil                    [2]string // between two bands of Accent
}

var noteThemes = map[Theme]noteColors{
	ThemeOriginal: {
		Base: "#EAE6D8", Light: "#FAF9F5", Ink: "#141413", Muted: "#B0AEA5",
		Accent: "#D97757", Second: "#6A9BCC", Third: "#788C5D",
		Label: "#D97757", Detail: "#D97757", Seal: "#D97757", SealMark: "#FAF9F5",
		StripText: "#FAF9F5", Foil: [2]string{"#6A9BCC", "#788C5D"},
	},
	ThemeBurnmint: {
		Base: paper, Light: paper, Ink: ink, Muted: "#9CA3AF",
		Accent: "#4ADE80", Second: "#FBBF24", Third: "#2D4E2F",
		Label: "#2D4E2F", Detail: "#FBBF24", Seal: ink, SealMark: "#4ADE80",
		StripText: ink, Foil: [2]string{"#FBBF24", "#FBBF24"},
	},
}

// banknote holds the texts and shapes of the two sides of the banknote.
type banknote struct {
	Number, Unit      string // the total, such as "111.6" and "MILLION TOKENS"
	Remark, Signature string
	Strip, Ring       string // repeated texts
	Serial            string // times of last activity
	City              string
	Buildings         []building
	Skyline           string // path along the roofs
}

type building struct {
	X, Center, Top, Height, LabelY float64
	Windows                        int // height of the area with windows
	Color                          string
}

func (v *cardView) addNote(d Data, topics []topic) {
	l, t := v.Locale, v.T
	n := &v.Note
	v.Colors = noteThemes[d.Theme]
	var power int
	n.Number, power = l.Scaled(d.Summary.Usage.Total())
	n.Unit = []string{t.NoteOnes, t.NoteThousands, t.NoteMillions, t.NoteBillions}[power]
	n.Remark = t.NoteDay
	if slices.Contains(persona.Assign(d.Summary, d.Tools), persona.MidnightCompiler) {
		n.Remark = t.NoteNight
	}
	n.Signature = t.NoteDirector
	if v.Persona.Icon != "" {
		n.Signature = fmt.Sprintf(t.NoteDirectorFormat, v.Persona.Name)
	}

	// Both texts have wide spacing, which breaks joined scripts.
	cache, others := l.Upper(t.CacheWord), l.Upper(t.Others)
	if l.RTL {
		cache, others = strings.ToUpper(i18n.English.Text.Cards.CacheWord), strings.ToUpper(i18n.English.Text.Cards.Others)
	}
	n.Strip = strings.TrimSuffix(repeat(cache+" • ", 34), " • ")
	ring := ""
	var times []string
	for _, tp := range topics {
		name := strings.ToUpper(strings.Trim(tp.Name, "\u2066\u2069"))
		if tp.Name == t.Others {
			name = others
		}
		ring += name + " • "
		times = append(times, tp.LastActiveAt.In(d.Location).Format("1504"))
	}
	n.Ring = repeat(ring, 130)
	slices.Sort(times)
	n.Serial = "BM " + strings.Join(times, "·")

	const (
		width, pitch, ground, tallest = 300, 420, 820, 470
		windowMargin, windowPitch     = 26, 52
	)
	n.City = []string{t.CityOne, t.CityTwo, t.CityThree, t.CityFour}[len(topics)-1]
	highest := 0.0
	for _, tp := range v.Topics {
		highest = max(highest, tp.Fraction)
	}
	colors := []string{v.Colors.Accent, v.Colors.Second, v.Colors.Third, v.Colors.Light}
	first := 160 + float64(maxTopics-len(topics))*pitch/2
	for i, tp := range v.Topics {
		b := building{X: first + pitch*float64(i), Height: max(2, tallest*tp.Fraction/highest), Color: colors[i]}
		b.Center, b.Top = b.X+width/2, ground-b.Height
		b.LabelY = b.Top - 32
		b.Windows = max(0, int(b.Height-windowMargin)/windowPitch*windowPitch)
		if i == 0 {
			n.Skyline = fmt.Sprintf("M%g %.1f", b.Center, b.Top)
		} else {
			from := n.Buildings[i-1]
			n.Skyline += fmt.Sprintf("Q%g %.1f %g %.1f", (from.Center+b.Center)/2, from.Top+0.87*(b.Top-from.Top), b.Center, b.Top)
		}
		n.Buildings = append(n.Buildings, b)
	}
}

// repeat returns as many copies of s as fit into length characters, but at
// least one.
func repeat(s string, length int) string {
	return strings.Repeat(s, max(1, length/len([]rune(s))))
}

// Angles returns the multiples of step below a half turn. Ellipses at these
// angles look the same after a rotation by step.
func (cardView) Angles(step int) []int {
	var angles []int
	for a := 0; a < 180; a += step {
		angles = append(angles, a)
	}
	return angles
}

// Frame returns an animated card, stopped at the given time of its loop.
func (c Card) Frame(at time.Duration) []byte {
	stop := fmt.Sprintf("svg { --time: %.3fs; } * { animation-play-state: paused !important; }\n</style>", at.Seconds())
	document := bytes.Replace(c.SVG, []byte("</style>"), []byte(stop), 1)
	// The images must not depend on the settings of the computer.
	return bytes.Replace(document, []byte("(prefers-reduced-motion: reduce)"), []byte("not all"), 1)
}

// Sheet is a page that shows the frames of an animated card as a grid, in
// reading order.
type Sheet struct {
	Columns, Frames int
	Width, Height   int // of one frame
	HTML            []byte
}

// Sheet draws the loop of an animated card, scaled to width.
func (c Card) Sheet(width, frames int) (Sheet, error) {
	s := Sheet{Columns: 5, Frames: frames, Width: width, Height: width * c.Height / c.Width}
	view := struct {
		Sheet
		Images []template.URL
	}{Sheet: s}
	for i := range frames {
		frame := c.Frame(Loop * time.Duration(i) / time.Duration(frames))
		view.Images = append(view.Images, template.URL("data:image/svg+xml;base64,"+base64.StdEncoding.EncodeToString(frame)))
	}
	var b bytes.Buffer
	err := execute(&b, "sheet.html.tmpl", view)
	s.HTML = b.Bytes()
	return s, err
}
