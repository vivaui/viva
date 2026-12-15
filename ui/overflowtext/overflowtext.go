// Package overflowtext reveals a clipped, single-line label under the pointer.
// The containing row keeps its layout, hit target and keyboard focus.
//
// In a [ui.Tree] row callback, with a viewport narrower than the label:
//
//	overflowtext.Label(name, overflowtext.Options{
//		Owner: tree.RowID(i), Background: rowColor, Height: tree.RowHeightAt(i),
//		Duration: 220 * time.Millisecond, Limit: 50, Fade: 16,
//	})
//
// Use it in a clipped content pane, not inside a popup. The reveal paints at
// the pane chrome layer, below menus. It does not open a window or add hits.
package overflowtext

import (
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

// Options describes one label. Use one label per owner.
type Options struct {
	Owner      gfx.ID        // Existing row hit. Zero disables reveal.
	Background gfx.Color     // Opaque row color, including any selection or hover tint. Defaults to the page background.
	Height     float32       // Center the background on the label. Zero uses the label height.
	Fade       float32       // Width of the resting edge gradient. Zero leaves a hard clip.
	Limit      int           // Maximum grapheme clusters including the ellipsis. Zero is unlimited.
	Duration   time.Duration // Time to unroll from the right edge. Zero reveals immediately.
}

// Label draws an unshrunk, left-aligned line using the page font. The clip
// comes from the enclosing pane, not a width constraint on the text itself.
func Label(value string, o Options) {
	theme := ui.PageTheme()
	style := gfx.TextStyle{Size: theme.Metrics.FontSizeM, Color: theme.Foreground, Weight: gfx.WeightRegular}
	if o.Background.Alpha == 0 {
		o.Background = theme.Background
	}
	ui.Text(value).FontSize(style.Size).Color(style.Color).Weight(style.Weight).Shrink(0).DrawOver(func(d *ui.DrawContext) {
		c, r := d.Canvas, d.Rect
		clip, ok := c.ClipBounds()
		if !ok || r.Right() <= clip.Right() || r.X >= clip.Right() || r.Bottom() <= clip.Y || r.Y >= clip.Bottom() || c.CurrentLayer() > uint16(ui.LayerPaneChrome) {
			return
		}
		show := !o.Owner.IsZero() && c.Hovered() == o.Owner && c.Pressed().IsZero() && c.WindowActive() && !c.HoverFromLayout()
		preview := value
		if show && o.Limit > 0 {
			preview = shorten(value, o.Limit)
			if preview != value {
				r.Width = c.TextWidthStyle(preview, style)
				// Never hide text the user can already read inside a wide pane.
				show = r.Right() > clip.Right()
			}
		}
		progress := float32(1)
		if o.Duration > 0 {
			// Cancel rather than finishing an invisible pass on pointer leave.
			duration := o.Duration
			if !show {
				duration = 0
			}
			const revealSlot = 73
			progress, _ = c.PlayOnce(o.Owner, revealSlot, show, duration)
		}
		if !show && o.Fade <= 0 {
			return
		}
		c.PushLayer(uint16(ui.LayerPaneChrome))
		defer c.PopLayer()
		bg := d.Fade(o.Background)
		if !show {
			x := max(r.X, clip.Right()-o.Fade)
			clear := bg
			clear.Alpha = 0
			c.FillGradient(gfx.Rect{X: x, Y: r.Y, Width: clip.Right() - x, Height: r.Height}, 0, 90, []gfx.GradientStop{gfx.Stop(0, clear), gfx.Stop(1, bg)})
			return
		}
		// Ease only the shared clip edge. Repositioning or fitting the glyphs
		// every frame would make the visible prefix move under the pointer.
		right := min(d.Frame.Bounds().Right(), r.Right())
		remaining := 1 - progress
		right -= (right - clip.Right()) * remaining * remaining
		left := max(r.X, clip.X)
		c.PushOverlayClip(gfx.Rect{X: left, Y: clip.Y, Width: right - left, Height: clip.Height})
		defer c.PopOverlayClip()
		h := max(r.Height, o.Height)
		c.Fill(gfx.Rect{X: left, Y: r.Y + (r.Height-h)/2, Width: right - left, Height: h}, bg)
		ink := style
		ink.Color = d.Fade(ink.Color)
		c.Label(preview, r, ink)
	})
}

func shorten(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	end := 0
	for range limit - 1 {
		end = text.NextGraphemeBoundary(value, end)
		if end >= len(value) {
			return value
		}
	}
	if text.NextGraphemeBoundary(value, end) >= len(value) {
		return value
	}
	return value[:end] + "…"
}
