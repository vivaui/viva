package app

import (
	"math"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

// windowBorderLayer sits above every application layer (including dialogs,
// tooltips and toasts) and just below windowControlsLayer (math.MaxUint16).
const windowBorderLayer = math.MaxUint16 - 1

func (painter *painter) windowMaximized() bool {
	return painter.maximized || (painter.controls != nil && painter.controls.maximized())
}

func (painter *painter) maximizeHandler(callback func(bool)) platform.MaximizeHandler {
	return func(maximized bool) {
		painter.maximized = maximized
		if callback != nil {
			callback(maximized)
		}
	}
}

// paintWindowBorder draws an opaque inner edge around a custom-titlebar window
// using canvas.BorderWidth(1). At 100%, 125% and 150% scaling it is one device
// pixel thick; at 200% it is one logical pixel (two device pixels).
func paintWindowBorder(canvas *gfx.Canvas, size gfx.Size, colorFn func() Color, maximized, fullscreen bool) {
	if canvas == nil || colorFn == nil || maximized || fullscreen || size.Width <= 0 || size.Height <= 0 {
		return
	}
	color := colorFn()
	if color.Alpha < 1 {
		return
	}
	width := canvas.BorderWidth(1)
	if width <= 0 {
		return
	}
	stroke := gfx.Color{
		Red:   float32(color.Red),
		Green: float32(color.Green),
		Blue:  float32(color.Blue),
		Alpha: 1,
	}
	canvas.PushLayer(windowBorderLayer)
	canvas.Fill(gfx.Rect{X: 0, Y: 0, Width: size.Width, Height: width}, stroke)
	if size.Height > width {
		canvas.Fill(gfx.Rect{X: 0, Y: size.Height - width, Width: size.Width, Height: width}, stroke)
	}
	if inner := size.Height - width*2; inner > 0 {
		canvas.Fill(gfx.Rect{X: 0, Y: width, Width: width, Height: inner}, stroke)
		if size.Width > width {
			canvas.Fill(gfx.Rect{X: size.Width - width, Y: width, Width: width, Height: inner}, stroke)
		}
	}
	canvas.PopLayer()
}
