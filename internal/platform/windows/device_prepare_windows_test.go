package windows

import "testing"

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
	release := PrepareGraphics()
	defer release()
	driver := d3dDrivers(false)[0]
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
	release := PrepareGraphics()
	preparedHolder(t)
	if again := PrepareGraphics(); again == nil {
		t.Fatal("a second call returned no release")
	}
	release()
	if shared := &windowDevices[windowDriverSlot(d3dDrivers(false)[0])]; shared.device != 0 || shared.users != 0 {
		t.Fatalf("the device was kept with %d users after its release", shared.users)
	}
}
