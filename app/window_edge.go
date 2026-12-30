package app

import "github.com/vivaui/viva/internal/platform"

// A page filling the hidden strip would otherwise take the entire top grip.
// The native press and the resize cursor must agree on that exception.
func (painter *painter) topResizeOverControl(x, y float32) bool {
	return painter.chrome.HideControls && y < platform.EdgeBorder && !painter.maximized && !painter.takesEdgeAt(x, y)
}

// trackEdge reports whether the pointer moved to a different resize edge.
func (painter *painter) trackEdge(inside bool) bool {
	next := platform.EdgeNone
	if painter.controls != nil && inside && !painter.fullscreen && !painter.windowMaximized() {
		overControl := !painter.pointer.Hovered().IsZero() && !painter.topResizeOverControl(painter.pointerAt.X, painter.pointerAt.Y)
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
