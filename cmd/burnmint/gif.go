package main

import (
	"bytes"
	"cmp"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/png"
	"slices"
	"time"

	"github.com/dogukanoklu/burnmint/internal/render/web"
)

// Size and length of the GIF files. The delay between frames must be a multiple
// of 10 ms, so web.Loop has to be a multiple of gifFrames times that.
const (
	gifWidth  = 1000
	gifFrames = 50
)

func sheetDrawing(name string, s web.Sheet) drawing {
	rows := (s.Frames + s.Columns - 1) / s.Columns
	return drawing{name + "-frames.html", s.HTML, s.Columns * s.Width, rows * s.Height}
}

// toGIF cuts the drawn sheet into the frames of an endless animation. All
// frames share one palette, and each stores only the pixels that change.
func toGIF(data []byte, s web.Sheet) ([]byte, error) {
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode PNG: %w", err)
	}
	sheet := image.NewRGBA(decoded.Bounds())
	draw.Draw(sheet, sheet.Bounds(), decoded, decoded.Bounds().Min, draw.Src)
	palette, index := quantize(sheet)
	transparent := uint8(len(palette))
	palette = append(palette, color.RGBA{})

	size := image.Rect(0, 0, s.Width, s.Height)
	animation := gif.GIF{Config: image.Config{ColorModel: palette, Width: s.Width, Height: s.Height}}
	shown := make([]uint8, s.Width*s.Height) // colors on the screen
	for i := range s.Frames {
		frame := image.NewPaletted(size, palette)
		var changed image.Rectangle
		for y := range s.Height {
			offset := sheet.PixOffset(i%s.Columns*s.Width, i/s.Columns*s.Height+y)
			row := sheet.Pix[offset : offset+4*s.Width]
			for x := range s.Width {
				at := y*s.Width + x
				c := index[bucket(row[4*x], row[4*x+1], row[4*x+2])]
				if i > 0 && c == shown[at] {
					frame.Pix[at] = transparent
					continue
				}
				frame.Pix[at], shown[at] = c, c
				changed = changed.Union(image.Rect(x, y, x+1, y+1))
			}
		}
		if changed.Empty() {
			changed = image.Rect(0, 0, 1, 1) // a frame needs at least one pixel
		}
		animation.Image = append(animation.Image, frame.SubImage(changed).(*image.Paletted))
		animation.Delay = append(animation.Delay, int(web.Loop/time.Duration(s.Frames)/(10*time.Millisecond)))
		animation.Disposal = append(animation.Disposal, gif.DisposalNone)
	}
	var b bytes.Buffer
	if err := gif.EncodeAll(&b, &animation); err != nil {
		return nil, fmt.Errorf("encode GIF: %w", err)
	}
	return b.Bytes(), nil
}

// bucket groups similar colors by the upper five bits of each channel.
func bucket(r, g, b uint8) int { return int(r>>3)<<10 | int(g>>3)<<5 | int(b>>3) }

// quantize picks the most frequent colors of m, leaving room for a transparent
// one, and maps each bucket in use to the closest of them. This suits the flat
// colors of the cards.
func quantize(m *image.RGBA) (color.Palette, []uint8) {
	type group struct{ bucket, n, r, g, b int }
	groups := make([]group, 1<<15)
	for i := 0; i < len(m.Pix); i += 4 {
		r, g, b := m.Pix[i], m.Pix[i+1], m.Pix[i+2]
		t := &groups[bucket(r, g, b)]
		t.n++
		t.r += int(r)
		t.g += int(g)
		t.b += int(b)
	}
	for i := range groups {
		groups[i].bucket = i
	}
	groups = slices.DeleteFunc(groups, func(t group) bool { return t.n == 0 })
	slices.SortFunc(groups, func(a, b group) int { return cmp.Or(b.n-a.n, a.bucket-b.bucket) })

	var palette color.Palette
	index := make([]uint8, 1<<15)
	for i, t := range groups {
		c := color.RGBA{uint8(t.r / t.n), uint8(t.g / t.n), uint8(t.b / t.n), 255}
		if i < 255 {
			palette = append(palette, c)
			index[t.bucket] = uint8(i)
		} else {
			index[t.bucket] = uint8(palette.Index(c))
		}
	}
	return palette, index
}
