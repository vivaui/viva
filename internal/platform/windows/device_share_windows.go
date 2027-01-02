package windows

import (
	"sync"
	"sync/atomic"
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

// preparedDevice is the device PrepareGraphics makes ahead of the first window.
// done closes when it has finished; holder then holds a reference to the shared
// device, as a renderer would, until a window takes the device over or the
// application lets it go.
type preparedDevice struct {
	done   chan struct{}
	mu     sync.Mutex
	holder *renderer
}

var prepared atomic.Pointer[preparedDevice]

// PrepareGraphics starts making the Direct3D device the first window draws with,
// on a goroutine that ends when the device is made, and returns the function
// that lets the device go if no window took it. Making a device takes about
// 30 ms on an integrated GPU, and a window cannot show before it has one: made
// meanwhile, it is ready by the time the application has laid out its first
// frame and created its window. The first window to want a device waits for it
// and takes it over. One that could not be made changes nothing: the window
// makes its own, as it would have. Only the first call prepares a device.
func PrepareGraphics(mode platform.Renderer) (release func()) {
	device := &preparedDevice{done: make(chan struct{})}
	if !prepared.CompareAndSwap(nil, device) {
		return func() {}
	}
	go func() {
		defer close(device.done)
		holder := new(renderer)
		if hresult(holder.acquireSharedDevice(d3dDrivers(mode.Resolve(), false)[0])) == nil {
			device.mu.Lock()
			device.holder = holder
			device.mu.Unlock()
		}
	}()
	return func() {
		if holder := device.take(); holder != nil {
			holder.releaseWindowDevice()
		}
	}
}

// take waits for the device to be made and hands over the reference that holds
// it, once.
func (device *preparedDevice) take() *renderer {
	<-device.done
	device.mu.Lock()
	defer device.mu.Unlock()
	holder := device.holder
	device.holder = nil
	return holder
}

// acquireWindowDevice gives the renderer its references to the shared device of
// the driver, taking over the one PrepareGraphics made. The prepared reference
// is let go after the renderer holds its own, so the device lives on with it;
// when the renderer wanted another driver, the prepared device goes.
func (renderer *renderer) acquireWindowDevice(driver uintptr) uintptr {
	holder := takePreparedDevice()
	status := renderer.acquireSharedDevice(driver)
	if holder != nil {
		holder.releaseWindowDevice()
	}
	return status
}

// takePreparedDevice hands over the reference PrepareGraphics holds, after
// waiting for it to finish, or nil when it did not run or made no device.
func takePreparedDevice() *renderer {
	if device := prepared.Load(); device != nil {
		return device.take()
	}
	return nil
}

// acquireSharedDevice gives the renderer its references to the shared device of
// the driver, making the device when no window has one or the one it had was
// lost. A lost device stays with the renderers still holding it until each of
// them recovers and lets it go.
func (renderer *renderer) acquireSharedDevice(driver uintptr) uintptr {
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
