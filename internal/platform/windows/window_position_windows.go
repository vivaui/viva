package windows

import (
	"fmt"
	"math"
	"unsafe"

	"github.com/vivaui/viva/internal/platform"
)

const wmSetPosition = 0x8059 // after wmMenuKey

var getWindowLongForPosition = user.NewProc("GetWindowLongW")
var getMenuForPosition = user.NewProc("GetMenu")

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
	scale := state.positionScale(x, y)
	if state.config.WindowMode == platform.WindowNotification {
		scale = 1
	}
	targetX := int32(math.Round(float64(x) * float64(scale)))
	targetY := int32(math.Round(float64(y) * float64(scale)))
	offset := state.clientOffset(scale)
	outerX, outerY := targetX+offset.X, targetY+offset.Y
	const noSize, noZOrder, noActivate = 0x1, 0x4, 0x10
	setWindowPosition.Call(state.window, 0, uintptr(outerX), uintptr(outerY), 0, 0, noSize|noZOrder|noActivate)
}

func (state *windowState) positionScale(x, y int) float32 {
	scale := state.scale
	if scale <= 0 {
		scale = 1
	}
	if state.config.WindowMode == platform.WindowNotification || state.scaleFixed || monitorFromPoint.Find() != nil {
		return scale
	}
	var winRect rect
	if ok, _, _ := getWindowRect.Call(state.window, uintptr(unsafe.Pointer(&winRect))); ok == 0 {
		return scale
	}
	target := positionMonitorPoint(x, y, scale, winRect)
	pointValue := uintptr(uint32(target.X)) | uintptr(uint32(target.Y))<<32
	monitor, _, _ := monitorFromPoint.Call(pointValue, monitorNearest)
	if monitor == 0 {
		return scale
	}
	if targetScale := state.monitorScale(monitor); targetScale > 0 {
		return targetScale
	}
	return scale
}

func positionMonitorPoint(x, y int, scale float32, bounds rect) point {
	return point{
		X: int32(math.Round(float64(x)*float64(scale))) + (bounds.Right-bounds.Left)/2,
		Y: int32(math.Round(float64(y)*float64(scale))) + (bounds.Bottom-bounds.Top)/2,
	}
}

func (state *windowState) clientOffset(scale float32) point {
	if adjustWindow.Find() == nil {
		style, _, _ := getWindowLongForPosition.Call(state.window, ^uintptr(15))
		exStyle, _, _ := getWindowLongForPosition.Call(state.window, ^uintptr(19))
		menu, _, _ := getMenuForPosition.Call(state.window)
		hasMenu := uintptr(0)
		if menu != 0 {
			hasMenu = 1
		}
		var frame rect
		dpi := uintptr(math.Round(float64(scale) * 96))
		if ok, _, _ := adjustWindow.Call(uintptr(unsafe.Pointer(&frame)), style, hasMenu, exStyle, dpi); ok != 0 {
			return point{X: frame.Left, Y: frame.Top}
		}
	}
	var bounds rect
	var origin point
	if ok, _, _ := getWindowRect.Call(state.window, uintptr(unsafe.Pointer(&bounds))); ok != 0 {
		if ok, _, _ := clientToScreen.Call(state.window, uintptr(unsafe.Pointer(&origin))); ok != 0 {
			return point{X: bounds.Left - origin.X, Y: bounds.Top - origin.Y}
		}
	}
	return point{}
}

var _ platform.WindowPositioner = (*nativeWindow)(nil)
