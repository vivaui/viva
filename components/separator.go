package components

import "github.com/vivaui/viva/gfx"

// SeparatorOrientation selects the explicit official separator direction.
type SeparatorOrientation uint8

const (
	SeparatorHorizontal SeparatorOrientation = iota
	SeparatorVertical
)

// PaintSeparator paints one one-pixel divider centered in the supplied layout
// bounds. The bounds may therefore retain a larger hit-free layout gap.
func PaintSeparator(canvas *gfx.Canvas, theme gfx.Theme, bounds gfx.Rect, orientation SeparatorOrientation) {
	if canvas == nil || bounds.Width <= 0 || bounds.Height <= 0 {
		return
	}
	canvas.Container(bounds, gfx.RoleSeparator, "")
	line := canvas.BorderWidth(1)
	if orientation == SeparatorVertical {
		x := bounds.X + max(bounds.Width-line, 0)/2
		canvas.Fill(gfx.Rect{X: x, Y: bounds.Y, Width: line, Height: bounds.Height}, theme.Border)
		return
	}
	y := bounds.Y + max(bounds.Height-line, 0)/2
	canvas.Fill(gfx.Rect{X: bounds.X, Y: y, Width: bounds.Width, Height: line}, theme.Border)
}
