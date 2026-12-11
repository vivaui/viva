//go:build darwin && cgo

package darwin

/*
#include "native.h"
*/
import "C"

import (
	"fmt"

	"github.com/vivaui/viva/internal/platform"
)

// SetPosition queues a content-origin move request on the AppKit thread.
func (window *nativeWindow) SetPosition(x, y int) error {
	if window == nil || window.closed.Load() {
		return fmt.Errorf("darwin: window is closed")
	}
	if x < -32768 || x > 32767 || y < -32768 || y > 32767 {
		return fmt.Errorf("darwin: invalid window position %d,%d", x, y)
	}
	C.viva_application_set_window_position(window.token, C.double(x), C.double(y))
	return nil
}

var _ platform.WindowPositioner = (*nativeWindow)(nil)
