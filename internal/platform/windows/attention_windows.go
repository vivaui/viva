package windows

import (
	"fmt"
	"unsafe"
)

// FLASHWINFO.dwFlags: flash the caption and the taskbar button, and keep
// flashing until the window comes to the foreground.
const (
	flashWindowAll       = 0x00000003
	flashWindowTimerNoFG = 0x0000000C
)

var flashWindowEx = user.NewProc("FlashWindowEx")

// flashWindowInfo is Win32's FLASHWINFO. The two fields after the handle are
// unused while FLASHW_TIMERNOFG keeps the flash running.
type flashWindowInfo struct {
	Size    uint32
	Window  uintptr
	Flags   uint32
	Count   uint32
	Timeout uint32
}

func (window *nativeWindow) RequestAttention() error {
	if window == nil || window.closed.Load() {
		return fmt.Errorf("windows: window is closed")
	}
	handle := window.state.window
	if handle == 0 {
		return fmt.Errorf("windows: window is unavailable")
	}
	if ok, _, _ := isWindow.Call(handle); ok == 0 {
		return fmt.Errorf("windows: window is unavailable")
	}
	info := flashWindowInfo{
		Size:   uint32(unsafe.Sizeof(flashWindowInfo{})),
		Window: handle,
		Flags:  flashWindowAll | flashWindowTimerNoFG,
	}
	// The return value says whether the window was active before the call, not
	// whether it succeeded; a background window is the normal case and returns
	// zero. The flash is stopped by the system when the window is destroyed.
	flashWindowEx.Call(uintptr(unsafe.Pointer(&info)))
	return nil
}
