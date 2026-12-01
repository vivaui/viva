//go:build linux && !android

package linux

import (
	"encoding/binary"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/vivaui/viva/internal/platform"
)

// This is the one test here that needs a window manager: it asks a real one for fullscreen
// across all monitors and reads back what it did, as another client sees it. It holds on any
// number of monitors; with one, spanning is the same as plain fullscreen.

func windowIsFullscreen(t *testing.T, win *window) bool {
	t.Helper()
	data, format := windowProperty(t, win, "_NET_WM_STATE", xcbAtomAtom)
	fullscreen, err := win.api.atom(win.connection, "_NET_WM_STATE_FULLSCREEN")
	if err != nil {
		t.Fatal(err)
	}
	if format != 32 {
		return false
	}
	for offset := 0; offset+4 <= len(data); offset += 4 {
		if binary.LittleEndian.Uint32(data[offset:]) == fullscreen {
			return true
		}
	}
	return false
}

// windowSize is the size of the window the X server reports, in pixels.
func windowSize(t *testing.T, win *window) (int, int) {
	t.Helper()
	output, err := exec.Command("xwininfo", "-id", strconv.Itoa(int(win.id))).Output()
	if err != nil {
		t.Fatalf("xwininfo: %v", err)
	}
	read := func(name string) int {
		match := regexp.MustCompile(name + `:\s+(\d+)`).FindSubmatch(output)
		if match == nil {
			t.Fatalf("no %s in %s", name, output)
		}
		value, _ := strconv.Atoi(string(match[1]))
		return value
	}
	return read("Width"), read("Height")
}

// waitFor gives the window manager a moment to act on a request.
func waitFor(condition func() bool) bool {
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if condition() {
			return true
		}
	}
	return condition()
}

func TestNativeX11FullscreenCoversAllMonitors(t *testing.T) {
	if os.Getenv("DISPLAY") == "" {
		t.Skip("requires X11")
	}
	if _, err := exec.LookPath("xwininfo"); err != nil {
		t.Skip("requires xwininfo")
	}
	win, err := openWindow(platform.Config{Title: "Viva fullscreen monitors test", Width: 400, Height: 300})
	if err != nil {
		t.Skipf("no X window: %v", err)
	}
	defer win.close()
	win.api.mapWindow(win.connection, win.id)
	win.api.flush(win.connection)
	window := &nativeWindow{state: &linuxWindowState{win: win}}

	monitors, err := window.Monitors()
	if err != nil || len(monitors) == 0 {
		t.Fatalf("Monitors() = %v, %v", monitors, err)
	}
	left, top, right, bottom := 0, 0, 0, 0
	for index, monitor := range monitors {
		if monitor.Primary != (index == 0) || monitor.Scale < 1 || monitor.Width <= 0 || monitor.Height <= 0 {
			t.Fatalf("monitor %d is wrong in %+v", index, monitors)
		}
		left, top = min(left, monitor.X), min(top, monitor.Y)
		right, bottom = max(right, monitor.X+monitor.Width), max(bottom, monitor.Y+monitor.Height)
	}
	if monitors[0].X != 0 || monitors[0].Y != 0 {
		t.Fatalf("the primary monitor is not at the origin: %+v", monitors[0])
	}

	// The requests are the event loop's; this test has none, so it runs them as the loop would.
	run := func(command uint32) {
		t.Helper()
		if err := window.state.command(command, nil); err != nil {
			t.Fatal(err)
		}
		win.api.flush(win.connection)
	}
	if err := window.SetFullscreenAllMonitors(true); err != nil {
		t.Fatalf("SetFullscreenAllMonitors(true): %v", err)
	}
	run(commandFullscreenAllMonitors)
	if !waitFor(func() bool { return windowIsFullscreen(t, win) }) {
		t.Fatal("the window did not become fullscreen")
	}
	if !waitFor(func() bool { width, height := windowSize(t, win); return width == right-left && height == bottom-top }) {
		width, height := windowSize(t, win)
		t.Fatalf("fullscreen window is %dx%d, the monitors span %dx%d", width, height, right-left, bottom-top)
	}

	// One monitor again, without leaving fullscreen.
	run(commandEnterFullscreen)
	time.Sleep(500 * time.Millisecond)
	if !windowIsFullscreen(t, win) {
		t.Fatal("going back to one monitor left fullscreen")
	}
	if len(monitors) == 1 {
		if width, height := windowSize(t, win); width != monitors[0].Width || height != monitors[0].Height {
			t.Fatalf("fullscreen window is %dx%d on a %dx%d monitor", width, height, monitors[0].Width, monitors[0].Height)
		}
	}

	run(commandExitFullscreen)
	if !waitFor(func() bool { return !windowIsFullscreen(t, win) }) {
		t.Fatal("the window did not leave fullscreen")
	}
}
