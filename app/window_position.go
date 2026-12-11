package app

import (
	"errors"
	"fmt"

	"github.com/vivaui/viva/internal/platform"
)

const (
	minimumProgrammaticWindowPosition = -32768
	maximumProgrammaticWindowPosition = 32767
)

// SetPosition asks the window manager to put the top-left of this window's
// content area at x, y in the screen coordinates of Window.Frame. The request
// is asynchronous: OnFrameChange reports the frame actually granted. The window
// manager may adjust a request, and x and y must be -32768 through 32767. A
// maximized, minimized or fullscreen window ignores it. It is safe to call from
// any goroutine. When displays use different scales, the destination display is
// selected from the requested point projected at the current display's scale;
// as with Frame, coordinates across such displays are only approximately
// comparable.
//
// Unsupported hosts (such as Wayland compositors without global window
// positioning) return an error wrapping ErrUnsupported.
func (window *Window) SetPosition(x, y int) error {
	if window == nil || window.closed.Load() {
		return fmt.Errorf("app: window is closed")
	}
	if x < minimumProgrammaticWindowPosition || x > maximumProgrammaticWindowPosition ||
		y < minimumProgrammaticWindowPosition || y > maximumProgrammaticWindowPosition {
		return fmt.Errorf("app: invalid window position %d,%d", x, y)
	}
	positioner, ok := window.control.(platform.WindowPositioner)
	if !ok {
		return fmt.Errorf("%w: programmatic window position", ErrUnsupported)
	}
	if err := positioner.SetPosition(x, y); err != nil {
		if errors.Is(err, platform.ErrWindowPositionUnsupported) {
			return fmt.Errorf("%w: programmatic window position", ErrUnsupported)
		}
		return err
	}
	return nil
}
