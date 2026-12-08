//go:build darwin || windows || linux || viva_host

package headless

import (
	"strings"
	"sync"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

func TestApplicationFullscreenRequestRunsOnDriverAndRestores(t *testing.T) {
	host := newApplicationSession(Options{ReferenceText: true})
	var window *app.Window
	var events []string
	app.UseApplicationRunner(func(start func(app.Host) error) error { return start(host) })
	defer app.UseApplicationRunner(nil)
	err := app.RunApplication(func(application *app.Application) error {
		var err error
		window, err = application.OpenWindow(app.Config{Title: "fullscreen", Width: 500, Height: 300,
			OnFullscreen: func(fullscreen bool) {
				if window.Fullscreen() != fullscreen {
					t.Fatal("host state was not published before callback")
				}
				events = append(events, "fullscreen")
			},
			OnResize: func(gfx.Size) {
				if window != nil {
					events = append(events, "resize")
				}
			},
		}, nil)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	defer host.closeAll()
	entry := host.windows[1]
	original := entry.session.driver.Frame()
	if err := entry.session.driver.SetFullscreenMonitor(gfx.Rect{Width: 1600, Height: 900}); err != nil {
		t.Fatal(err)
	}
	var requests sync.WaitGroup
	for range 8 {
		requests.Go(func() {
			if err := window.SetFullscreen(true); err != nil {
				t.Error(err)
			}
			_ = window.Fullscreen()
		})
	}
	requests.Wait()
	if window.Fullscreen() || len(events) != 0 {
		t.Fatal("background request ran application callbacks off the driver thread")
	}
	if err := entry.session.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if !window.Fullscreen() || entry.session.driver.Frame().Width != 1600 ||
		len(events) != 2 || events[0] != "fullscreen" || events[1] != "resize" {
		t.Fatalf("entry state/events: %v, %v", window.Fullscreen(), events)
	}
	monitor := gfx.Rect{X: -1600, Width: 1600, Height: 900}
	if err := entry.session.driver.SetFullscreenMonitor(monitor); err != nil {
		t.Fatal(err)
	}
	if frame, ok := window.Frame(); !ok || frame != monitor {
		t.Fatal("same-size monitor change left the host Frame stale")
	}
	if err := window.SetFullscreen(false); err != nil {
		t.Fatal(err)
	}
	if err := entry.session.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if window.Fullscreen() || entry.session.driver.Frame() != original {
		t.Fatal("host did not restore normal placement")
	}
	done := make(chan struct{})
	var readers sync.WaitGroup
	readers.Go(func() {
		for {
			select {
			case <-done:
				return
			default:
				frame, ok := window.Frame()
				if !ok || frame.Width < 1 || frame.Height < 1 {
					t.Error("concurrent Frame returned invalid live geometry")
					return
				}
			}
		}
	})
	for index := range 20 {
		if err := window.SetFullscreen(index%2 == 0); err != nil {
			t.Fatal(err)
		}
		if err := entry.session.driver.Pump(); err != nil {
			t.Fatal(err)
		}
	}
	close(done)
	readers.Wait()
}

func TestFullscreenProtocolUsesMonitorBoundsAndRestores(t *testing.T) {
	session, err := Open(app.Config{Title: "fullscreen", Width: 500, Height: 300}, nil, Options{ReferenceText: true})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	original := session.driver.Frame()
	for _, command := range []string{"fullscreenmonitor -1600 0 1600 900", "fullscreen on"} {
		reply, _ := execute(session, command)
		if !strings.HasPrefix(reply, "ok") {
			t.Fatalf("%s: %s", command, reply)
		}
	}
	if !session.driver.Fullscreen() || session.driver.Frame() != (gfx.Rect{X: -1600, Width: 1600, Height: 900}) {
		t.Fatal("protocol did not enter full monitor bounds")
	}
	reply, _ := execute(session, "fullscreen off")
	if !strings.HasPrefix(reply, "ok") || session.driver.Frame() != original {
		t.Fatalf("restore: %s, %+v", reply, session.driver.Frame())
	}
	reply, _ = execute(session, "fullscreen invalid")
	if !strings.HasPrefix(reply, "error") {
		t.Fatalf("invalid fullscreen command: %s", reply)
	}
}

func TestApplicationFullscreenAllMonitorsCoversTheListedDisplays(t *testing.T) {
	host := newApplicationSession(Options{ReferenceText: true})
	var window *app.Window
	app.UseApplicationRunner(func(start func(app.Host) error) error { return start(host) })
	defer app.UseApplicationRunner(nil)
	err := app.RunApplication(func(application *app.Application) error {
		var err error
		window, err = application.OpenWindow(app.Config{Title: "span", Width: 500, Height: 300}, nil)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	defer host.closeAll()
	driver := host.windows[1].session.driver
	scale := driver.Monitors()[0].Scale
	if err := driver.SetMonitors([]app.Monitor{
		{Width: 1920, Height: 1080, Scale: scale, Primary: true},
		{X: 1920, Width: 1280, Height: 1024, Scale: scale},
	}); err != nil {
		t.Fatal(err)
	}
	monitors, err := window.Monitors()
	if err != nil || len(monitors) != 2 || !monitors[0].Primary {
		t.Fatalf("window.Monitors = %+v, %v", monitors, err)
	}
	if err := window.SetFullscreenAllMonitors(true); err != nil {
		t.Fatal(err)
	}
	if window.Fullscreen() {
		t.Fatal("the request ran off the driver thread")
	}
	if err := driver.Pump(); err != nil {
		t.Fatal(err)
	}
	frame, _ := window.Frame()
	if !window.Fullscreen() || frame.Width != float32(1920+1280)/scale || frame.Height != float32(1080)/scale {
		t.Fatalf("spanning window = %v, %+v", window.Fullscreen(), frame)
	}
}
