//go:build linux && !android

package linux

import "fmt"

// RequestAttention asks the compositor to highlight the window's taskbar entry
// until it gets the keyboard. GTK owns the toplevel, so the request runs on its
// thread.
func (w *gtkWindow) RequestAttention() error {
	if w == nil || w.app == nil {
		return fmt.Errorf("linux: window is closed")
	}
	w.app.enqueue(func() {
		if !w.closed {
			w.g.windowSetUrgency(w.toplevel, 1)
		}
	})
	return nil
}
