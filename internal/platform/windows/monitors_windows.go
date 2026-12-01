package windows

import (
	"fmt"
	"sort"
	"sync"
	"syscall"
	"unsafe"

	"github.com/vivaui/viva/internal/platform"
)

const (
	monitorInfoPrimary = 1
	// The virtual screen is the box around every monitor.
	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCXVirtualScreen = 78
	smCYVirtualScreen = 79
)

var enumDisplayMonitors = user.NewProc("EnumDisplayMonitors")

// enumeration holds the monitors one EnumDisplayMonitors call reports. The
// callback is created once, because a Go callback cannot be freed, so a call
// at a time uses it under the mutex.
var enumeration struct {
	sync.Mutex
	handles  []uintptr
	callback uintptr
}

func enumerateMonitorHandles() ([]uintptr, error) {
	enumeration.Lock()
	defer enumeration.Unlock()
	if enumeration.callback == 0 {
		enumeration.callback = syscall.NewCallback(func(monitor, dc, bounds, data uintptr) uintptr {
			enumeration.handles = append(enumeration.handles, monitor)
			return 1
		})
	}
	enumeration.handles = enumeration.handles[:0]
	if ok, _, err := enumDisplayMonitors.Call(0, 0, enumeration.callback, 0); ok == 0 {
		return nil, fmt.Errorf("windows: list monitors: %w", err)
	}
	return append([]uintptr(nil), enumeration.handles...), nil
}

// listMonitors reads every monitor's bounds in device pixels of the virtual
// screen, where the primary monitor's top-left corner is the origin.
func listMonitors() ([]platform.Monitor, error) {
	handles, err := enumerateMonitorHandles()
	if err != nil {
		return nil, err
	}
	monitors := make([]platform.Monitor, 0, len(handles))
	for _, handle := range handles {
		info := monitorInfo{Size: uint32(unsafe.Sizeof(monitorInfo{}))}
		if ok, _, err := getMonitorInfo.Call(handle, uintptr(unsafe.Pointer(&info))); ok == 0 {
			return nil, fmt.Errorf("windows: read monitor: %w", err)
		}
		scale := float32(1)
		if monitorEffectiveDPI.Find() == nil {
			var dpiX, dpiY uint32
			if hr, _, _ := monitorEffectiveDPI.Call(handle, 0, uintptr(unsafe.Pointer(&dpiX)), uintptr(unsafe.Pointer(&dpiY))); int32(hr) == 0 && dpiX != 0 {
				scale = float32(dpiX) / 96
			}
		}
		monitors = append(monitors, platform.Monitor{
			X: int(info.Monitor.Left), Y: int(info.Monitor.Top),
			Width: int(info.Monitor.Right - info.Monitor.Left), Height: int(info.Monitor.Bottom - info.Monitor.Top),
			Scale: scale, Primary: info.Flags&monitorInfoPrimary != 0,
		})
	}
	orderMonitors(monitors)
	return monitors, nil
}

// orderMonitors puts the primary monitor first and the others left to right,
// then top to bottom, so a caller sees the same order whatever the system's
// enumeration gives.
func orderMonitors(monitors []platform.Monitor) {
	sort.SliceStable(monitors, func(a, b int) bool {
		left, right := monitors[a], monitors[b]
		if left.Primary != right.Primary {
			return left.Primary
		}
		if left.X != right.X {
			return left.X < right.X
		}
		return left.Y < right.Y
	})
}

// virtualScreen is the box around every monitor.
func virtualScreen() (rect, bool) {
	var box rect
	read := func(index uintptr) int32 {
		value, _, _ := getSystemMetrics.Call(index)
		return int32(value)
	}
	box.Left, box.Top = read(smXVirtualScreen), read(smYVirtualScreen)
	box.Right, box.Bottom = box.Left+read(smCXVirtualScreen), box.Top+read(smCYVirtualScreen)
	return box, box.Right > box.Left && box.Bottom > box.Top
}

// Monitors lists the displays of the desktop. It reads the system's current
// state and may be called from any goroutine.
func (window *nativeWindow) Monitors() ([]platform.Monitor, error) {
	if window == nil || window.closed.Load() {
		return nil, fmt.Errorf("windows: window is closed")
	}
	return listMonitors()
}
