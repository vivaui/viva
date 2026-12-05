package ui

import (
	"math"
	"time"

	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/gfx"
)

// The measures of an AccordionPanel, from the panel design it follows: a 24 unit title
// line with 8 above and below, the caret 14 across and 5 from the title, 13 from the
// edge, and the content inset by the width of the caret and its gap.
const (
	panelPadX       = 13
	panelPadY       = 8
	panelCaret      = 14
	panelCaretGap   = 5
	panelCaretTurn  = 90 // degrees the caret turns from closed to open
	panelContentPad = panelPadX + panelCaret + 2 + panelCaretGap
)

// panelMotion is how long a panel takes to open, close and turn its caret.
var panelMotion = gfx.Motion{Duration: 200 * time.Millisecond, Easing: gfx.EaseDecelerate}

// panelHeaderHeight is the height of one header: the title line, the padding around
// it, and the hairline under an open one.
func panelHeaderHeight(theme base.Theme) float32 {
	return max(theme.Metrics.FontSizeM+10, 24) + 2*panelPadY + 1
}

// accordionPanel declares an Accordion in the AccordionPanel look.
func accordionPanel(c C, state *AccordionState, items []AccordionItem) Box {
	theme := *c.Theme()
	root := base.Column(c).FillWidth().Clip()
	if !state.Borderless {
		// The border goes over the rows: a clip is a rectangle, so the square corners of the
		// first and last row would otherwise cover the rounded border at the corners.
		root = root.Radius(theme.Metrics.RadiusControl).DrawOver(paintPanelBorder)
	}
	root.Children(func() {
		for i := range items {
			if i > 0 {
				base.Divider(c)
			}
			index := i
			item := items[index]
			base.Column(c).FillWidth().Children(func() {
				disabled := state.Disabled || item.Disabled
				header := panelHeader(c, theme, &state.Open[index], item, disabled, state.IconRight)
				if header.Clicked() && !state.Multiple {
					for j := range state.Open {
						if j != index {
							state.Open[j] = false
						}
					}
				}
				// Read after the click, so a row opened by it starts moving in this paint.
				progress := panelProgress(c, header, state.Open[index])
				if (state.Open[index] || progress > 0) && item.Content != nil {
					base.Column(c).FillWidth().Reveal(progress).Background(theme.Muted).Children(func() {
						base.Column(c).FillWidth().PadY(panelPadY).PadLeft(panelContentPad).PadRight(panelPadX).Children(item.Content)
					})
				}
			})
		}
	})
	return root
}

// paintPanelBorder draws the panel's outer border over its rows.
func paintPanelBorder(d *DrawContext) {
	d.Canvas.RoundedOutline(d.Rect, d.Theme.Metrics.RadiusControl, 1, d.Fade(d.Theme.Border))
}

// panelProgress is how far a panel's header has opened, 0 closed to 1 open, which the
// content and the caret share: the animated value kept for the header.
func panelProgress(c C, header Box, open bool) float32 {
	target := float32(0)
	if open {
		target = 1
	}
	return c.Canvas().Animate(header.N().ID, 0, target, panelMotion)
}

// panelHeader declares one header of an AccordionPanel.
func panelHeader(c C, theme base.Theme, open *bool, item AccordionItem, disabled, iconRight bool) Box {
	foreground := theme.Foreground
	if disabled {
		foreground.Alpha *= 0.35
	}
	header := base.DisclosureBase(c, open, item.Title).
		FillWidth().
		Height(panelHeaderHeight(theme)).
		Background(theme.Card).
		Disabled(disabled)
	weight := float32(gfx.WeightRegular)
	if *open {
		weight = gfx.WeightMedium
	}
	left, right := float32(panelPadX), float32(panelPadX)
	if !item.NoIcon {
		if iconRight {
			right += panelCaret + panelCaretGap
		} else {
			left += panelCaret + panelCaretGap
		}
	}
	header.PadLeft(left).PadRight(right).Items(Center).Children(func() {
		base.Text(c, item.Title).FontSize(theme.Metrics.FontSizeM).Weight(weight).Color(foreground)
		base.Spacer(c)
		if item.Extra != "" {
			base.Text(c, item.Extra).FontSize(theme.Metrics.FontSizeM).Color(foreground)
		}
	})
	// A Draw callback that closes over nothing allocates nothing: one per placement of the caret.
	switch {
	case item.NoIcon:
		header.Draw(paintPanelHeaderBare)
	case iconRight:
		header.Draw(paintPanelHeaderIconRight)
	default:
		header.Draw(paintPanelHeaderIconLeft)
	}
	return header
}

func paintPanelHeaderBare(d *DrawContext)      { paintPanelHeader(d, false, true) }
func paintPanelHeaderIconLeft(d *DrawContext)  { paintPanelHeader(d, false, false) }
func paintPanelHeaderIconRight(d *DrawContext) { paintPanelHeader(d, true, false) }

// paintPanelHeader draws the caret, which turns a quarter as the panel opens, the hairline
// under an open header and the inset focus ring.
func paintPanelHeader(d *DrawContext, iconRight, noIcon bool) {
	r := d.Rect
	disabled := d.State.Disabled
	target := float32(0)
	if d.State.Open {
		target = 1
	}
	// The same animated value the content reveals by: Animate keeps one per header and slot.
	progress := d.Canvas.Animate(d.Node.ID, 0, target, panelMotion)
	if progress > 0 {
		d.Canvas.Fill(Rect{X: r.X, Y: r.Y + r.Height - 1, Width: r.Width, Height: 1}, d.Theme.Border)
	}
	if d.State.FocusVisible && !disabled {
		ring := d.Theme.Ring
		ring.Alpha *= 0.60
		d.Canvas.RoundedOutline(Rect{X: r.X + 1, Y: r.Y + 1, Width: r.Width - 2, Height: r.Height - 2}, 0, 2, ring)
	}
	if noIcon {
		return
	}
	color := d.Theme.MutedForeground
	if disabled {
		color.Alpha *= 0.35
	}
	cx := r.X + panelPadX + panelCaret/2
	if iconRight {
		cx = r.X + r.Width - panelPadX - panelCaret/2
	}
	cy := r.Y + (r.Height-1)/2
	// The caret points toward the title when closed (right at the start, left at the end)
	// and turns to point down as the panel opens.
	angle := float64(progress) * panelCaretTurn
	if iconRight {
		angle = -angle
	}
	paintCaret(d.Canvas, cx, cy, angle, iconRight, d.Fade(color))
}

// panelCaretRight and panelCaretLeft are the small rounded triangle of the caret, filled, in a
// 14 unit box and pointing right and left, narrower than it is tall and centered on the box so
// that turning it about the box's middle keeps it in place. Each is a literal so the linker keeps it as data.
var (
	panelCaretRight = gfx.Icon{ViewBox: panelCaret, Commands: []gfx.PathCommand{
		gfx.MoveTo(5.3, 3.7), gfx.LineTo(5.3, 10.3), gfx.QuadTo(5.3, 11, 5.85, 10.56), gfx.LineTo(9.75, 7.44),
		gfx.QuadTo(10.3, 7, 9.75, 6.56), gfx.LineTo(5.85, 3.44), gfx.QuadTo(5.3, 3, 5.3, 3.7), gfx.ClosePath(),
	}}
	panelCaretLeft = gfx.Icon{ViewBox: panelCaret, Commands: []gfx.PathCommand{
		gfx.MoveTo(8.7, 3.7), gfx.LineTo(8.7, 10.3), gfx.QuadTo(8.7, 11, 8.15, 10.56), gfx.LineTo(4.25, 7.44),
		gfx.QuadTo(3.7, 7, 4.25, 6.56), gfx.LineTo(8.15, 3.44), gfx.QuadTo(8.7, 3, 8.7, 3.7), gfx.ClosePath(),
	}}
)

// paintCaret fills the caret about its center (cx, cy), pointing right (or left, if left is
// set) and turned clockwise by angle degrees.
func paintCaret(canvas *gfx.Canvas, cx, cy float32, angle float64, left bool, color gfx.Color) {
	icon := &panelCaretRight
	if left {
		icon = &panelCaretLeft
	}
	box := Rect{X: cx - panelCaret/2, Y: cy - panelCaret/2, Width: panelCaret, Height: panelCaret}
	canvas.DrawIconTransformed(*icon, box, color, gfx.IconTransform{Rotate: float32(angle * math.Pi / 180)})
}
