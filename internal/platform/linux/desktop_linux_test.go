//go:build linux && !android && !vivagtk

package linux

import (
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/vivaui/viva/internal/platform"
)

func TestDesktopDisplayPreference(t *testing.T) {
	for _, tc := range []struct {
		session, display, wayland, backend string
		want                               bool
	}{
		{"x11", ":0", "stale", "", false},
		{"wayland", ":1", "wayland-0", "", true},
		{"wayland", "", "", "", true},
		{"", ":1", "wayland-0", "", true},
		{"", ":1", "", "", false},
		{"", ":1", "wayland-0", "x11,wayland", false},
		{"", ":1", "wayland-0", "wayland,x11", true},
	} {
		env := map[string]string{"XDG_SESSION_TYPE": tc.session, "DISPLAY": tc.display, "WAYLAND_DISPLAY": tc.wayland, "GDK_BACKEND": tc.backend}
		if got := tryWayland(func(key string) string { return env[key] }); got != tc.want {
			t.Errorf("tryWayland(%v) = %t", env, got)
		}
	}
}

func BenchmarkDesktopDisplayPreference(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		tryWayland(os.Getenv)
	}
}

// Run in a fresh process for each display combination. In particular, an
// application error after a successful GTK startup must never relaunch on XCB.
func TestNativeDesktopSelection(t *testing.T) {
	want := os.Getenv("VIVA_TEST_DESKTOP")
	if want == "" {
		t.Skip("needs a private Wayland or X11 display")
	}
	calls := 0
	stop := errors.New("application stopped")
	err := RunDesktop(func(application platform.Application) error {
		calls++
		if UsingWayland() != (want == "wayland") {
			return fmt.Errorf("selected %T, wanted %s", application, want)
		}
		_, err := application.OpenWindow(platform.Config{
			Title: "Viva desktop selection", Width: 320, Height: 200, ClearColor: platform.Color{Alpha: 1},
		})
		if err != nil {
			return err
		}
		err = OnClipboardChange(func() {})
		if want == "wayland" && !errors.Is(err, ErrUnsupported) {
			return fmt.Errorf("Wayland clipboard watch returned %v", err)
		}
		if want == "xcb" && err != nil {
			return err
		}
		return stop
	})
	if err != stop || calls != 1 || UsingWayland() {
		t.Fatalf("calls=%d, active Wayland=%t, error=%v", calls, UsingWayland(), err)
	}
}
