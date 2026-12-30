package windows

import (
	"errors"
	"runtime"
	"testing"
	"unsafe"

	"github.com/vivaui/viva/internal/platform"
)

func TestFullscreenOnMonitorUsesNativeBoundsAndRestoresPlacement(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	monitors, err := listMonitors()
	if err != nil {
		t.Fatal(err)
	}
	var target platform.Monitor
	for _, monitor := range monitors {
		if monitor.ID != "" {
			target = monitor
		}
	}
	if target.ID == "" {
		t.Skip("no monitor exposes a Windows device interface")
	}

	class, instance, unregister := registerSessionTestClass(t, "VivaFullscreenMonitorTest")
	defer unregister()
	application := &windowsApplication{className: class, instance: instance}
	state, hwnd := openHiddenTestWindow(t, application, class, instance, platform.Config{})
	defer destroyWindow.Call(hwnd)
	if ok, _, err := setWindowPosition.Call(hwnd, 0, 120, 80, 480, 300, 0x14); ok == 0 {
		t.Fatal(err)
	}
	window := &nativeWindow{state: state}
	bounds := func() rect {
		t.Helper()
		var result rect
		if ok, _, err := getWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&result))); ok == 0 {
			t.Fatal(err)
		}
		return result
	}
	before := bounds()
	if err := window.SetFullscreenOnMonitor(target.ID); err != nil {
		t.Fatal(err)
	}
	pumpWindowMessages()
	want := rect{Left: int32(target.X), Top: int32(target.Y), Right: int32(target.X + target.Width), Bottom: int32(target.Y + target.Height)}
	if got := bounds(); !window.Fullscreen() || got != want {
		t.Fatalf("fullscreen=%t, bounds=%+v, want %+v", window.Fullscreen(), got, want)
	}
	if err := window.SetFullscreenOnMonitor("disconnected"); !errors.Is(err, platform.ErrMonitorUnavailable) {
		t.Fatalf("invalid display accepted: %v", err)
	}
	if err := window.SetFullscreen(false); err != nil {
		t.Fatal(err)
	}
	pumpWindowMessages()
	if got := bounds(); window.Fullscreen() || got != before {
		t.Fatalf("fullscreen=%t, restored bounds=%+v, want %+v", window.Fullscreen(), got, before)
	}
}

func BenchmarkFullscreenMonitorLookup(b *testing.B) {
	monitors, err := listMonitors()
	if err != nil {
		b.Fatal(err)
	}
	var id string
	for _, monitor := range monitors {
		if monitor.ID != "" {
			id = monitor.ID
		}
	}
	if id == "" {
		b.Skip("no monitor exposes a Windows device interface")
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := findMonitor(id); err != nil {
			b.Fatal(err)
		}
	}
}
