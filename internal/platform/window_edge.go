package platform

// WindowEdge is the part of a frameless window's border that resizes it. A
// window the system draws no frame for still resizes from its edges, and each
// adapter, the painter's cursor and the hit-test agree on where they are.
type WindowEdge uint8

const (
	EdgeNone WindowEdge = iota
	// The eight edges run clockwise from the top left, which is the order of
	// the X11 _NET_WM_MOVERESIZE directions (offset by one, since 0 is none).
	EdgeTopLeft
	EdgeTop
	EdgeTopRight
	EdgeRight
	EdgeBottomRight
	EdgeBottom
	EdgeBottomLeft
	EdgeLeft
)

const (
	// EdgeBorder is the width of the strip around the window that resizes it, and
	// EdgeCorner the length of the corner zone along each side, in logical pixels.
	// The frame is invisible, so both lie inside the window.
	EdgeBorder = 6
	EdgeCorner = 16
)

// EdgeAt reports which edge a point of a width x height window is on, or
// EdgeNone. overControl says the application has a control under the point; the
// top edge yields to any control, so a titlebar button drawn up to the strip
// stays usable there. controlTakesEdge says that control keeps the window edge
// for itself (see gfx.HitOptions.TakesEdge), as a scrollbar drawn to the frame
// does: the sides and the bottom yield to it as well, so the drag moves the
// thumb instead of resizing the window. A control that does not ask for the edge
// leaves the sides and bottom resizing, so a terminal covering the whole pane
// still resizes from every border. The corners keep their grip — a point within
// EdgeCorner of a corner still resizes as that corner — so a control covering a
// whole side cannot take the window's last grip, because an edge with nothing
// left to grab is worse than one a scrollbar sits on.
func EdgeAt(x, y, width, height float32, overControl, controlTakesEdge bool) WindowEdge {
	left, right := x < EdgeBorder, x >= width-EdgeBorder
	top, bottom := y < EdgeBorder, y >= height-EdgeBorder
	nearLeft, nearRight := x < EdgeCorner, x >= width-EdgeCorner
	nearTop, nearBottom := y < EdgeCorner, y >= height-EdgeCorner
	yieldsSide := overControl && controlTakesEdge
	switch {
	case left && nearTop, top && nearLeft && !overControl:
		return EdgeTopLeft
	case right && nearTop, top && nearRight && !overControl:
		return EdgeTopRight
	case left && nearBottom, bottom && nearLeft && !yieldsSide:
		return EdgeBottomLeft
	case right && nearBottom, bottom && nearRight && !yieldsSide:
		return EdgeBottomRight
	case left && !yieldsSide:
		return EdgeLeft
	case right && !yieldsSide:
		return EdgeRight
	case bottom && !yieldsSide:
		return EdgeBottom
	case top && !overControl:
		return EdgeTop
	}
	return EdgeNone
}
