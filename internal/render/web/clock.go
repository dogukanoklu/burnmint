package web

import (
	"cmp"
	"fmt"
	"math"
	"slices"
)

// Geometry of the clock on the persona card. Its shapes and labels use plain
// coordinates, because a clock must not be mirrored.
const (
	dialRadius   = 300
	clockY       = 860
	clockTop     = 536  // highest label position
	clockBottom  = 1180 // lowest label position
	labelSpacing = 87
	cardMargin   = 40
)

// clock marks when each topic was last active on a 12-hour dial.
type clock struct {
	CenterX float64
	// LabelsRight is set if no label is to the left of the dial.
	LabelsRight bool
	Wedge       string // path of the sector between the first and last mark
	Marks       []clockMark
}

type clockMark struct {
	Time, Name   string
	X, Y         float64 // on the dial
	Left         bool    // the label is to the left of the dial
	LabelX       float64
	LabelY       float64 // baseline of the time
	NameY        float64
	LineX, LineY float64 // end of the leader line
	Width        float64 // space available to the label

	angle float64 // clockwise from 12
}

// Class returns the anchor of the label. Text anchors follow the reading
// direction.
func (m clockMark) Class(rtl bool) string {
	if m.Left != rtl {
		return "end"
	}
	return ""
}

func newClock(d Data, topics []topic) clock {
	c := clock{CenterX: 480, LabelsRight: true}
	var angles []float64
	for _, t := range topics {
		at := t.LastActiveAt.In(d.Location)
		hours := float64(at.Hour()%12) + float64(at.Minute())/60
		m := clockMark{Time: d.Locale.Isolate(at.Format("15:04")), Name: t.Name, angle: hours / 12 * 2 * math.Pi}
		m.Left = m.angle > math.Pi
		if m.Left {
			c.CenterX, c.LabelsRight = cardWidth/2, false // make room on both sides
		}
		angles = append(angles, m.angle)
		c.Marks = append(c.Marks, m)
	}
	for i := range c.Marks {
		m := &c.Marks[i]
		m.X, m.Y = c.point(m.angle)
	}
	for _, left := range []bool{false, true} {
		c.placeLabels(left)
	}
	c.Wedge = c.sector(angles)
	return c
}

func (c *clock) point(angle float64) (x, y float64) {
	return round(c.CenterX + dialRadius*math.Sin(angle)), round(clockY - dialRadius*math.Cos(angle))
}

// placeLabels spreads the labels of one side so that they neither overlap each
// other nor the dial.
func (c *clock) placeLabels(left bool) {
	var marks []*clockMark
	for i := range c.Marks {
		if c.Marks[i].Left == left {
			marks = append(marks, &c.Marks[i])
		}
	}
	slices.SortStableFunc(marks, func(a, b *clockMark) int { return cmp.Compare(a.Y, b.Y) })
	for i, m := range marks {
		m.LabelY = max(clockTop, clockY+(m.Y-clockY)*1.18+8)
		if i > 0 {
			m.LabelY = max(m.LabelY, marks[i-1].LabelY+labelSpacing)
		}
	}
	limit := float64(clockBottom)
	for _, m := range slices.Backward(marks) {
		m.LabelY = round(min(m.LabelY, limit))
		limit = m.LabelY - labelSpacing
	}
	for _, m := range marks {
		const outerRadius = 334
		m.NameY = m.LabelY + 36
		// The label must clear the dial at the height closest to its center.
		top, bottom := m.LabelY-36, m.NameY+8
		distance := max(0, top-clockY, clockY-bottom)
		clearance := 0.0
		if distance < outerRadius {
			clearance = math.Sqrt(outerRadius*outerRadius - distance*distance)
		}
		offset := max(clearance+14, math.Abs(m.X-c.CenterX)+44)
		side := 1.0
		if left {
			side = -1
		}
		m.LabelX = round(c.CenterX + side*offset)
		m.LineX, m.LineY = m.LabelX-side*10, m.LabelY-14
		m.Width = cardWidth - cardMargin - (c.CenterX + offset)
	}
}

// sector returns the smallest sector of the dial that covers all angles.
func (c *clock) sector(angles []float64) string {
	slices.Sort(angles)
	n := len(angles)
	start, widest := 0, 0.0
	for i := range angles {
		gap := angles[i] - angles[(i+n-1)%n]
		if i == 0 {
			gap += 2 * math.Pi
		}
		if gap > widest {
			start, widest = i, gap
		}
	}
	span := 2*math.Pi - widest
	if span < 0.01 {
		return ""
	}
	x1, y1 := c.point(angles[start])
	x2, y2 := c.point(angles[(start+n-1)%n])
	large := 0
	if span > math.Pi {
		large = 1
	}
	return fmt.Sprintf("M%g %dL%g %gA%d %d 0 %d 1 %g %gZ",
		c.CenterX, clockY, x1, y1, dialRadius, dialRadius, large, x2, y2)
}

// timeline marks when each topic was last active on a straight axis.
type timeline struct {
	Start, End string // axis labels; empty if a topic label takes their place
	Marks      []timelineMark
}

type timelineMark struct {
	Time, Name string
	X, LabelX  float64
}

func newTimeline(d Data, topics []topic) timeline {
	const (
		left, width = 72, 936
		spacing     = 146 // between label centers
		edge        = left + 66
	)
	minutes := make([]float64, len(topics))
	end := 4 * 60.0
	for i, t := range topics {
		at := t.LastActiveAt.In(d.Location)
		minutes[i] = float64(at.Hour()*60 + at.Minute())
		if minutes[i] > end {
			end = 24 * 60
		}
	}
	tl := timeline{Start: d.Locale.Isolate("00:00"), End: d.Locale.Isolate("04:00")}
	if end > 4*60 {
		tl.End = d.Locale.Isolate("24:00")
	}
	for i, t := range topics {
		tl.Marks = append(tl.Marks, timelineMark{
			Time: d.Locale.Isolate(t.LastActiveAt.In(d.Location).Format("15:04")),
			Name: t.Name,
			X:    round(left + width*minutes[i]/end),
		})
	}
	slices.SortStableFunc(tl.Marks, func(a, b timelineMark) int { return cmp.Compare(a.X, b.X) })
	position := float64(edge)
	for i := range tl.Marks {
		position = max(position, tl.Marks[i].X)
		tl.Marks[i].LabelX = position
		position += spacing
	}
	limit := float64(cardWidth - edge)
	for i := range slices.Backward(tl.Marks) {
		tl.Marks[i].LabelX = min(tl.Marks[i].LabelX, limit)
		limit = tl.Marks[i].LabelX - spacing
	}
	if tl.Marks[0].LabelX < left+150 {
		tl.Start = ""
	}
	if tl.Marks[len(tl.Marks)-1].LabelX > left+width-150 {
		tl.End = ""
	}
	return tl
}

func round(v float64) float64 { return math.Round(v*10) / 10 }
