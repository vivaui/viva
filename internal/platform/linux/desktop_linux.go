//go:build linux && !android && !vivagtk

package linux

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"

	"github.com/vivaui/viva/internal/diag"
	"github.com/vivaui/viva/internal/platform"
)

// RunDesktop resolves the display on the loop thread before handing control to
// the application. Opening windows and registering services cannot be replayed.
func RunDesktop(start platform.ApplicationStart) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if !tryWayland(os.Getenv) {
		return RunApplication(start)
	}
	g, err := openWaylandDisplay()
	if err == nil {
		return runGTK(g, true, start)
	}
	if os.Getenv("DISPLAY") == "" {
		return err
	}
	api, conn, _, xerr := openSystemConnection()
	if xerr != nil {
		return errors.Join(err, xerr)
	}
	api.disconnect(conn)
	diag.Report(diag.Info, "window", "xcb-fallback", "using XCB because Wayland is unavailable", diag.String("reason", err.Error()))
	return RunApplication(start)
}

// A desktop may export both display names. Respect an explicit X11 session
// and GDK backend order, including X11 forwarding with a stale Wayland socket.
func tryWayland(getenv func(string) string) bool {
	if strings.EqualFold(getenv("XDG_SESSION_TYPE"), "x11") && getenv("DISPLAY") != "" {
		return false
	}
	for backend := range strings.SplitSeq(getenv("GDK_BACKEND"), ",") {
		switch strings.TrimSpace(backend) {
		case "x11":
			return false
		case "wayland":
			return true
		case "*":
			return hasWaylandDisplay(getenv)
		}
	}
	return hasWaylandDisplay(getenv)
}

func hasWaylandDisplay(getenv func(string) string) bool {
	return strings.EqualFold(getenv("XDG_SESSION_TYPE"), "wayland") ||
		getenv("WAYLAND_DISPLAY") != "" || getenv("WAYLAND_SOCKET") != "" || getenv("DISPLAY") == ""
}

// GTK must not be called again after a failed gtk_init_check. Restrict GDK
// before opening the display so it never silently takes X11 away from XCB.
var openWaylandDisplay = sync.OnceValues(func() (*gtkLibrary, error) {
	g, err := loadGTK()
	if err != nil {
		return nil, err
	}
	var allow func(*byte)
	if !g.lookup(&allow, "gdk_set_allowed_backends") {
		return nil, fmt.Errorf("linux: GTK lacks Wayland backend selection")
	}
	name := cString("wayland")
	allow(&name[0])
	if g.initCheck(nil, 0) == 0 || typeNameOf(g, g.gdkDisplayDefault()) != "GdkWaylandDisplay" {
		return nil, fmt.Errorf("linux: GTK could not open a native Wayland display")
	}
	return g, nil
})

// UsingWayland reports the shell selected for the current application loop.
func UsingWayland() bool { return gtkRunning.Load() != nil }
