//go:build !android

package linux

import (
	"fmt"

	"github.com/vivaui/viva/internal/platform"
)

// SetPosition posts a logical content-origin move request to the X11 event
// loop. The window manager's later ConfigureNotify reports the frame granted.
func (window *nativeWindow) SetPosition(x, y int) error {
	if window == nil || window.closed.Load() {
		return fmt.Errorf("linux: window is closed")
	}
	if x < -32768 || x > 32767 || y < -32768 || y > 32767 {
		return fmt.Errorf("linux: invalid window position %d,%d", x, y)
	}
	window.state.win.postClientPosition(int32(x), int32(y))
	return nil
}

var _ platform.WindowPositioner = (*nativeWindow)(nil)
