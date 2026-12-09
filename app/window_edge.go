package app

import "github.com/vivaui/viva/internal/platform"

// trackEdge follows which resize edge of a window with Viva-drawn controls the
// pointer is over, and reports whether that changed. The top edge yields to any
// control under the pointer, as it does when pressed; the sides and the bottom
// yield only to a control that keeps the edge for itself (see
// gfx.HitOptions.TakesEdge), as a scrollbar drawn to the frame does.
func (painter *painter) trackEdge(inside bool) bool {
	next := platform.EdgeNone
	if painter.controls != nil && inside && !painter.controls.maximized() {
		overControl := !painter.pointer.Hovered().IsZero()
		// Only the sides and the bottom read the flag, so ask only near them:
		// the walk costs O(regions) and this runs on every pointer move.
		nearEdge := painter.pointerAt.X < platform.EdgeBorder ||
			painter.pointerAt.X >= painter.size.Width-platform.EdgeBorder ||
			painter.pointerAt.Y >= painter.size.Height-platform.EdgeBorder
		takesEdge := overControl && nearEdge && painter.takesEdgeAt(painter.pointerAt.X, painter.pointerAt.Y)
		next = platform.EdgeAt(painter.pointerAt.X, painter.pointerAt.Y, painter.size.Width, painter.size.Height, overControl, takesEdge)
	}
	changed := next != painter.edge
	painter.edge = next
	return changed
}

// cursorForEdge is the resize cursor of a window edge.
func cursorForEdge(edge platform.WindowEdge) Cursor {
	switch edge {
	case platform.EdgeLeft, platform.EdgeRight:
		return CursorResizeHorizontal
	case platform.EdgeTop, platform.EdgeBottom:
		return CursorResizeVertical
	case platform.EdgeTopLeft, platform.EdgeBottomRight:
		return CursorResizeNWSE
	case platform.EdgeTopRight, platform.EdgeBottomLeft:
		return CursorResizeNESW
	}
	return CursorArrow
}
