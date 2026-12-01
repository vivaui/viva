package components

import "github.com/vivaui/viva/gfx"

// DockEdge is the edge of a window's content area a panel is docked to.
type DockEdge uint8

const (
	DockLeft DockEdge = iota
	DockRight
	DockBottom
)

// DockPanel declares one panel docked beside the content.
type DockPanel struct {
	Edge DockEdge
	// Extent is the preferred size across the edge: the width of a panel on the
	// left or right, the height of one at the bottom.
	Extent float32
	// Min is the least Extent the panel may be given when room is short. Zero
	// means Extent: the panel does not shrink, it either fits or is not docked.
	Min float32
	// Span is the least size along the edge a panel at the bottom may be given
	// when several share the band. Left and right panels take the full height
	// and ignore it.
	Span float32
	// Keep is the room the content must keep beside this panel when it is docked,
	// across the edge: width for a panel on the left or right, height for one at
	// the bottom. Zero uses the minContent Dock was given; a larger value lets one
	// panel ask for more room than the others do.
	Keep float32
	// Rank orders who keeps its place when room is short: a lower rank is fitted
	// first, equal ranks in the order of the slice.
	Rank uint8
}

// DockPlacement is where Dock put one panel.
type DockPlacement struct {
	// Docked is false when the panel did not fit beside the content at its
	// minimum. The other fields are then zero, and the caller shows the panel
	// another way, or not at all.
	Docked bool
	// Panel is the panel's area. Divider is the strip of the gap that lies
	// between the panel and what is toward the content: beside it on the left
	// or right, above it at the bottom.
	Panel, Divider gfx.Rect

	fitted bool
}

// Dock divides bounds between panels docked to its left, right and bottom
// edges and the content they leave. Panels on the left and on the right take
// the full height and sit side by side from their edge inward, in the order of
// the slice: the first is outermost. Panels at the bottom share one band under
// the content column, between the left and right panels, left to right in the
// order of the slice, and each takes the band's height, which is that of the
// tallest of them. gap is the width of the divider line left between a panel
// and its neighbour toward the content.
//
// The content keeps at least minContent: a panel that would take more is first
// shrunk toward its Min, and not docked if that is not enough. Panels are
// fitted in Rank order, so the ones a user cares about most keep their place in
// a narrow window.
//
// out must hold one placement per panel; Dock fills it and allocates nothing.
// It returns the content area. A zero-size or empty bounds docks nothing.
func Dock(bounds gfx.Rect, minContent gfx.Size, gap float32, panels []DockPanel, out []DockPlacement) gfx.Rect {
	if len(out) < len(panels) {
		panic("components: Dock needs one placement per panel")
	}
	out = out[:len(panels)]
	for i := range out {
		out[i] = DockPlacement{}
	}
	gap = max(gap, 0)

	// Fit the left and right panels, then the bottom ones, in rank order. The
	// sides come first because the bottom band lies between them, and so is
	// only as wide as they leave.
	var left, right float32 // taken from each side, dividers included
	var extents [dockMaxPanels]float32
	if len(panels) > len(extents) {
		panic("components: Dock supports at most 16 panels")
	}
	for range panels {
		i := nextDockPanel(panels, out, false)
		if i < 0 {
			break
		}
		out[i].fitted = true
		extent := panels[i].Extent
		room := bounds.Width - left - right - max(minContent.Width, panels[i].Keep) - gap
		extent = min(extent, room)
		if extent < dockMinimum(panels[i]) || extent <= 0 {
			continue
		}
		extents[i] = extent
		out[i].Docked = true
		if panels[i].Edge == DockLeft {
			left += extent + gap
		} else {
			right += extent + gap
		}
	}
	for i := range out {
		out[i].fitted = false
	}

	middle := bounds
	middle.X += left
	middle.Width = max(0, bounds.Width-left-right)

	var band float32 // height taken by the bottom band, divider included
	bottom := 0
	for range panels {
		i := nextDockPanel(panels, out, true)
		if i < 0 {
			break
		}
		out[i].fitted = true
		room := bounds.Height - max(minContent.Height, panels[i].Keep) - gap
		extent := min(panels[i].Extent, room)
		if extent < dockMinimum(panels[i]) || extent <= 0 {
			continue
		}
		// Every panel in the band needs its span, with a gap between neighbours.
		need := panels[i].Span
		for j := range panels {
			if out[j].Docked && panels[j].Edge == DockBottom {
				need += panels[j].Span + gap
			}
		}
		if need > middle.Width {
			continue
		}
		extents[i] = extent
		out[i].Docked = true
		bottom++
		band = max(band, extent+gap)
	}
	for i := range out {
		out[i].fitted = false
	}

	// The band is as tall as the tallest panel; a shorter one was fitted at its
	// own extent, which only decided that it fits.
	content := middle
	content.Height = max(0, bounds.Height-band)

	x := bounds.X
	for i, panel := range panels {
		if !out[i].Docked || panel.Edge != DockLeft {
			continue
		}
		extent := extents[i]
		out[i].Panel = gfx.Rect{X: x, Y: bounds.Y, Width: extent, Height: bounds.Height}
		out[i].Divider = gfx.Rect{X: x + extent, Y: bounds.Y, Width: gap, Height: bounds.Height}
		x += extent + gap
	}
	x = bounds.Right()
	for i, panel := range panels {
		if !out[i].Docked || panel.Edge != DockRight {
			continue
		}
		extent := extents[i]
		out[i].Panel = gfx.Rect{X: x - extent, Y: bounds.Y, Width: extent, Height: bounds.Height}
		out[i].Divider = gfx.Rect{X: x - extent - gap, Y: bounds.Y, Width: gap, Height: bounds.Height}
		x -= extent + gap
	}
	if bottom > 0 {
		height := band - gap
		share := (middle.Width - float32(bottom-1)*gap) / float32(bottom)
		x = middle.X
		y := bounds.Bottom() - height
		for i, panel := range panels {
			if !out[i].Docked || panel.Edge != DockBottom {
				continue
			}
			out[i].Panel = gfx.Rect{X: x, Y: y, Width: share, Height: height}
			out[i].Divider = gfx.Rect{X: x, Y: y - gap, Width: share, Height: gap}
			x += share + gap
		}
	}
	return content
}

// dockMaxPanels bounds the panels one Dock call lays out, so its working
// storage lives on the stack.
const dockMaxPanels = 16

// dockMinimum is the least extent a panel may be docked at.
func dockMinimum(panel DockPanel) float32 {
	if panel.Min > 0 {
		return min(panel.Min, panel.Extent)
	}
	return panel.Extent
}

// nextDockPanel is the not yet fitted panel of the wanted kind, bottom or
// side, with the lowest rank, the first of equals; or -1 when none is left.
func nextDockPanel(panels []DockPanel, out []DockPlacement, bottom bool) int {
	best := -1
	for i, panel := range panels {
		if out[i].fitted || (panel.Edge == DockBottom) != bottom {
			continue
		}
		if best < 0 || panel.Rank < panels[best].Rank {
			best = i
		}
	}
	return best
}

// DockDropAt reports which edge of bounds a pointer at p is within zone of, for
// a panel dragged toward it. It is false outside bounds or when p is farther
// than zone from every docking edge; at a corner the nearer edge wins, and the
// left and right edges win a tie.
func DockDropAt(bounds gfx.Rect, p gfx.Point, zone float32) (DockEdge, bool) {
	if p.X < bounds.X || p.X >= bounds.Right() || p.Y < bounds.Y || p.Y >= bounds.Bottom() {
		return 0, false
	}
	edge, nearest := DockLeft, p.X-bounds.X
	if distance := bounds.Right() - p.X; distance < nearest {
		edge, nearest = DockRight, distance
	}
	if distance := bounds.Bottom() - p.Y; distance < nearest {
		edge, nearest = DockBottom, distance
	}
	return edge, nearest <= zone
}

// DockPreview is the area a panel of the given extent would take if it were
// docked to edge of bounds alone, for the outline shown while it is dragged.
func DockPreview(bounds gfx.Rect, edge DockEdge, extent float32) gfx.Rect {
	switch edge {
	case DockLeft:
		extent = min(extent, bounds.Width)
		return gfx.Rect{X: bounds.X, Y: bounds.Y, Width: extent, Height: bounds.Height}
	case DockRight:
		extent = min(extent, bounds.Width)
		return gfx.Rect{X: bounds.Right() - extent, Y: bounds.Y, Width: extent, Height: bounds.Height}
	}
	extent = min(extent, bounds.Height)
	return gfx.Rect{X: bounds.X, Y: bounds.Bottom() - extent, Width: bounds.Width, Height: extent}
}
