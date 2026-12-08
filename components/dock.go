package components

import (
	"math"

	"github.com/vivaui/viva/gfx"
)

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
	// or right, above it at the bottom. Seam is the vertical strip of the gap
	// between this panel and the next docked panel to its right in the bottom
	// band, from the top of Divider to the bottom of Panel; it is zero for side
	// panels and for the rightmost panel in the bottom band.
	Panel, Divider, Seam gfx.Rect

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
	return DockScaled(bounds, minContent, gap, 0, panels, out)
}

// DockScaled is Dock snapped to a display of scale device pixels per logical
// pixel (Canvas.SnapScale or Canvas.PixelScale). When scale is positive, every
// divider and bottom-band seam is gfx.SnapBorderWidth(gap, scale) thick — a
// whole number of device pixels — and every boundary between a panel, a
// divider, a seam and the content lands on a whole device pixel (gfx.SnapEdge),
// so painting the panels, the content and a single hairline in each Divider and
// Seam leaves no uncovered device pixel at fractional display scales. A zero or
// negative scale keeps exact logical coordinates, as Dock does.
func DockScaled(bounds gfx.Rect, minContent gfx.Size, gap, scale float32, panels []DockPanel, out []DockPlacement) gfx.Rect {
	if len(out) < len(panels) {
		panic("components: Dock needs one placement per panel")
	}
	out = out[:len(panels)]
	for i := range out {
		out[i] = DockPlacement{}
	}
	if len(panels) > dockMaxPanels {
		panic("components: Dock supports at most 16 panels")
	}
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return gfx.Rect{X: bounds.X, Y: bounds.Y, Width: max(bounds.Width, 0), Height: max(bounds.Height, 0)}
	}

	grid := newDockGrid(scale)
	gap = grid.gap(gap)
	slack := float32(0)
	if grid.scaled() {
		slack = 1e-4
	}

	leftEdge, rightEdge := grid.edge(bounds.X), grid.edge(bounds.Right())
	topEdge, bottomEdge := grid.edge(bounds.Y), grid.edge(bounds.Bottom())
	leftCur, rightCur := leftEdge, rightEdge

	// Fit the left and right panels, then the bottom ones, in rank order. The
	// sides come first because the bottom band lies between them, and so is
	// only as wide as they leave.
	var extents [dockMaxPanels]float32
	leftCount, rightCount := 0, 0
	for range panels {
		i := nextDockPanel(panels, out, false)
		if i < 0 {
			break
		}
		out[i].fitted = true
		avail := (rightCur - leftCur) - max(minContent.Width, panels[i].Keep) - gap
		extent := grid.fit(panels[i].Extent, avail)
		if extent < grid.edge(dockMinimum(panels[i]))-slack || extent <= 0 {
			continue
		}
		extents[i] = extent
		out[i].Docked = true
		if panels[i].Edge == DockLeft {
			leftCur = grid.edge(leftCur + extent + gap)
			leftCount++
		} else {
			rightCur = grid.edge(rightCur - extent - gap)
			rightCount++
		}
	}
	for i := range out {
		out[i].fitted = false
	}

	middleLeft, middleRight := bounds.X, bounds.Right()
	if leftCount > 0 {
		middleLeft = leftCur
	}
	if rightCount > 0 {
		middleRight = rightCur
	}
	middle := gfx.Rect{X: middleLeft, Y: bounds.Y, Width: grid.span(middleLeft, middleRight), Height: bounds.Height}

	var band float32 // height taken by the bottom band, divider included
	bottom := 0
	for range panels {
		i := nextDockPanel(panels, out, true)
		if i < 0 {
			break
		}
		out[i].fitted = true
		avail := (bottomEdge - topEdge) - max(minContent.Height, panels[i].Keep) - gap
		extent := grid.fit(panels[i].Extent, avail)
		if extent < grid.edge(dockMinimum(panels[i]))-slack || extent <= 0 {
			continue
		}
		// Every panel in the band needs its span, with a gap between neighbours.
		need := panels[i].Span
		for j := range panels {
			if out[j].Docked && panels[j].Edge == DockBottom {
				need += panels[j].Span + gap
			}
		}
		if need > middle.Width+slack {
			continue
		}
		if grid.scaled() && float32(bottom)*gap+float32(bottom+1)*grid.onePx > max(float32(0), rightCur-leftCur)+slack {
			continue
		}
		extents[i] = extent
		out[i].Docked = true
		bottom++
		band = max(band, grid.edge(extent+gap))
	}
	for i := range out {
		out[i].fitted = false
	}

	cur, first := leftEdge, true
	for i, panel := range panels {
		if !out[i].Docked || panel.Edge != DockLeft {
			continue
		}
		pLeft := cur
		if first {
			pLeft, first = bounds.X, false
		}
		dLeft := grid.edge(cur + extents[i])
		next := grid.edge(dLeft + gap)
		out[i].Panel = gfx.Rect{X: pLeft, Y: bounds.Y, Width: grid.span(pLeft, dLeft), Height: bounds.Height}
		out[i].Divider = gfx.Rect{X: dLeft, Y: bounds.Y, Width: grid.span(dLeft, next), Height: bounds.Height}
		cur = next
	}

	cur, first = rightEdge, true
	for i, panel := range panels {
		if !out[i].Docked || panel.Edge != DockRight {
			continue
		}
		pRight := cur
		if first {
			pRight, first = bounds.Right(), false
		}
		pLeft := grid.edge(cur - extents[i])
		dLeft := grid.edge(pLeft - gap)
		out[i].Panel = gfx.Rect{X: pLeft, Y: bounds.Y, Width: grid.span(pLeft, pRight), Height: bounds.Height}
		out[i].Divider = gfx.Rect{X: dLeft, Y: bounds.Y, Width: grid.span(dLeft, pLeft), Height: bounds.Height}
		cur = dLeft
	}

	// The band is as tall as the tallest panel; a shorter one was fitted at its
	// own extent, which only decided that it fits.
	content := middle
	if bottom > 0 {
		height := grid.edge(band - gap)
		panelY := grid.edge(bottomEdge - height)
		divY := grid.edge(panelY - gap)
		content.Height = grid.span(bounds.Y, divY)
		panelH := grid.span(panelY, bounds.Bottom())
		divH := grid.span(divY, panelY)
		seamH := grid.span(divY, bounds.Bottom())

		curX, placed := leftCur, 0
		for i, panel := range panels {
			if !out[i].Docked || panel.Edge != DockBottom {
				continue
			}
			placed++
			pLeft := curX
			if placed == 1 {
				pLeft = middle.X
			}
			if placed == bottom {
				pRight := middle.Right()
				out[i].Panel = gfx.Rect{X: pLeft, Y: panelY, Width: grid.span(pLeft, pRight), Height: panelH}
				out[i].Divider = gfx.Rect{X: pLeft, Y: divY, Width: grid.span(pLeft, pRight), Height: divH}
				continue
			}
			rem := bottom - placed + 1
			remUsable := max(float32(0), rightCur-curX-float32(rem-1)*gap)
			share := remUsable / float32(rem)
			if grid.scaled() {
				share = max(grid.edge(share), grid.onePx)
			}
			sLeft := grid.edge(curX + share)
			nextX := grid.edge(sLeft + gap)
			out[i].Panel = gfx.Rect{X: pLeft, Y: panelY, Width: grid.span(pLeft, sLeft), Height: panelH}
			out[i].Divider = gfx.Rect{X: pLeft, Y: divY, Width: grid.span(pLeft, sLeft), Height: divH}
			if gap > 0 {
				out[i].Seam = gfx.Rect{X: sLeft, Y: divY, Width: grid.span(sLeft, nextX), Height: seamH}
			}
			curX = nextX
		}
	}
	return content
}

// dockGrid snaps dock boundaries and gaps to whole device pixels at scale, or
// keeps logical coordinates exact when scale is zero or negative.
type dockGrid struct {
	scale float32
	onePx float32
}

func newDockGrid(scale float32) dockGrid {
	if scale <= 0 {
		return dockGrid{}
	}
	return dockGrid{scale: scale, onePx: gfx.SnapBorderWidth(1/scale, scale)}
}

func (g dockGrid) scaled() bool           { return g.scale > 0 }
func (g dockGrid) edge(v float32) float32 { return gfx.SnapEdge(v, g.scale) }
func (g dockGrid) gap(v float32) float32  { return gfx.SnapBorderWidth(max(v, 0), g.scale) }

// fit snaps desired within avail on the pixel grid without exceeding avail.
func (g dockGrid) fit(desired, avail float32) float32 {
	extent := min(desired, avail)
	if !g.scaled() {
		return extent
	}
	extent = g.edge(extent)
	if extent > avail+1e-4 {
		extent = g.edge(extent - g.onePx)
	}
	return extent
}

// span returns to-from clamped to non-negative; when scaled it prevents float32
// addition from rounding past to.
func (g dockGrid) span(from, to float32) float32 {
	w := max(float32(0), to-from)
	if g.scaled() && w > 0 && from+w > to {
		w = math.Nextafter32(w, 0)
	}
	return w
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
