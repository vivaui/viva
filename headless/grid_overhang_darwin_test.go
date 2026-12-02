//go:build darwin && vivahead

package headless

import (
	"image"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

// A glyph wider than its cell, a color emoji here, reaches past the first and
// last column of a grid line. Without a canvas clip the line's picture has room
// for it on both sides; a clip that is the line itself still cuts it there.
func TestHeadlessGridLineShowsGlyphsOverhangingItsEnds(t *testing.T) {
	white := gfx.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}
	style := gfx.TextStyle{Size: 16, Color: white, Mono: true}
	const left, top, rowHeight = 40, 0, 24
	for _, test := range []struct {
		name    string
		clipped bool
	}{{"unclipped", false}, {"clipped to the line", true}} {
		t.Run(test.name, func(t *testing.T) {
			var cell float32
			session, err := Open(app.Config{
				Title: "overhang", Width: 160, Height: rowHeight, ClearColor: app.Color{Alpha: 1},
				Paint: func(canvas *gfx.Canvas, _ gfx.Size) {
					cell, _ = canvas.MonoCellSize(style.Size, style.MonoFace)
					bounds := gfx.Rect{X: left, Y: top, Width: cell, Height: rowHeight}
					if test.clipped {
						canvas.Clip(bounds)
						defer canvas.Unclip()
					}
					canvas.LabelRuns("\U0001F600", bounds, style, cell, []gfx.TextRun{{Bytes: 4, Cells: 1, Color: white}})
				},
			}, nil, Options{Scale: 1})
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			picture, err := session.Image()
			if err != nil {
				t.Fatal(err)
			}
			first, last := anyInkColumns(picture, top, top+rowHeight)
			if first < 0 {
				t.Fatal("the emoji left no ink")
			}
			spills := first < left || last >= left+int(cell)
			if spills == test.clipped {
				t.Errorf("clipped=%v: ink spans [%d, %d], the cell [%d, %d)", test.clipped, first, last, left, left+int(cell))
			}
		})
	}
}

func anyInkColumns(picture *image.RGBA, top, bottom int) (first, last int) {
	first, last = -1, -1
	for x := 0; x < picture.Bounds().Dx(); x++ {
		for y := top; y < bottom; y++ {
			if pixel := picture.RGBAAt(x, y); max(pixel.R, pixel.G, pixel.B) > 0x40 {
				if first < 0 {
					first = x
				}
				last = x
				break
			}
		}
	}
	return first, last
}
