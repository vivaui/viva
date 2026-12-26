package gfx_test

import (
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/framebuild"
	"github.com/vivaui/viva/internal/raster"
)

func TestFadingPanelCoversEachControlPixelOnce(t *testing.T) {
	var c gfx.Canvas
	var now time.Duration
	c.SetClock(func() time.Duration { return now })
	white, blue := gfx.RGB(255, 255, 255), gfx.RGB(0, 0, 255)
	fade := gfx.Presence{Motion: gfx.Motion{Duration: 100 * time.Millisecond, Easing: gfx.EaseLinear}, Fade: true}
	draw := func(at int, open bool) {
		now = time.Duration(at) * time.Millisecond
		c.Reset()
		c.BeginFrame()
		if open {
			c.BeginPresence(gfx.Item(1), 0, fade, gfx.Point{})
			c.RoundedBorder(gfx.Rect{Width: 100, Height: 60}, 6, 1, blue, white)
			c.RoundedBorder(gfx.Rect{X: 10, Y: 8, Width: 80, Height: 18}, 4, 1, blue, white)
			// The centre of an odd-sized control lands on a pixel sample.
			c.Rounded(gfx.Rect{X: 10, Y: 32, Width: 79, Height: 17}, 5, blue)
			c.EndPresence()
		}
		c.EndFrame()
	}
	draw(0, true)
	var renderer raster.Rasterizer
	pixels := raster.NewCanvas(100, 60)
	for _, at := range []int{50, 150} {
		if at > 100 {
			draw(100, true)
			draw(100, false)
		}
		draw(at, at < 100)
		frame, err := framebuild.New(&c).Build()
		if err != nil {
			t.Fatal(err)
		}
		renderer.Draw(pixels, raster.Params{}, frame.Rectangles, nil)
		// The field and panel share a colour. A differently coloured control
		// replaces the panel just as completely, including along its curved edge.
		for _, p := range []struct {
			x, y int
			red  byte
		}{{5, 15, 128}, {50, 15, 128}, {50, 42, 0}, {10, 32, 128}} {
			off := p.y*pixels.Stride + p.x*4
			if r, a := pixels.Pix[off+2], pixels.Pix[off+3]; r != p.red || a != 128 {
				t.Errorf("%dms at (%d,%d): red %d, alpha %d, want red %d, alpha 128", at, p.x, p.y, r, a, p.red)
			}
		}
		for y := 30; y < 54; y++ {
			for x := 7; x < 93; x++ {
				if a := pixels.Pix[y*pixels.Stride+x*4+3]; a != 128 {
					t.Fatalf("%dms: opacity seam at (%d,%d): alpha %d, want 128", at, x, y, a)
				}
			}
		}
	}
}
