package windows

import (
	"testing"
	"time"

	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

// drawTestFrame gives the renderer a rectangle and a label and presents them.
func drawTestFrame(t *testing.T, drawn *renderer, text string) {
	t.Helper()
	rectangles := []render.Rectangle{{Bounds: scene.Rect{X: 2, Y: 2, Width: 20, Height: 20}, Color: scene.Color{Red: 1, Alpha: 1}}}
	labels := []platform.TextLabel{{Value: text, X: 2, Y: 30, Width: 60, Height: 20, FontSize: 12, Color: platform.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}}}
	if err := drawn.apply(platform.Frame{Update: initialUpdate(len(rectangles)), Rectangles: rectangles, TextLabels: labels}); err != nil {
		t.Fatal(err)
	}
	if err := drawn.present(64, 64, 1); err != nil {
		t.Fatal(err)
	}
	if drawn.labels[0].view == 0 {
		t.Fatalf("the label %q was not drawn", text)
	}
}

func sharedDeviceOf(drawn *renderer) *windowDevice {
	windowDevicesMu.Lock()
	defer windowDevicesMu.Unlock()
	for index := range windowDevices {
		if windowDevices[index].device != 0 && windowDevices[index].device == drawn.device {
			return &windowDevices[index]
		}
	}
	return nil
}

// TestWindowsShareOneDevice opens two windows and checks they draw with one
// device, that either keeps drawing after the other closes, and that the device
// goes with the last of them.
func TestWindowsShareOneDevice(t *testing.T) {
	var first, second renderer
	if err := first.initialize(staticWindow(t), platform.Color{Alpha: 1}); err != nil {
		t.Skipf("no graphics device: %v", err)
	}
	firstOpen := true
	defer func() {
		if firstOpen {
			first.close()
		}
	}()
	if err := second.initialize(staticWindow(t), platform.Color{Alpha: 1}); err != nil {
		t.Fatal(err)
	}
	secondOpen := true
	defer func() {
		if secondOpen {
			second.close()
		}
	}()
	if first.device == 0 || first.device != second.device || first.context != second.context {
		t.Fatalf("two windows made two devices: %#x and %#x", first.device, second.device)
	}
	if first.swap == 0 || first.swap == second.swap {
		t.Fatal("two windows share a swap chain")
	}
	shared := sharedDeviceOf(&first)
	if shared == nil || shared.users != 2 {
		t.Fatalf("the shared device does not count both windows: %+v", shared)
	}
	drawTestFrame(t, &first, "first")
	drawTestFrame(t, &second, "second")
	drawTestFrame(t, &first, "first again")

	device := first.device
	first.close()
	firstOpen = false
	if shared.device != device || shared.users != 1 {
		t.Fatalf("closing one window released the device the other draws with: %+v", shared)
	}
	drawTestFrame(t, &second, "alone")
	second.close()
	secondOpen = false
	for index := range windowDevices {
		if windowDevices[index].device == device {
			t.Fatal("the device outlived the last window drawing with it")
		}
	}
}

// TestWindowRecoversWithoutTheOthers moves one window to another device, as a
// recovery from a lost one does, and checks the other keeps the device it had.
func TestWindowRecoversWithoutTheOthers(t *testing.T) {
	var first, second renderer
	if err := first.initialize(staticWindow(t), platform.Color{Alpha: 1}); err != nil {
		t.Skipf("no graphics device: %v", err)
	}
	defer first.close()
	if err := second.initialize(staticWindow(t), platform.Color{Alpha: 1}); err != nil {
		t.Fatal(err)
	}
	defer second.close()
	drawTestFrame(t, &first, "first")
	drawTestFrame(t, &second, "second")
	if first.software {
		t.Skip("the windows already draw on WARP")
	}
	device := second.device
	if err := first.recover(true); err != nil {
		t.Fatal(err)
	}
	if !first.software || first.device == device {
		t.Fatal("the recovered window did not move to WARP")
	}
	if second.device != device || second.deviceLost() {
		t.Fatal("one window's recovery took the other's device")
	}
	if shared := sharedDeviceOf(&second); shared == nil || shared.users != 1 {
		t.Fatalf("the hardware device still counts the window that left it: %+v", shared)
	}
	drawTestFrame(t, &first, "moved")
	drawTestFrame(t, &second, "stayed")
}

// TestWindowsShareTheirTextRasterizer checks that windows draw text with one
// rasterizer, that an idle trim gives back its bitmaps and drawing makes them
// again, and that it goes with the last window.
func TestWindowsShareTheirTextRasterizer(t *testing.T) {
	var first, second renderer
	if err := first.initialize(staticWindow(t), platform.Color{Alpha: 1}); err != nil {
		t.Skipf("no graphics device: %v", err)
	}
	firstOpen := true
	defer func() {
		if firstOpen {
			first.close()
		}
	}()
	if err := second.initialize(staticWindow(t), platform.Color{Alpha: 1}); err != nil {
		t.Fatal(err)
	}
	secondOpen := true
	defer func() {
		if secondOpen {
			second.close()
		}
	}()
	drawTestFrame(t, &first, "first")
	drawTestFrame(t, &second, "second")
	rasterizer := first.madeRasterizer()
	if rasterizer == nil || rasterizer != second.madeRasterizer() || first.direct != nil || second.direct != nil {
		t.Fatal("the windows do not share one text rasterizer")
	}
	if !hasScratch(rasterizer) {
		t.Fatal("drawing text left no scratch bitmap to trim")
	}

	first.trimRasterizer(windowText.lastUsed)
	if !hasScratch(rasterizer) {
		t.Fatal("a trim right after drawing gave back the bitmaps another window may draw into next")
	}
	first.trimRasterizer(windowText.lastUsed.Add(platform.IdleTrimDelay + time.Millisecond))
	if hasScratch(rasterizer) || rasterizer.output != nil {
		t.Fatal("an idle trim kept the rasterizer's bitmaps")
	}
	drawTestFrame(t, &second, "after the trim")

	first.close()
	firstOpen = false
	if windowText.rasterizer != rasterizer {
		t.Fatal("closing one window closed the rasterizer the other draws with")
	}
	drawTestFrame(t, &second, "alone")
	second.close()
	secondOpen = false
	if windowText.rasterizer != nil || windowText.users != 0 {
		t.Fatalf("the text rasterizer outlived the last window: %d users", windowText.users)
	}
}

func hasScratch(rasterizer *directRasterizer) bool {
	for _, target := range [...]*directTarget{rasterizer.opaque, rasterizer.translucent, rasterizer.batchOpaque, rasterizer.batchTranslucent} {
		if target != nil && target.scratch != nil {
			return true
		}
	}
	return false
}
