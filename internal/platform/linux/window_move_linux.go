//go:build linux && !android

package linux

import (
	"fmt"

	"github.com/vivaui/viva/internal/platform"
)

func (window *nativeWindow) BeginMove() error {
	return window.requestMoveResize(moveResizeMove)
}

func (window *nativeWindow) BeginResize(edge platform.WindowEdge) error {
	if edge < platform.EdgeTopLeft || edge > platform.EdgeLeft {
		return fmt.Errorf("linux: invalid window edge %d", edge)
	}
	return window.requestMoveResize(moveResizeDirection(edge))
}

func (window *nativeWindow) requestMoveResize(direction uint32) error {
	if window == nil || window.closed.Load() {
		return fmt.Errorf("linux: window is closed")
	}
	win := window.state.win
	if win.moveResizeAtom == 0 {
		return platform.ErrWindowMoveUnsupported
	}
	win.postClientMoveResize(direction)
	return nil
}

// beginMoveResize runs on the window loop. It asks the window manager to
// move or resize the window with the pointer, from the last press, as a drag
// of its frame would; the window manager then owns the drag until release.
func (win *window) beginMoveResize(direction uint32) {
	if win.moveResizeAtom == 0 || (win.frame.maximized && direction != moveResizeMove) {
		return
	}
	win.sendToRoot(win.moveResizeAtom, [5]uint32{
		uint32(int32(win.lastRootX)), uint32(int32(win.lastRootY)), direction, xcbButtonLeft, sourceApp,
	})
}
