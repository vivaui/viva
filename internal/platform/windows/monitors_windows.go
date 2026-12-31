package windows

import (
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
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
var enumDisplayDevices = user.NewProc("EnumDisplayDevicesW")

type monitorInfoEx struct {
	monitorInfo
	Device [32]uint16
}

type displayDevice struct {
	Size        uint32
	Name        [32]uint16
	Description [128]uint16
	StateFlags  uint32
	ID, Key     [128]uint16
}

func readMonitorInfo(handle uintptr) (monitorInfoEx, error) {
	info := monitorInfoEx{monitorInfo: monitorInfo{Size: uint32(unsafe.Sizeof(monitorInfoEx{}))}}
	if ok, _, err := getMonitorInfo.Call(handle, uintptr(unsafe.Pointer(&info))); ok == 0 {
		return monitorInfoEx{}, fmt.Errorf("windows: read monitor: %w", err)
	}
	return info, nil
}

// monitorID uses the monitor device interface rather than the current GDI
// display number or desktop coordinates, which change with display topology.
func monitorID(deviceName *[32]uint16) string {
	const getDeviceInterfaceName = 1
	device := displayDevice{Size: uint32(unsafe.Sizeof(displayDevice{}))}
	ok, _, _ := enumDisplayDevices.Call(uintptr(unsafe.Pointer(deviceName)), 0,
		uintptr(unsafe.Pointer(&device)), getDeviceInterfaceName)
	if ok == 0 || device.ID[0] == 0 {
		return ""
	}
	// Applications can persist the ID without storing the device interface path.
	// The system hashes it, as crypto/sha256 would link its entropy buffer.
	sum, err := systemSHA256([]byte(strings.ToLower(syscall.UTF16ToString(device.ID[:]))))
	if err != nil {
		return ""
	}
	return "windows:" + hex.EncodeToString(sum[:])
}

func findMonitor(id string) (uintptr, error) {
	if id == "" {
		return 0, platform.ErrMonitorUnavailable
	}
	handles, err := enumerateMonitorHandles()
	if err != nil {
		return 0, err
	}
	for _, handle := range handles {
		info, err := readMonitorInfo(handle)
		if err == nil && monitorID(&info.Device) == id {
			return handle, nil
		}
	}
	return 0, platform.ErrMonitorUnavailable
}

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
		info, err := readMonitorInfo(handle)
		if err != nil {
			return nil, err
		}
		scale := float32(1)
		if monitorEffectiveDPI.Find() == nil {
			var dpiX, dpiY uint32
			if hr, _, _ := monitorEffectiveDPI.Call(handle, 0, uintptr(unsafe.Pointer(&dpiX)), uintptr(unsafe.Pointer(&dpiY))); int32(hr) == 0 && dpiX != 0 {
				scale = float32(dpiX) / 96
			}
		}
		monitors = append(monitors, platform.Monitor{
			ID: monitorID(&info.Device),
			X:  int(info.Monitor.Left), Y: int(info.Monitor.Top),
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
