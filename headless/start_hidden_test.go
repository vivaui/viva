//go:build darwin || windows || linux

package headless

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
)

// A window opened with StartHidden is listed hidden until Show, matching the
// app runtime's Window.Hidden on a build that honors Config.StartHidden.
func TestStartHiddenWindowIsListedHiddenUntilShown(t *testing.T) {
	if !app.Supports(app.CapabilityWindowStartHidden) {
		t.Skip("only Windows honors Config.StartHidden")
	}
	host := newApplicationSession(Options{Scale: 1})
	t.Cleanup(host.closeAll)
	app.UseApplicationRunner(func(start func(app.Host) error) error { return start(host) })
	t.Cleanup(func() { app.UseApplicationRunner(nil) })
	var window *app.Window
	var events []string
	if err := app.RunApplication(func(application *app.Application) error {
		if _, err := application.OpenWindow(app.Config{Title: "main", Width: 200, Height: 100}, nil); err != nil {
			return err
		}
		var err error
		window, err = application.OpenWindow(app.Config{
			Title: "secondary", Width: 160, Height: 80, StartHidden: true, Maximized: true,
			OnShow: func() {
				if window.Maximized() {
					t.Error("the window became maximized before OnShow")
				}
				events = append(events, "show")
			},
			OnMaximize: func(maximized bool) {
				if !maximized {
					t.Error("the window reported a restore instead of maximization")
				}
				events = append(events, "maximize")
			},
		}, nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	if !window.Hidden() || window.Maximized() || len(events) != 0 {
		t.Fatalf("before Show: hidden=%t maximized=%t events=%v, want true false []", window.Hidden(), window.Maximized(), events)
	}
	text := run(t, host, "windows\nsize\n")
	if !strings.Contains(text, `id=2 active=false panel=false hidden=true title="secondary"`) || !strings.Contains(text, "ok 200x100") {
		t.Fatalf("the hidden window took the main window's command target:\n%s", text)
	}

	window.Show()
	if err := host.windows[2].session.driver.Pump(); err != nil {
		t.Fatal(err)
	}
	if window.Hidden() || !window.Maximized() || strings.Join(events, " ") != "show maximize" {
		t.Fatalf("after Show: hidden=%t maximized=%t events=%v, want false true [show maximize]", window.Hidden(), window.Maximized(), events)
	}
	text = run(t, host, "windows\nsize\n")
	if !strings.Contains(text, `id=2 active=true panel=false hidden=false title="secondary"`) || !strings.Contains(text, "ok 160x80") {
		t.Fatalf("Show did not select the secondary window:\n%s", text)
	}
}
