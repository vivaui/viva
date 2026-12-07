package windows

import (
	"sync"
	"unsafe"

	"github.com/vivaui/viva/internal/platform"
)

// Every window of the process draws with one Direct3D device per driver, the
// hardware one or WARP, the way a browser or a compositor shares its device
// between windows: each window has its own swap chain, pipeline objects and
// textures, made on the shared device and drawn through its immediate context.
// A device costs far more than the window it draws: on an integrated GPU the
// driver keeps about twelve megabytes of the process's private memory and twice
// that in commit per device, so a second window that made its own paid that
// again for nothing.
//
// Windows are drawn one at a time on the window thread, and each draw binds all
// the context state it uses, so one window never sees another's state.
//
// The offscreen renderer keeps a device of its own: it can be used from any
// goroutine.

// windowDevice is the shared device of one driver and the number of renderers
// drawing with it. It holds one reference to the device and its context; each
// renderer holds another.
type windowDevice struct {
	device, context uintptr
	users           int
}

var (
	windowDevicesMu sync.Mutex
	windowDevices   [2]windowDevice // D3D_DRIVER_TYPE_HARDWARE, then _WARP
)

// windowDriverSlot is the shared slot for a driver type: 1 is the hardware
// driver, 5 WARP.
func windowDriverSlot(driver uintptr) int {
	if driver == 5 {
		return 1
	}
	return 0
}

// acquireWindowDevice gives the renderer its references to the shared device of
// the driver, making the device when no window has one or the one it had was
// lost. A lost device stays with the renderers still holding it until each of
// them recovers and lets it go.
func (renderer *renderer) acquireWindowDevice(driver uintptr) uintptr {
	windowDevicesMu.Lock()
	defer windowDevicesMu.Unlock()
	shared := &windowDevices[windowDriverSlot(driver)]
	if shared.device != 0 && platform.DeviceLostCode(uint32(comCall0(shared.device, 39))) {
		// ID3D11Device::GetDeviceRemovedReason: the device is gone. Renderers that
		// still draw with it find that out on their own and recover.
		release(&shared.context)
		release(&shared.device)
		shared.users = 0
	}
	if shared.device == 0 {
		levels := [...]uint32{0xb000}
		status, _, _ := createD3DDevice.Call(0, driver, 0, 0x20, uintptr(unsafe.Pointer(&levels[0])), 1, 7, uintptr(unsafe.Pointer(&shared.device)), 0, uintptr(unsafe.Pointer(&shared.context)))
		if hresult(status) != nil {
			release(&shared.context)
			release(&shared.device)
			return status
		}
	}
	comCall0(shared.device, 1) // AddRef
	comCall0(shared.context, 1)
	shared.users++
	renderer.device, renderer.context, renderer.windowDevice = shared.device, shared.context, shared.device
	renderer.software = driver == 5
	return 0
}

// releaseWindowDevice drops the renderer's references to its device and context,
// and the shared ones too once no renderer draws with that device any more. A
// renderer that made its own device, the offscreen one, only drops its own.
func (renderer *renderer) releaseWindowDevice() {
	if renderer.context != 0 && renderer.windowDevice != 0 {
		// The device outlives this renderer when other windows draw with it, and a
		// device destroys what was released only when its context lets go of it:
		// a swap chain still alive would keep the window from getting another.
		comCall0(renderer.context, 110) // ClearState
		comCall0(renderer.context, 111) // Flush
	}
	release(&renderer.context)
	release(&renderer.device)
	device := renderer.windowDevice
	renderer.windowDevice = 0
	if device == 0 {
		return
	}
	windowDevicesMu.Lock()
	defer windowDevicesMu.Unlock()
	for index := range windowDevices {
		shared := &windowDevices[index]
		if shared.device != device {
			continue
		}
		if shared.users--; shared.users <= 0 {
			release(&shared.context)
			release(&shared.device)
			shared.users = 0
		}
		return
	}
}
