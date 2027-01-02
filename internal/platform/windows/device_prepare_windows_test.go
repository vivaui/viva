package windows

import (
	"errors"
	"testing"
	"time"

	"github.com/vivaui/viva/internal/platform"
)

// preparedHolder waits for PrepareGraphics to finish and peeks at the reference
// it holds, or skips when no device could be made.
func preparedHolder(t *testing.T) *renderer {
	t.Helper()
	device := prepared.Load()
	<-device.done
	device.mu.Lock()
	defer device.mu.Unlock()
	if device.holder == nil {
		t.Skip("no Direct3D device could be made")
	}
	return device.holder
}

// freshPreparation lets a test call PrepareGraphics as the process's first.
func freshPreparation(t *testing.T) {
	saved := prepared.Swap(nil)
	t.Cleanup(func() { prepared.Store(saved) })
}

func TestTheFirstWindowTakesOverThePreparedDevice(t *testing.T) {
	freshPreparation(t)
	release := PrepareGraphics(platform.RendererAuto)
	defer release()
	driver := d3dDrivers(platform.RendererAuto.Resolve(), false)[0]
	made := preparedHolder(t).device
	shared := &windowDevices[windowDriverSlot(driver)]
	var window renderer
	if err := hresult(window.acquireWindowDevice(driver)); err != nil {
		t.Fatal(err)
	}
	if window.device != made {
		t.Fatal("the window made a device of its own beside the prepared one")
	}
	if shared.users != 1 {
		t.Fatalf("the device has %d users with one window drawing", shared.users)
	}
	window.releaseWindowDevice()
	if shared.device != 0 {
		t.Fatal("the device outlived its only window")
	}
}

func TestAPreparedDeviceNoWindowTookIsLetGo(t *testing.T) {
	freshPreparation(t)
	release := PrepareGraphics(platform.RendererAuto)
	preparedHolder(t)
	if again := PrepareGraphics(platform.RendererAuto); again == nil {
		t.Fatal("a second call returned no release")
	}
	release()
	if shared := &windowDevices[windowDriverSlot(d3dDrivers(platform.RendererAuto.Resolve(), false)[0])]; shared.device != 0 || shared.users != 0 {
		t.Fatalf("the device was kept with %d users after its release", shared.users)
	}
}

func TestDriverPolicySurvivesDeviceRecovery(t *testing.T) {
	for _, recovery := range []bool{false, true} {
		if got := d3dDrivers(platform.RendererGPU, recovery); len(got) != 1 || got[0] != 1 {
			t.Fatalf("GPU drivers: %v", got)
		}
		if got := d3dDrivers(platform.RendererCPU, recovery); len(got) != 1 || got[0] != 5 {
			t.Fatalf("CPU drivers: %v", got)
		}
	}
	if got := d3dDrivers(platform.RendererAuto, false); len(got) != 2 || got[0] != 1 || got[1] != 5 {
		t.Fatalf("Auto drivers: %v", got)
	}
	if got := d3dDrivers(platform.RendererAuto, true); len(got) != 1 || got[0] != 5 {
		t.Fatalf("Auto recovery: %v", got)
	}
}

func TestStrictGPUStopsAtSoftwareRecovery(t *testing.T) {
	var state windowState
	state.renderer.mode = platform.RendererGPU
	state.devices.Next(time.Now())
	state.devices.Next(time.Now())
	cause := errors.New("lost device")
	if err := state.recoverDevice(cause); !errors.Is(err, platform.ErrNoGraphics) || !errors.Is(err, cause) {
		t.Fatalf("recovery returned %v", err)
	}
}
