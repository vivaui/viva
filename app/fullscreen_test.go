//go:build darwin || windows || linux

package app

import (
	"errors"
	"sync"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

type fullscreenTestControl struct {
	fakeWindow
	mu       sync.Mutex
	requests []bool
}

func (control *fullscreenTestControl) SetFullscreen(fullscreen bool) error {
	control.mu.Lock()
	control.requests = append(control.requests, fullscreen)
	control.mu.Unlock()
	return nil
}

func (control *fullscreenTestControl) Fullscreen() bool { return false }

func TestFullscreenRequestsAndObservedStateAreDistinct(t *testing.T) {
	control := &fullscreenTestControl{}
	window := &Window{control: control}
	if err := window.SetFullscreen(true); err != nil {
		t.Fatal(err)
	}
	if len(control.requests) != 1 || !control.requests[0] {
		t.Fatal("request was not delegated to the host")
	}
	if window.Fullscreen() {
		t.Fatal("an accepted request must not claim a completed host transition")
	}
	window.fullscreen.Store(true)
	if !window.Fullscreen() {
		t.Fatal("observed state was not published")
	}
	window.closed.Store(true)
	if err := window.SetFullscreen(false); err == nil || window.Fullscreen() {
		t.Fatal("closed window accepted fullscreen or reported a live state")
	}
	var missing *Window
	if err := missing.SetFullscreen(true); err == nil || missing.Fullscreen() {
		t.Fatal("nil window accepted fullscreen or reported a live state")
	}
	unsupported := &Window{control: &fakeWindow{}}
	if err := unsupported.SetFullscreen(true); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("unsupported host: %v", err)
	}
}

func TestNativeResultWindowForwardsFullscreenRequests(t *testing.T) {
	control := &fullscreenTestControl{}
	window := &Window{control: resultWindow{WindowControl: control}}
	for _, fullscreen := range []bool{true, false} {
		if err := window.SetFullscreen(fullscreen); err != nil {
			t.Fatal(err)
		}
	}
	if len(control.requests) != 2 || !control.requests[0] || control.requests[1] {
		t.Fatalf("native fullscreen requests = %v, want [true false]", control.requests)
	}

	unsupported := &Window{control: resultWindow{WindowControl: &fakeWindow{}}}
	if err := unsupported.SetFullscreen(true); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("unsupported native window: %v", err)
	}
}

func TestFullscreenHostCallbackPublishesBeforeApplicationCallback(t *testing.T) {
	host := &fakeHost{}
	application := &Application{host: host}
	var window *Window
	var states []bool
	window, err := application.OpenWindow(Config{Title: "fullscreen", Width: 320, Height: 200,
		OnFullscreen: func(fullscreen bool) {
			if window.Fullscreen() != fullscreen {
				t.Fatal("Window.Fullscreen is stale in OnFullscreen")
			}
			states = append(states, fullscreen)
		},
	}, &gfx.Canvas{})
	if err != nil {
		t.Fatal(err)
	}
	defer window.Close()
	host.windows[0].config.OnFullscreen(true)
	host.windows[0].config.OnFullscreen(false)
	if len(states) != 2 || !states[0] || states[1] {
		t.Fatalf("host transitions = %v", states)
	}
}

func BenchmarkWindowFullscreen(b *testing.B) {
	window := &Window{}
	window.fullscreen.Store(true)
	b.ReportAllocs()
	for b.Loop() {
		if !window.Fullscreen() {
			b.Fatal("lost fullscreen")
		}
	}
}

type monitorTestControl struct {
	fullscreenTestControl
	listed   []platform.Monitor
	err      error
	requests []bool
}

func (control *monitorTestControl) Monitors() ([]platform.Monitor, error) {
	return control.listed, control.err
}

func (control *monitorTestControl) SetFullscreenAllMonitors(fullscreen bool) error {
	control.requests = append(control.requests, fullscreen)
	return control.err
}

func TestWindowMonitorsAndFullscreenAllMonitors(t *testing.T) {
	control := &monitorTestControl{listed: []platform.Monitor{
		{Width: 1920, Height: 1080, Scale: 2, Primary: true},
		{X: 1920, Width: 1280, Height: 1024, Scale: 1},
	}}
	for name, host := range map[string]WindowControl{"direct": control, "native": resultWindow{WindowControl: control}} {
		window := &Window{control: host}
		monitors, err := window.Monitors()
		if err != nil || len(monitors) != 2 || !monitors[0].Primary || monitors[1].X != 1920 || monitors[0].Scale != 2 {
			t.Fatalf("%s: monitors = %+v, %v", name, monitors, err)
		}
		if err := window.SetFullscreenAllMonitors(true); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if len(control.requests) != 2 || !control.requests[0] || !control.requests[1] {
		t.Fatalf("requests = %v", control.requests)
	}

	// A host that cannot span says so as ErrUnsupported and may still list.
	control.err = platform.ErrFullscreenAllMonitorsUnsupported
	window := &Window{control: control}
	if err := window.SetFullscreenAllMonitors(true); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("a host that cannot span: %v", err)
	}
	if _, err := (&Window{control: &fakeWindow{}}).Monitors(); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("a host that cannot list: %v", err)
	}
	if err := (&Window{control: &fakeWindow{}}).SetFullscreenAllMonitors(true); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("a host without the control: %v", err)
	}
	window.closed.Store(true)
	if _, err := window.Monitors(); err == nil {
		t.Fatal("a closed window listed monitors")
	}
	if err := window.SetFullscreenAllMonitors(true); err == nil {
		t.Fatal("a closed window accepted fullscreen")
	}
}
