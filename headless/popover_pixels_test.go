//go:build darwin || windows || linux

package headless

import (
	"image/color"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestPopoverNoPaddingPreservesBorderAndCorners(t *testing.T) {
	if !rendererAvailable {
		t.Skip("requires native offscreen renderer")
	}
	theme := gfx.LightTheme()
	theme.Metrics.RadiusControl = 12
	theme.Border = gfx.RGB(0, 64, 255)
	fill := gfx.RGB(255, 0, 0)
	open := true
	page := ui.NewPage(ui.PageConfig{Theme: &theme, View: func() {
		ui.Column().Pad(60).Children(func() {
			anchor := ui.Button("More")
			ui.Popover(anchor, &open, ui.PopoverSpec{Width: 150, NoPadding: true, Instant: true}, func() {
				ui.Column().FillWidth().Height(50).Background(fill)
			})
		})
	}})
	component := func(canvas *gfx.Canvas, size gfx.Size) {
		popover := components.BeginPopover(canvas, theme, gfx.Rect{Width: size.Width, Height: size.Height},
			gfx.Rect{X: 100, Y: 80, Width: 80, Height: 32},
			components.PopoverOptions{
				Layer: 1, Headerless: true, NoPadding: true, Instant: true,
				BodyHeight: 50, ContentSize: gfx.Size{Width: 150},
			})
		layout := popover.Begin("", "")
		canvas.Fill(layout.Body, fill)
		popover.End()
	}
	for _, test := range []struct {
		name  string
		paint func(*gfx.Canvas, gfx.Size)
	}{{"component", component}, {"page", page.Paint}} {
		t.Run(test.name, func(t *testing.T) {
			var canvas gfx.Canvas
			session, err := Open(app.Config{
				Width: 340, Height: 270, ClearColor: app.Color{Alpha: 1},
				Paint: test.paint,
			}, &canvas, Options{Scale: 1})
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			var panel gfx.Rect
			for _, rectangle := range canvas.Rectangles() {
				if rectangle.Color == theme.Border && rectangle.Bounds.Width == 150 {
					panel = rectangle.Bounds
					break
				}
			}
			if panel.Width == 0 {
				t.Fatal("popover border is missing")
			}
			image, err := session.Image()
			if err != nil {
				t.Fatal(err)
			}
			x, y := int(panel.X), int(panel.Y)
			center := x + int(panel.Width/2)
			if got := image.RGBAAt(center, y); got != (color.RGBA{G: 64, B: 255, A: 255}) {
				t.Errorf("straight border pixel = %v, want blue", got)
			}
			if got := image.RGBAAt(center, y+1); got != (color.RGBA{R: 255, A: 255}) {
				t.Errorf("first interior pixel = %v, want body fill", got)
			}
			if got := image.RGBAAt(x+1, y+1); int(got.R)-int(got.G) > 16 {
				t.Errorf("body paint filled the rounded corner: %v", got)
			}
		})
	}
}
