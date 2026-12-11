package windows

import (
	"fmt"
	"math"
	"unsafe"

	"github.com/vivaui/viva/internal/platform"
)

const wmSetPosition = 0x8059 // after wmMenuKey

// SetPosition queues a content-origin move request on the window thread. It
// reports only whether the request was accepted; the resulting WM_MOVE /
// WM_WINDOWPOSCHANGED is authoritative.
func (window *nativeWindow) SetPosition(x, y int) error {
	if window == nil || window.closed.Load() || window.state == nil || window.state.window == 0 {
		return fmt.Errorf("windows: window is closed")
	}
	if x < -32768 || x > 32767 || y < -32768 || y > 32767 {
		return fmt.Errorf("windows: invalid window position %d,%d", x, y)
	}
	if ok, _, err := postMessage.Call(window.state.window, wmSetPosition, uintptr(uint32(int32(x))), uintptr(uint32(int32(y)))); ok == 0 {
		return fmt.Errorf("windows: request window position: %w", err)
	}
	return nil
}

func (state *windowState) moveClient(x, y int) {
	if state.window == 0 || state.maximized || state.minimized || state.fullscreen.Load() {
		return
	}
	scale := state.scale
	if scale <= 0 {
		scale = 1
	}
	if state.config.WindowMode == platform.WindowNotification {
		scale = 1
	}
	targetX := int32(math.Round(float64(x) * float64(scale)))
	targetY := int32(math.Round(float64(y) * float64(scale)))
	outerX, outerY := targetX, targetY
	var winRect rect
	var clientOrigin point
	if ok, _, _ := getWindowRect.Call(state.window, uintptr(unsafe.Pointer(&winRect))); ok != 0 {
		if ok, _, _ := clientToScreen.Call(state.window, uintptr(unsafe.Pointer(&clientOrigin))); ok != 0 {
			outerX = targetX + (winRect.Left - clientOrigin.X)
			outerY = targetY + (winRect.Top - clientOrigin.Y)
		}
	}
	const noSize, noZOrder, noActivate = 0x1, 0x4, 0x10
	setWindowPosition.Call(state.window, 0, uintptr(outerX), uintptr(outerY), 0, 0, noSize|noZOrder|noActivate)
}

var _ platform.WindowPositioner = (*nativeWindow)(nil)
