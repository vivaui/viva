package windows

import (
	"fmt"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/vivaui/viva/internal/diag"
	"github.com/vivaui/viva/internal/platform"
)

// A Direct3D device can be lost while the window lives: the driver is reset or
// updated, the GPU hangs and Windows resets it, the adapter is unplugged or the
// system switches to another one. Everything made on the device goes with it, but
// what the window shows is in memory in the renderer, so the device is made again
// and the scene drawn once more, instead of closing the window.

var describeDeviceOnce sync.Once

// describeDevice reports the graphics path once per process: which driver and
// adapter stand behind the Direct3D device, its feature level, and whether
// DirectComposition or the window's own swap chain presents. Windows share their
// device (see device_share_windows.go), so the first one speaks for the rest.
func (renderer *renderer) describeDevice() {
	describeDeviceOnce.Do(func() {
		if !diag.Enabled(diag.Info) {
			return
		}
		driver, present := "hardware", "window"
		if renderer.software {
			driver = "warp"
		}
		if renderer.usesComposition() {
			present = "direct-composition"
		} else if nativeWindowsRelease().usesBltSwapChain() {
			present = "window-blt"
		}
		attrs := []diag.Attr{
			diag.String("driver", driver),
			diag.String("present", present),
			diag.String("feature-level", featureLevelName(uint32(comCall0(renderer.device, 37)))), // ID3D11Device::GetFeatureLevel
		}
		if name, ok := renderer.adapterName(); ok {
			attrs = append(attrs, diag.String("adapter", name))
		}
		diag.Report(diag.Info, "render", "device", "the window draws with Direct3D 11", attrs...)
	})
}

// featureLevelName spells a D3D_FEATURE_LEVEL the way the SDK does: 0xb000 is 11_0.
func featureLevelName(level uint32) string {
	return fmt.Sprintf("%d_%d", level>>12, level>>8&0xf)
}

var dxgiDeviceIID = guid{0x54ec77fa, 0x1377, 0x44e6, [8]byte{0x8c, 0x32, 0x88, 0xfd, 0x5f, 0x44, 0xc8, 0x4c}}

// adapterDesc is DXGI_ADAPTER_DESC.
type adapterDesc struct {
	Description                         [128]uint16
	Vendor, Device, Subsystem, Revision uint32
	Video, System, Shared               uintptr
	LUID                                [2]uint32
	Flags                               uint32
}

// adapterName is the adapter the device draws with, as DXGI names it: a display
// driver by its model, or "Microsoft Basic Render Driver" for WARP.
func (renderer *renderer) adapterName() (string, bool) {
	if renderer.device == 0 {
		return "", false
	}
	adapter, err := renderer.dxgiAdapter()
	if err != nil {
		return "", false
	}
	defer release(&adapter)
	var desc adapterDesc
	if hresult(comCall1(adapter, 8, uintptr(unsafe.Pointer(&desc)))) != nil {
		return "", false
	}
	return syscall.UTF16ToString(desc.Description[:]), true
}

// dxgiAdapter returns an owned reference to this device's DXGI adapter.
func (renderer *renderer) dxgiAdapter() (uintptr, error) {
	var device uintptr
	if err := hresult(comCall2(renderer.device, 0, uintptr(unsafe.Pointer(&dxgiDeviceIID)), uintptr(unsafe.Pointer(&device)))); err != nil {
		return 0, fmt.Errorf("query DXGI device: %w", err)
	}
	defer release(&device)
	var adapter uintptr
	if err := hresult(comCall1(device, 7, uintptr(unsafe.Pointer(&adapter)))); err != nil { // IDXGIDevice::GetAdapter
		return 0, fmt.Errorf("get DXGI adapter: %w", err)
	}
	return adapter, nil
}

// deviceLost reports whether the renderer's device is gone. It asks the device
// itself (ID3D11Device::GetDeviceRemovedReason), which any failing call can then
// be blamed on.
func (renderer *renderer) deviceLost() bool {
	return renderer.device != 0 && platform.DeviceLostCode(uint32(comCall0(renderer.device, 39)))
}

// recover makes the device, the swap chain and the pipeline again, on the
// software rasterizer when software is set, and uploads the rectangles to the new
// device. Label textures are made again as they are drawn.
func (renderer *renderer) recover(software bool) error {
	renderer.releaseDevice()
	if err := renderer.createDeviceAndResources(software); err != nil {
		return err
	}
	if len(renderer.instances) == 0 {
		return nil
	}
	if err := renderer.growInstanceBuffer(len(renderer.instances)); err != nil {
		return err
	}
	return renderer.uploadInstances(0, len(renderer.instances))
}

// recoverDevice answers a failure that came from a lost device. It refuses when
// the device has been lost again and again, which means a driver that cannot be
// relied on and not one that was reset once.
func (state *windowState) recoverDevice(cause error) error {
	plan := state.devices.Next(time.Now())
	// The third consecutive loss normally switches to WARP. A strict
	// hardware request must stop here instead of retrying a failing GPU.
	if plan == platform.RecoverSoftware && state.renderer.mode == platform.RendererGPU {
		return fmt.Errorf("windows: repeated GPU loss and software fallback disabled: %w: %w", platform.ErrNoGraphics, cause)
	}
	if plan == platform.RecoverGiveUp {
		if diag.Enabled(diag.Error) {
			diag.Report(diag.Error, "render", "device-lost", "the graphics device was lost again and again",
				diag.String("error", cause.Error()))
		}
		return fmt.Errorf("windows: the graphics device was lost again and again: %w", cause)
	}
	if err := state.renderer.recover(plan == platform.RecoverSoftware); err != nil {
		if diag.Enabled(diag.Error) {
			diag.Report(diag.Error, "render", "device-recovery-failed", "the graphics device could not be made again",
				diag.String("error", err.Error()), diag.String("cause", cause.Error()))
		}
		return fmt.Errorf("windows: the graphics device was lost and could not be made again: %w (%w)", err, cause)
	}
	if diag.Enabled(diag.Warn) {
		diag.Report(diag.Warn, "render", "device-recovered", "the graphics device was lost and made again",
			diag.Bool("software", state.renderer.software))
	}
	state.refreshBackdrop()
	return nil
}

// present draws the window, and draws it again on a new device if the one it had
// was lost.
func (state *windowState) present(width, height int) error {
	return state.presentWithSync(width, height, 1)
}

// presentImmediate draws the window without waiting for the display refresh.
// Synchronous size changes must present before returning to the window manager,
// and the timer-paced modal resize path uses it too, since the timer already
// paces those frames. The swap chain itself does not scale stale frames (see
// createWindowSwapChain).
func (state *windowState) presentImmediate(width, height int) error {
	return state.presentWithSync(width, height, 0)
}

func (state *windowState) presentWithSync(width, height int, sync uintptr) error {
	err := state.renderer.presentWithSync(width, height, state.scale, sync)
	if err != nil && state.renderer.deviceLost() {
		if recoverErr := state.recoverDevice(err); recoverErr != nil {
			return recoverErr
		}
		err = state.renderer.presentWithSync(width, height, state.scale, sync)
	}
	if err == nil {
		// The frame the runtime handed over is on the screen: it may ask for the
		// next one. Asking before the present would keep a frame message in the
		// queue the whole time a transition runs, and Windows defers the mouse
		// input of a window that never lets its queue drain.
		state.framePresented()
	}
	return err
}

// framePresented tells the runtime the frame it was handed is done: it was
// presented, or there was nothing to present. Its present-paced frame clock
// asks for the next frame only after this.
func (state *windowState) framePresented() {
	state.paintPending = false
	if state.config.FramePresented != nil {
		state.config.FramePresented()
	}
}

// applyFrame hands a frame to the renderer, making the device again first if it
// had been lost.
func (state *windowState) applyFrame(frame platform.Frame) error {
	err := state.renderer.apply(frame)
	if err == nil || !state.renderer.deviceLost() {
		return err
	}
	if err := state.recoverDevice(err); err != nil {
		return err
	}
	return state.renderer.apply(frame)
}
