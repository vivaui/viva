//go:build linux && !android

package linux

import (
	"fmt"

	"github.com/vivaui/viva/internal/platform"
)

// GDK_FULLSCREEN_ON_CURRENT_MONITOR and GDK_FULLSCREEN_ON_ALL_MONITORS.
const (
	gdkFullscreenCurrentMonitor = 0
	gdkFullscreenAllMonitors    = 1
)

var _ monitorWindow = (*gtkWindow)(nil)

// Monitors lists the displays GDK knows: the primary one first, then the others left to right
// and top to bottom, in device pixels with the primary one's top-left corner as the origin. GDK
// reports sizes in its own units (device pixels divided by its scale factor), so they are scaled
// back. It runs on the loop's thread and may be called from any goroutine. A Wayland compositor
// places the monitors in its own layout, which is reported as it is.
func (w *gtkWindow) Monitors() ([]platform.Monitor, error) {
	if w == nil || w.app == nil {
		return nil, fmt.Errorf("linux: window is closed")
	}
	var listed []platform.Monitor
	var err error
	if waitErr := w.app.onMain(func() { listed, err = w.listMonitors() }); waitErr != nil {
		return nil, waitErr
	}
	return listed, err
}

func (w *gtkWindow) listMonitors() ([]platform.Monitor, error) {
	if w.closed {
		return nil, fmt.Errorf("linux: window is closed")
	}
	g := w.g
	display := g.gdkDisplayDefault()
	if display == 0 {
		return nil, fmt.Errorf("linux: no GDK display")
	}
	count := int(g.gdkDisplayMonitors(display))
	primary := g.gdkDisplayPrimary(display)
	monitors := make([]monitorGeometry, 0, count)
	scales := make([]float32, 0, count)
	for index := range count {
		monitor := g.gdkMonitorAtIndex(display, int32(index))
		if monitor == 0 {
			continue
		}
		var rect [4]int32
		g.gdkMonitorGeometry(monitor, &rect)
		unit, scale := int32(1), float32(1)
		if w.app.wayland {
			// The compositor's own factor is the only one GDK reports there.
			unit = max(g.gdkMonitorScale(monitor), 1)
			scale = float32(unit)
		} else {
			unit, scale = w.scaleOfMonitor(monitor)
		}
		monitors = append(monitors, monitorGeometry{
			X: int(rect[0]) * int(unit), Y: int(rect[1]) * int(unit), Width: int(rect[2]) * int(unit), Height: int(rect[3]) * int(unit),
			Primary: monitor == primary, valid: true,
		})
		scales = append(scales, scale)
	}
	return listedMonitors(monitors, scales), nil
}

// SetFullscreenAllMonitors makes the window fullscreen across every monitor (GDK asks the
// window manager to cover the bounding box of them, _NET_WM_FULLSCREEN_MONITORS) or, with false,
// leaves fullscreen. A Wayland compositor decides where a window goes and has no way to span
// outputs, and a GDK without gdk_window_set_fullscreen_mode cannot ask: both leave the window as
// it is.
func (w *gtkWindow) SetFullscreenAllMonitors(fullscreen bool) error {
	if w == nil || w.app == nil {
		return fmt.Errorf("linux: window is closed")
	}
	if !fullscreen {
		return w.SetFullscreen(false)
	}
	if w.app.wayland || w.g.windowFullscreenMode == nil {
		return platform.ErrFullscreenAllMonitorsUnsupported
	}
	w.app.enqueue(func() {
		if !w.closed {
			w.fullscreenOn(true)
		}
	})
	return nil
}

// fullscreenOn makes the window fullscreen on one monitor or on all of them, on the loop's
// thread. GDK sends the new monitors to a window that is already fullscreen, so a window switches
// between the two without leaving the state.
func (w *gtkWindow) fullscreenOn(all bool) {
	if w.g.windowFullscreenMode != nil {
		if window := w.g.widgetGetWindow(w.toplevel); window != 0 {
			mode := int32(gdkFullscreenCurrentMonitor)
			if all {
				mode = gdkFullscreenAllMonitors
			}
			w.g.windowFullscreenMode(window, mode)
		}
	}
	w.spanning = all
	w.g.windowFullscreen(w.toplevel)
}

// fullscreenOnOneMonitor forgets a span, so that the next fullscreen is on one monitor: GDK keeps
// the mode it was given.
func (w *gtkWindow) fullscreenOnOneMonitor() {
	if !w.spanning || w.g.windowFullscreenMode == nil {
		return
	}
	w.spanning = false
	if window := w.g.widgetGetWindow(w.toplevel); window != 0 {
		w.g.windowFullscreenMode(window, gdkFullscreenCurrentMonitor)
	}
}
