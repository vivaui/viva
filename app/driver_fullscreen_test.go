//go:build darwin || windows || linux

package app

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

func TestNativeFullscreenWiringRepaintsAWindowWithoutApplicationPaint(t *testing.T) {
	fullscreen := false
	var events []string
	normalized, err := (Config{Title: "fullscreen", Width: 600, Height: 400,
		WindowMode: WindowCustomTitlebar,
		OnFullscreen: func(value bool) {
			fullscreen = value
			events = append(events, "fullscreen")
		},
		OnResize: func(gfx.Size) {
			if !fullscreen {
				t.Fatal("native resize was delivered without the fullscreen callback")
			}
			events = append(events, "resize")
		},
	}).normalize()
	if err != nil {
		t.Fatal(err)
	}
	painter, err := newPainter(&gfx.Canvas{}, &normalized)
	if err != nil {
		t.Fatal(err)
	}
	native, frames := nativeWindowConfig(&normalized, painter)
	if frames != nil {
		t.Fatal("a window without application paint started an animation timer")
	}
	if native.OnFullscreen == nil || native.OnResize == nil || native.OnRedraw == nil {
		t.Fatal("a window without application paint did not wire fullscreen, resize and redraw")
	}
	native.OnFullscreen(true)
	if _, err := native.OnResize(platform.Size{Width: 1920, Height: 1080, Scale: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := native.OnRedraw(); err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0] != "fullscreen" || events[1] != "resize" {
		t.Fatalf("native callback events = %v", events)
	}
}

func TestDriverFullscreenRestoresPlacementAndOrdersCallbacks(t *testing.T) {
	origin := gfx.Point{X: 120, Y: 80}
	var driver *Driver
	var events []string
	var observed bool
	config := Config{Title: "fullscreen", Width: 600, Height: 400, Origin: &origin,
		WindowMode: WindowCustomTitlebar,
		OnFullscreen: func(fullscreen bool) {
			observed = fullscreen
			if driver.Fullscreen() != fullscreen {
				t.Fatal("state was not updated before callback")
			}
			events = append(events, "fullscreen")
		},
		OnResize: func(gfx.Size) {
			if driver != nil {
				if driver.Fullscreen() != observed {
					t.Fatal("resize ran before fullscreen state callback")
				}
				events = append(events, "resize")
			}
		},
		OnFrameChange: func(gfx.Rect) {
			if driver.Fullscreen() {
				t.Fatal("fullscreen geometry was reported as a restorable placement")
			}
			events = append(events, "frame")
		},
	}
	var err error
	driver, err = NewDriver(config, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	original := driver.Frame()
	monitor := gfx.Rect{X: -1920, Width: 1920, Height: 1080}
	if err := driver.SetFullscreenMonitor(monitor); err != nil {
		t.Fatal(err)
	}
	if err := driver.SetMaximized(true); err != nil {
		t.Fatal(err)
	}
	events = nil
	if err := driver.SetFullscreen(true); err != nil {
		t.Fatal(err)
	}
	if driver.Frame() != monitor || !driver.Maximized() {
		t.Fatalf("fullscreen frame/state = %+v, maximized %v", driver.Frame(), driver.Maximized())
	}
	if len(events) != 2 || events[0] != "fullscreen" || events[1] != "resize" {
		t.Fatalf("entry events = %v", events)
	}
	before := len(events)
	if err := driver.SetFullscreen(true); err != nil || len(events) != before {
		t.Fatalf("repeated request produced events: %v, %v", err, events)
	}
	if err := driver.Resize(1280, 720); err != nil {
		t.Fatal(err)
	}
	if err := driver.SetFullscreenMonitor(gfx.Rect{X: 1920, Width: 1280, Height: 720}); err != nil {
		t.Fatal(err)
	}
	monitor.X = 1920
	if err := driver.MoveWindow(500, 500); err != nil {
		t.Fatal(err)
	}
	if driver.Frame().X != monitor.X {
		t.Fatal("fullscreen window was draggable")
	}
	events = nil
	if err := driver.SetFullscreen(false); err != nil {
		t.Fatal(err)
	}
	if driver.Frame() != original || !driver.Maximized() {
		t.Fatalf("restore frame/state = %+v, want %+v and maximized", driver.Frame(), original)
	}
	if len(events) != 3 || events[0] != "fullscreen" || events[1] != "resize" || events[2] != "frame" {
		t.Fatalf("exit events = %v", events)
	}
}

func TestFullscreenRemovesFrameworkButtonsAndMoveSemantics(t *testing.T) {
	driver, err := NewDriver(Config{Title: "fullscreen", Width: 600, Height: 400,
		WindowMode: WindowCustomTitlebar,
		Paint: func(canvas *gfx.Canvas, size gfx.Size) {
			canvas.MoveRegion(gfx.Rect{Width: size.Width, Height: 40})
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	if driver.PressAt(100, 20) != PressMove {
		t.Fatal("normal titlebar was not draggable")
	}
	if err := driver.SetFullscreen(true); err != nil {
		t.Fatal(err)
	}
	if driver.PressAt(100, 20) == PressMove || driver.PressAt(100, 20) == PressMoveOnDrag {
		t.Fatal("fullscreen titlebar retained move semantics")
	}
	if drawsWindowControls() {
		if _, ok := driver.HitTest(driver.Frame().Width-20, 20); ok {
			t.Fatal("framework caption button remains interactive in fullscreen")
		}
	}
	if err := driver.SetFullscreen(false); err != nil {
		t.Fatal(err)
	}
	if driver.PressAt(100, 20) != PressMove {
		t.Fatal("normal titlebar did not regain move semantics")
	}
	if drawsWindowControls() {
		if _, ok := driver.HitTest(driver.Frame().Width-20, 20); !ok {
			t.Fatal("framework caption controls did not return after fullscreen")
		}
	}
}

func BenchmarkDriverFullscreenTransition(b *testing.B) {
	driver, err := NewDriver(Config{Title: "fullscreen", Width: 600, Height: 400}, nil)
	if err != nil {
		b.Fatal(err)
	}
	defer driver.Close()
	b.ReportAllocs()
	for b.Loop() {
		if err := driver.SetFullscreen(true); err != nil {
			b.Fatal(err)
		}
		if err := driver.SetFullscreen(false); err != nil {
			b.Fatal(err)
		}
	}
}

func TestFullscreenCallbackCanRequestExitWithoutCorruptingRestore(t *testing.T) {
	var driver *Driver
	var states []bool
	var err error
	driver, err = NewDriver(Config{Title: "fullscreen", Width: 600, Height: 400,
		OnFullscreen: func(fullscreen bool) {
			states = append(states, fullscreen)
			if fullscreen {
				if err := driver.SetFullscreen(false); err != nil {
					t.Fatal(err)
				}
			}
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	original := driver.Frame()
	if err := driver.SetFullscreen(true); err != nil {
		t.Fatal(err)
	}
	if driver.Fullscreen() || driver.Frame() != original || len(states) != 2 || !states[0] || states[1] {
		t.Fatalf("reentrant exit left invalid state/frame: %v, %+v, %v", driver.Fullscreen(), driver.Frame(), states)
	}
}

func TestFullscreenAllMonitorsCoversTheBoxAroundEveryMonitor(t *testing.T) {
	var events []string
	var driver *Driver
	var err error
	driver, err = NewDriver(Config{Title: "fullscreen", Width: 600, Height: 400,
		OnFullscreen: func(bool) { events = append(events, "fullscreen") },
		OnFrameChange: func(gfx.Rect) {
			if driver.Fullscreen() {
				t.Fatal("a spanning frame was reported as a restorable placement")
			}
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	scale := driver.displayScale()
	// A second display left of the primary and a third below it.
	monitors := []Monitor{
		{Width: 1920, Height: 1080, Scale: scale, Primary: true},
		{X: -1280, Width: 1280, Height: 1024, Scale: scale},
		{X: 0, Y: 1080, Width: 1920, Height: 1080, Scale: scale},
	}
	if err := driver.SetMonitors(monitors); err != nil {
		t.Fatal(err)
	}
	original := driver.Frame()
	if err := driver.SetFullscreenAllMonitors(true); err != nil {
		t.Fatal(err)
	}
	frame := driver.Frame()
	want := gfx.Rect{X: -1280 / scale, Y: 0, Width: (1280 + 1920) / scale, Height: 2160 / scale}
	if frame != want {
		t.Fatalf("spanning frame = %+v, want %+v", frame, want)
	}
	for _, monitor := range monitors {
		x, y := float32(monitor.X)/scale, float32(monitor.Y)/scale
		if x < frame.X || y < frame.Y || x+float32(monitor.Width)/scale > frame.X+frame.Width || y+float32(monitor.Height)/scale > frame.Y+frame.Height {
			t.Fatalf("monitor %+v is outside the window %+v", monitor, frame)
		}
	}
	// Going back to one monitor does not leave fullscreen or fire another callback.
	count := len(events)
	if err := driver.SetFullscreen(true); err != nil {
		t.Fatal(err)
	}
	if !driver.Fullscreen() || len(events) != count {
		t.Fatalf("narrowing to one monitor left fullscreen or repeated the callback: %v", events)
	}
	if got := driver.Frame(); got.Width != 1920 || got.Height != 1080 {
		t.Fatalf("one-monitor frame = %+v", got)
	}
	if err := driver.SetFullscreenAllMonitors(true); err != nil {
		t.Fatal(err)
	}
	if err := driver.SetFullscreenAllMonitors(false); err != nil {
		t.Fatal(err)
	}
	if driver.Fullscreen() || driver.Frame() != original {
		t.Fatalf("leaving did not restore the placement: %+v, want %+v", driver.Frame(), original)
	}
}

func TestSetMonitorsRejectsAnImpossibleDesktop(t *testing.T) {
	driver, err := NewDriver(Config{Title: "monitors", Width: 600, Height: 400}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	for name, monitors := range map[string][]Monitor{
		"no primary":     {{Width: 100, Height: 100, Scale: 1}},
		"two primaries":  {{Width: 100, Height: 100, Scale: 1, Primary: true}, {X: 100, Width: 100, Height: 100, Scale: 1, Primary: true}},
		"primary moved":  {{X: 5, Width: 100, Height: 100, Scale: 1, Primary: true}},
		"empty monitor":  {{Width: 0, Height: 100, Scale: 1, Primary: true}},
		"no scale given": {{Width: 100, Height: 100, Primary: true}},
	} {
		if err := driver.SetMonitors(monitors); err == nil {
			t.Fatalf("%s was accepted", name)
		}
	}
}
