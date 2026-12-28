package gfx_test

import (
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/framebuild"
	"github.com/vivaui/viva/internal/raster"
)

func TestFadingPanelCoversEachControlPixelOnce(t *testing.T) {
	testFadingPanel(t, 1)
	testFadingPanel(t, 1.5)
}

func testFadingPanel(t *testing.T, scale float32) {
	var c gfx.Canvas
	c.SetPixelScale(scale)
	px := func(x float32) int { return int(x*scale + 0.5) }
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
	pixels := raster.NewCanvas(px(100), px(60))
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
		renderer.Draw(pixels, raster.Params{Scale: scale}, frame.Rectangles, nil)
		check := func(x, y int, want [4]byte) {
			t.Helper()
			off := y*pixels.Stride + x*4
			if got := [4]byte(pixels.Pix[off:]); got != want {
				t.Errorf("scale %g, %dms at (%d,%d): BGRA %v, want %v", scale, at, x, y, got, want)
			}
		}
		halfWhite, halfBlue := [4]byte{128, 128, 128, 128}, [4]byte{128, 0, 0, 128}
		// At both scales the border is one device pixel wide.
		check(px(5), px(15), halfWhite)
		check(px(10), px(15), halfBlue)
		check(px(10)+1, px(15), halfWhite)
		check(px(50), px(15), halfWhite)
		check(px(50), px(42), halfBlue)
		check(px(10), px(32), halfWhite)
		// Neither control may leave a seam on its curved edges.
	seams:
		for y := px(6); y < px(54); y++ {
			for x := px(7); x < px(93); x++ {
				if a := pixels.Pix[y*pixels.Stride+x*4+3]; a != 128 {
					t.Errorf("scale %g, %dms: opacity seam at (%d,%d): alpha %d, want 128", scale, at, x, y, a)
					break seams
				}
			}
		}
	}
}
