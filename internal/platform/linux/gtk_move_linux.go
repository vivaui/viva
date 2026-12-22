//go:build linux && !android

package linux

import (
	"fmt"

	"github.com/vivaui/viva/internal/platform"
)

func (w *gtkWindow) BeginMove() error {
	return w.beginSystemDrag(platform.EdgeNone)
}

func (w *gtkWindow) BeginResize(edge platform.WindowEdge) error {
	if edge < platform.EdgeTopLeft || edge > platform.EdgeLeft {
		return fmt.Errorf("linux: invalid window edge %d", edge)
	}
	return w.beginSystemDrag(edge)
}

// beginSystemDrag hands the move or resize to GTK, whose X11 and Wayland
// backends pass it to the window manager or compositor. It runs from a press
// the application just handled, so the button, root position and time of that
// press are what the request carries.
func (w *gtkWindow) beginSystemDrag(edge platform.WindowEdge) error {
	if w == nil || w.app == nil {
		return fmt.Errorf("linux: window is closed")
	}
	if w.app.wayland && edge != platform.EdgeNone {
		return platform.ErrWindowMoveUnsupported
	}
	w.app.Post(func() {
		if w.closed || w.toplevel == 0 || w.fullscreen.Load() {
			return
		}
		if edge != platform.EdgeNone && w.maximized {
			return
		}
		button := w.lastPressButton
		if button == 0 {
			button = 1
		}
		if edge == platform.EdgeNone {
			w.g.windowBeginMove(w.toplevel, button, int32(w.lastPressRootX), int32(w.lastPressRootY), w.lastPressTime)
			return
		}
		w.g.windowBeginResize(w.toplevel, gdkEdge(edge), button, int32(w.lastPressRootX), int32(w.lastPressRootY), w.lastPressTime)
	})
	return nil
}
