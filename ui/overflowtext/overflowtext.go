// Package overflowtext reveals a clipped, single-line label under the pointer.
// The containing row keeps its layout, hit target and keyboard focus.
//
// Keep a Reveal per label in the model, beside the row it labels: its draw
// function is made once, so a warm paint allocates nothing. Do not copy a Reveal
// after it has been declared.
//
// In a [ui.Tree] row callback, with a viewport narrower than the label:
//
//	m.reveals[i].Label(name, overflowtext.Spec{
//		Owner: tree.RowID(i), Background: rowColor,
//		Height: tree.HeightOf(tree.Node(i), ui.PageTheme()),
//		Duration: 220 * time.Millisecond, Limit: 50, Fade: 16,
//	})
//
// The label is clipped by the enclosing pane, not by its own width. On hover
// the preview unrolls to the right over the pane content; it does not open a
// window or add hits. A right-to-left label keeps the end its clipped base
// shows and shortens from the clipped side, so its ellipsis sits where the rest
// of the line continues, the same as for a left-to-right label.
//
// Use it in a clipped content pane, not inside a Viva widget's popup (a dialog,
// drawer, menu, popover or tooltip): those paint on layers above the pane
// chrome, where the reveal stays hidden. Declare the label in the same retained
// part as its Owner, so a [ui.Memo] declares it again while the row is hovered.
package overflowtext

import (
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

// Spec describes one label. Use one label per owner.
type Spec struct {
	Owner      gfx.ID        // Existing row hit. Zero disables reveal.
	Background gfx.Color     // Opaque row color, including any selection or hover tint. Defaults to the page background.
	Height     float32       // Center the background on the label. Zero uses the label height.
	Fade       float32       // Width of the resting edge gradient. Zero leaves a hard clip.
	Limit      int           // Maximum grapheme clusters including the ellipsis. Zero is unlimited.
	Duration   time.Duration // Time to unroll from the right edge. Zero reveals immediately.
}

// Reveal is one clipped label and its hover preview. Make it with New and keep
// it in the model for as long as its label is declared.
type Reveal struct {
	draw      func(*ui.DrawContext)
	value     string
	spec      Spec
	style     gfx.TextStyle
	direction gfx.TextDirection

	preview   string
	previewOf string
	limit     int

	stops [2]gfx.GradientStop
}

// New returns a label reveal. Its zero value is also ready to use.
func New() *Reveal {
	r := new(Reveal)
	r.draw = r.paint
	return r
}

// Label declares an unshrunk line using the page font, clipped by the enclosing
// pane and not by a width constraint on the text itself.
func (r *Reveal) Label(value string, spec Spec) ui.Box {
	if r == nil {
		panic("overflowtext: Label needs its Reveal")
	}
	if r.draw == nil {
		r.draw = r.paint
	}
	theme := ui.PageTheme()
	r.style = gfx.TextStyle{Size: theme.Metrics.FontSizeM, Color: theme.Foreground, Weight: gfx.WeightRegular}
	if spec.Background.Alpha == 0 {
		spec.Background = theme.Background
	}
	r.value, r.spec = value, spec
	r.direction = gfx.TextDirectionOf(value)
	if r.previewOf != value || r.limit != spec.Limit {
		r.preview = shorten(value, spec.Limit, r.direction)
		r.previewOf, r.limit = value, spec.Limit
	}
	return ui.Text(value).FontSize(r.style.Size).Color(r.style.Color).Weight(r.style.Weight).Shrink(0).DrawOver(r.draw)
}

func (r *Reveal) paint(d *ui.DrawContext) {
	c, rect := d.Canvas, d.Rect
	clip, ok := c.ClipBounds()
	if !ok || rect.Right() <= clip.Right() || rect.X >= clip.Right() || rect.Bottom() <= clip.Y || rect.Y >= clip.Bottom() || c.CurrentLayer() > uint16(ui.LayerPaneChrome) {
		return
	}
	o := r.spec
	show := !o.Owner.IsZero() && c.Hovered() == o.Owner && c.Pressed().IsZero() && c.WindowActive() && !c.HoverFromLayout()
	preview := r.value
	if show && o.Limit > 0 {
		preview = r.preview
		if preview != r.value {
			rect.Width = c.TextWidthStyle(preview, r.style)
			// Never hide text the user can already read inside a wide pane.
			show = rect.Right() > clip.Right()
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
	height := max(rect.Height, o.Height)
	bg := d.Fade(o.Background)
	if !show {
		if o.Fade <= 0 {
			return
		}
		// Stay in the content layer: the resting fade is part of the row and
		// must not paint over the pane's chrome, such as its scrollbars.
		x := max(rect.X, clip.Right()-o.Fade)
		clear := bg
		clear.Alpha = 0
		r.stops[0], r.stops[1] = gfx.Stop(0, clear), gfx.Stop(1, bg)
		c.FillGradient(gfx.Rect{X: x, Y: rect.Y + (rect.Height-height)/2, Width: clip.Right() - x, Height: height}, 0, 90, r.stops[:])
		return
	}
	c.PushLayer(uint16(ui.LayerPaneChrome))
	defer c.PopLayer()
	// Ease only the shared clip edge. Repositioning or fitting the glyphs
	// every frame would make the visible prefix move under the pointer.
	right := min(d.Frame.Bounds().Right(), rect.Right())
	remaining := 1 - progress
	right -= (right - clip.Right()) * remaining * remaining
	left := max(rect.X, clip.X)
	c.PushOverlayClip(gfx.Rect{X: left, Y: clip.Y, Width: right - left, Height: clip.Height})
	defer c.PopOverlayClip()
	c.Fill(gfx.Rect{X: left, Y: rect.Y + (rect.Height-height)/2, Width: right - left, Height: height}, bg)
	ink := r.style
	ink.Color = d.Fade(ink.Color)
	c.Label(preview, rect, ink)
}

// shorten limits value to limit grapheme clusters including an ellipsis. The
// base line shows its left end, whichever way the paragraph runs, so the kept
// clusters are the prefix for left-to-right text and the suffix for
// right-to-left text; the ellipsis marks the clipped right edge either way.
func shorten(value string, limit int, direction gfx.TextDirection) string {
	if limit <= 0 || value == "" {
		return value
	}
	count := 0
	for at := 0; at < len(value); {
		at = text.NextGraphemeBoundary(value, at)
		count++
	}
	if count <= limit {
		return value
	}
	keep := limit - 1
	if keep == 0 {
		return "…"
	}
	var preview string
	if direction == gfx.DirectionRTL {
		start := len(value)
		for range keep {
			start = text.PreviousGraphemeBoundary(value, start)
		}
		preview = "…" + value[start:]
	} else {
		end := 0
		for range keep {
			end = text.NextGraphemeBoundary(value, end)
		}
		preview = value[:end] + "…"
	}
	return matchDirection(preview, direction)
}

// matchDirection puts an invisible direction mark in front of preview when its
// first strong character would otherwise give it another paragraph direction
// than the label it is cut from. It is part of the cached preview, so a paint
// never allocates it.
func matchDirection(preview string, direction gfx.TextDirection) string {
	if preview == "" || gfx.TextDirectionOf(preview) == direction {
		return preview
	}
	if direction == gfx.DirectionRTL {
		return "\u200f" + preview
	}
	return "\u200e" + preview
}
