//go:build darwin && vivahead && !ios

package headless

import (
	"slices"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

func TestScreenshotChangesClearWhenWindowTransparencyChanges(t *testing.T) {
	var active bool
	var changes []bool
	var invalidator app.Invalidator
	session, err := Open(app.Config{
		Width: 80, Height: 60, WindowMode: app.WindowCustomTitlebar,
		ClearColor: app.Color{Blue: 0.25, Alpha: 1}, Invalidator: &invalidator,
		WindowTransparency:  func() bool { return active },
		OnTransparentChange: func(active bool) { changes = append(changes, active) },
		Paint: func(canvas *gfx.Canvas, _ gfx.Size) {
			canvas.Fill(gfx.Rect{X: 10, Y: 40, Width: 10, Height: 10}, gfx.RGB(255, 255, 255))
		},
	}, nil, Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	for _, transparent := range []bool{false, true, true, false} {
		active = transparent
		invalidator.Invalidate()
		picture, err := session.Image()
		if err != nil {
			t.Fatal(err)
		}
		want := uint8(255)
		if transparent {
			want = 0
		}
		if pixel := picture.RGBAAt(60, 40); pixel.A != want {
			t.Fatalf("transparent requested = %v: clear pixel = %v, want alpha %d", transparent, pixel, want)
		}
		if pixel := picture.RGBAAt(12, 42); pixel.A != 255 || pixel.R != 255 {
			t.Fatalf("application paint changed with composition: %v", pixel)
		}
	}
	if !slices.Equal(changes, []bool{false, true, false}) {
		t.Fatalf("composition notifications = %v", changes)
	}
}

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
