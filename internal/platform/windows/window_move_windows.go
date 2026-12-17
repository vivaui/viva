package windows

import (
	"fmt"
	"unsafe"

	"github.com/vivaui/viva/internal/platform"
)

// wmBeginMove asks the window's thread to start moving or resizing it with the
// pointer. first carries a platform.WindowEdge, or 0 for a move.
const wmBeginMove = 0x805a // after wmSetPosition

func (window *nativeWindow) BeginMove() error {
	return requestWindowDrag(window, platform.EdgeNone)
}

func (window *nativeWindow) BeginResize(edge platform.WindowEdge) error {
	if edge < platform.EdgeTopLeft || edge > platform.EdgeLeft {
		return fmt.Errorf("windows: invalid window edge %d", edge)
	}
	return requestWindowDrag(window, edge)
}

func requestWindowDrag(window *nativeWindow, edge platform.WindowEdge) error {
	if window == nil || window.state == nil || window.state.window == 0 || window.closed.Load() {
		return fmt.Errorf("windows: window is closed")
	}
	if ok, _, err := postMessage.Call(window.state.window, wmBeginMove, uintptr(edge), 0); ok == 0 {
		return windowsCallError("start window move", err)
	}
	return nil
}

// beginSystemDrag runs on the window thread. It hands the drag to the system's
// own move or size loop, which follows the pointer until its button is
// released, as a press on the caption or frame would.
func (state *windowState) beginSystemDrag(edge int) {
	if !state.ready || state.window == 0 || state.iconic() || state.fullscreen.Load() {
		return
	}
	var hit uintptr
	if edge == int(platform.EdgeNone) {
		hit = htCaption
	} else if e := platform.WindowEdge(edge); e >= platform.EdgeTopLeft && e <= platform.EdgeLeft {
		hit = edgeHitCode[e]
	} else {
		return
	}
	var cursor point
	if ok, _, _ := getCursorPos.Call(uintptr(unsafe.Pointer(&cursor))); ok == 0 {
		return
	}
	releaseCapture.Call()
	lparam := uintptr(uint16(cursor.X)) | uintptr(uint16(cursor.Y))<<16
	sendMessage.Call(state.window, wmNCLButtonDown, hit, lparam)
}
