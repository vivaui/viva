//go:build !ios

package darwin

/*
#include "native.h"
*/
import "C"

import (
	"fmt"
	"math"
	"slices"

	"github.com/vivaui/viva/internal/platform"
)

// cocoaScreen is one NSScreen in points, already moved to the origin at the
// top-left of the primary screen with y growing downward (what viva_monitors
// reports), with the screen's pixels per point.
type cocoaScreen struct {
	X, Y, Width, Height float64
	Scale               float64
	Primary             bool
}

// monitorsFromScreens turns screens in points into platform monitors in device
// pixels: every coordinate is multiplied by the screen's own scale. The primary
// monitor comes first, then the others left to right and top to bottom.
func monitorsFromScreens(screens []cocoaScreen) []platform.Monitor {
	monitors := make([]platform.Monitor, len(screens))
	for index, screen := range screens {
		scale := screen.Scale
		if scale <= 0 {
			scale = 1
		}
		monitors[index] = platform.Monitor{
			X:       int(math.Round(screen.X * scale)),
			Y:       int(math.Round(screen.Y * scale)),
			Width:   int(math.Round(screen.Width * scale)),
			Height:  int(math.Round(screen.Height * scale)),
			Scale:   float32(scale),
			Primary: screen.Primary,
		}
	}
	slices.SortStableFunc(monitors, func(a, b platform.Monitor) int {
		switch {
		case a.Primary != b.Primary:
			if a.Primary {
				return -1
			}
			return 1
		case a.X != b.X:
			return a.X - b.X
		default:
			return a.Y - b.Y
		}
	})
	return monitors
}

// Monitors lists the displays from NSScreen, which AppKit only answers on the
// main thread: off it the call waits for that thread. Safe from any goroutine.
func (window *nativeWindow) Monitors() ([]platform.Monitor, error) {
	if window == nil || window.closed.Load() {
		return nil, fmt.Errorf("darwin: window is closed")
	}
	return listMonitors(), nil
}

func listMonitors() []platform.Monitor {
	var buffer [8]C.viva_monitor
	count := int(C.viva_monitors(&buffer[0], C.int(len(buffer))))
	listed := buffer[:min(count, len(buffer))]
	if count > len(buffer) {
		listed = make([]C.viva_monitor, count)
		count = int(C.viva_monitors(&listed[0], C.int(len(listed))))
		listed = listed[:min(count, len(listed))]
	}
	screens := make([]cocoaScreen, len(listed))
	for index, monitor := range listed {
		screens[index] = cocoaScreen{
			X: float64(monitor.x), Y: float64(monitor.y),
			Width: float64(monitor.width), Height: float64(monitor.height),
			Scale: float64(monitor.scale), Primary: monitor.primary != 0,
		}
	}
	return monitorsFromScreens(screens)
}

// SetFullscreenAllMonitors covers the bounding box of every display with the
// window, or with false leaves fullscreen as SetFullscreen(false) does. With one
// display it is SetFullscreen(true). A window cannot cross displays while
// System Settings > Desktop & Dock > "Displays have separate Spaces" is on, so
// then it returns platform.ErrFullscreenAllMonitorsUnsupported and leaves the
// window as it was.
func (window *nativeWindow) SetFullscreenAllMonitors(fullscreen bool) error {
	if !fullscreen {
		return window.SetFullscreen(false)
	}
	if window == nil || window.closed.Load() {
		return fmt.Errorf("darwin: window is closed")
	}
	switch C.viva_application_set_fullscreen_all_monitors(window.token) {
	case -1, -2:
		return platform.ErrFullscreenAllMonitorsUnsupported
	case 0:
		return fmt.Errorf("darwin: fullscreen window is unavailable")
	}
	return nil
}
