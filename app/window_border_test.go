package app

import (
	"math"
	"testing"

	"github.com/vivaui/viva/gfx"
)

func borderRects(canvas *gfx.Canvas) []gfx.Rectangle {
	var out []gfx.Rectangle
	for _, rect := range canvas.Rectangles() {
		if rect.Layer == windowBorderLayer {
			out = append(out, rect)
		}
	}
	return out
}

func TestPaintWindowBorderScales(t *testing.T) {
	stroke := Color{Red: 0.8, Green: 0.8, Blue: 0.82, Alpha: 1}
	size := gfx.Size{Width: 1000, Height: 700}

	tests := []struct {
		name            string
		scale           float32
		wantDeviceWidth float32
	}{
		{name: "100%", scale: 1.0, wantDeviceWidth: 1},
		{name: "125%", scale: 1.25, wantDeviceWidth: 1},
		{name: "150%", scale: 1.5, wantDeviceWidth: 1},
		{name: "200%", scale: 2.0, wantDeviceWidth: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var canvas gfx.Canvas
			canvas.SetPixelScale(tt.scale)
			paintWindowBorder(&canvas, size, func() Color { return stroke }, false, false)

			rects := borderRects(&canvas)
			if len(rects) != 4 {
				t.Fatalf("got %d border rects, want 4", len(rects))
			}
			wantWidth := tt.wantDeviceWidth / tt.scale
			wantColor := gfx.Color{Red: float32(stroke.Red), Green: float32(stroke.Green), Blue: float32(stroke.Blue), Alpha: 1}
			for i, r := range rects {
				if r.Color != wantColor {
					t.Fatalf("rect[%d].Color = %+v, want %+v", i, r.Color, wantColor)
				}
			}
			if got := rects[0].Bounds; got.X != 0 || got.Y != 0 || got.Width != size.Width || math.Abs(float64(got.Height-wantWidth)) > 1e-3 {
				t.Fatalf("top edge = %+v, want x=0 y=0 w=%v h=%v", got, size.Width, wantWidth)
			}
			if got := rects[1].Bounds; got.X != 0 || math.Abs(float64(got.Y-(size.Height-wantWidth))) > 1e-3 || got.Width != size.Width || math.Abs(float64(got.Height-wantWidth)) > 1e-3 {
				t.Fatalf("bottom edge = %+v, want x=0 y=%v w=%v h=%v", got, size.Height-wantWidth, size.Width, wantWidth)
			}
			if got := rects[2].Bounds; got.X != 0 || math.Abs(float64(got.Y-wantWidth)) > 1e-3 || math.Abs(float64(got.Width-wantWidth)) > 1e-3 || math.Abs(float64(got.Height-(size.Height-wantWidth*2))) > 1e-3 {
				t.Fatalf("left edge = %+v, want x=0 y=%v w=%v h=%v", got, wantWidth, wantWidth, size.Height-wantWidth*2)
			}
			if got := rects[3].Bounds; math.Abs(float64(got.X-(size.Width-wantWidth))) > 1e-3 || math.Abs(float64(got.Y-wantWidth)) > 1e-3 || math.Abs(float64(got.Width-wantWidth)) > 1e-3 || math.Abs(float64(got.Height-(size.Height-wantWidth*2))) > 1e-3 {
				t.Fatalf("right edge = %+v, want x=%v y=%v w=%v h=%v", got, size.Width-wantWidth, wantWidth, wantWidth, size.Height-wantWidth*2)
			}
		})
	}
}

func TestPaintWindowBorderVisibility(t *testing.T) {
	size := gfx.Size{Width: 800, Height: 600}
	opaque := Color{Red: 0.8, Green: 0.8, Blue: 0.82, Alpha: 1}
	tests := []struct {
		name       string
		colorFn    func() Color
		maximized  bool
		fullscreen bool
	}{
		{name: "nil callback", colorFn: nil},
		{name: "transparent", colorFn: func() Color { return Color{Red: 1, Alpha: 0} }},
		{name: "translucent", colorFn: func() Color { return Color{Red: 1, Alpha: 0.5} }},
		{name: "maximized", colorFn: func() Color { return opaque }, maximized: true},
		{name: "fullscreen", colorFn: func() Color { return opaque }, fullscreen: true},
		{name: "maximized and fullscreen", colorFn: func() Color { return opaque }, maximized: true, fullscreen: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var canvas gfx.Canvas
			paintWindowBorder(&canvas, size, tt.colorFn, tt.maximized, tt.fullscreen)
			if got := len(borderRects(&canvas)); got != 0 {
				t.Fatalf("got %d border rects, want 0", got)
			}
		})
	}
}

func TestPaintWindowBorderFollowsThemeCallback(t *testing.T) {
	current := Color{Red: 0.8, Green: 0.8, Blue: 0.82, Alpha: 1}
	colorFn := func() Color { return current }
	size := gfx.Size{Width: 800, Height: 600}

	var lightCanvas gfx.Canvas
	paintWindowBorder(&lightCanvas, size, colorFn, false, false)
	lightRects := borderRects(&lightCanvas)
	if len(lightRects) != 4 || lightRects[0].Color.Red != float32(current.Red) {
		t.Fatalf("light border = %+v", lightRects)
	}

	current = Color{Red: 0.26, Green: 0.30, Blue: 0.37, Alpha: 1}
	var darkCanvas gfx.Canvas
	paintWindowBorder(&darkCanvas, size, colorFn, false, false)
	darkRects := borderRects(&darkCanvas)
	if len(darkRects) != 4 || darkRects[0].Color.Red != float32(current.Red) {
		t.Fatalf("dark border = %+v", darkRects)
	}
}

func TestPainterMaximizeHandlerTracksStateAndChains(t *testing.T) {
	var seen []bool
	var p painter
	handler := p.maximizeHandler(func(m bool) { seen = append(seen, m) })
	handler(true)
	if !p.maximized {
		t.Fatal("painter.maximized = false, want true")
	}
	handler(false)
	if p.maximized {
		t.Fatal("painter.maximized = true, want false")
	}
	if len(seen) != 2 || !seen[0] || seen[1] {
		t.Fatalf("chained calls = %v, want [true false]", seen)
	}
}
