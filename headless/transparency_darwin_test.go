//go:build darwin && vivahead && !ios

package headless

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

func TestScreenshotPreservesTransparencyAcrossFrames(t *testing.T) {
	for _, scale := range []float64{1, 2} {
		showInk := true
		var invalidator app.Invalidator
		session, err := Open(app.Config{
			Width: 80, Height: 60, WindowMode: app.WindowFrameless,
			Transparent: true, ClearColor: app.Color{},
			Invalidator: &invalidator,
			Paint: func(canvas *gfx.Canvas, size gfx.Size) {
				canvas.Fill(gfx.Rect{Width: 40, Height: 60}, gfx.Color{Alpha: 0.35})
				if showInk {
					canvas.Fill(gfx.Rect{X: 8, Y: 8, Width: 8, Height: 8}, gfx.RGB(255, 255, 255))
				}
			},
		}, nil, Options{Scale: scale})
		if err != nil {
			t.Fatal(err)
		}
		func() {
			defer session.Close()
			for _, ink := range []bool{true, false, true, false} {
				showInk = ink
				invalidator.Invalidate()
				picture, err := session.Image()
				if err != nil {
					t.Fatal(err)
				}
				pixel := picture.RGBAAt(int(12*scale), int(12*scale))
				if ink {
					if pixel.A != 255 || pixel.R != 255 {
						t.Fatalf("%gx: visible ink = %v", scale, pixel)
					}
				} else if pixel.A < 88 || pixel.A > 90 || pixel.R != 0 {
					t.Fatalf("%gx: removed ink = %v, want translucent black", scale, pixel)
				}
				if pixel := picture.RGBAAt(int(60*scale), int(30*scale)); pixel.A != 0 {
					t.Fatalf("%gx: clear pixel = %v, want zero alpha", scale, pixel)
				}
			}
		}()
	}
}
