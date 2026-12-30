package app

import (
	"errors"
	"fmt"

	"github.com/vivaui/viva/internal/platform"
)

// Monitor is one display of the desktop, in device pixels of the virtual
// screen. The primary display's top-left corner is the origin, so a display
// left of or above it has a negative X or Y.
type Monitor struct {
	// ID identifies this display on the current computer. It can be saved
	// across launches. An empty ID means the display cannot be targeted.
	ID                  string
	X, Y, Width, Height int
	// Scale is the display's device pixels per logical pixel.
	Scale float32
	// Primary marks the display the virtual screen's origin is on.
	Primary bool
}

// ErrMonitorUnavailable reports that the requested monitor is no longer available.
var ErrMonitorUnavailable = errors.New("app: monitor is unavailable")

type fullscreenMonitorControl interface {
	SetFullscreenOnMonitor(id string) error
}

type monitorControl interface {
	Monitors() ([]platform.Monitor, error)
	SetFullscreenAllMonitors(bool) error
}

// Monitors lists the displays of the desktop, the primary one first, then the
// others left to right and top to bottom. It is safe from any goroutine. A
// host that cannot say returns an error wrapping ErrUnsupported.
func (window *Window) Monitors() ([]Monitor, error) {
	if window == nil || window.closed.Load() {
		return nil, fmt.Errorf("app: window is closed")
	}
	control, ok := window.control.(monitorControl)
	if !ok {
		return nil, fmt.Errorf("%w: listing monitors", ErrUnsupported)
	}
	listed, err := control.Monitors()
	if err != nil {
		if errors.Is(err, platform.ErrFullscreenAllMonitorsUnsupported) {
			return nil, fmt.Errorf("%w: listing monitors", ErrUnsupported)
		}
		return nil, err
	}
	monitors := make([]Monitor, len(listed))
	for index, monitor := range listed {
		monitors[index] = Monitor(monitor)
	}
	return monitors, nil
}

// SetFullscreenAllMonitors makes the window fullscreen across every monitor:
// its content is the bounding box of all of them, as the one picture a remote
// desktop shows over several displays needs. Asking for false leaves
// fullscreen, as SetFullscreen(false) does, and the window may also change
// between one monitor and all of them while it is fullscreen. Like
// SetFullscreen it is safe from any goroutine, reports through OnFullscreen and
// Fullscreen, and means only that the request was accepted. A host that cannot
// span monitors, such as a Wayland compositor, returns an error wrapping
// ErrUnsupported and leaves the window as it was.
func (window *Window) SetFullscreenAllMonitors(fullscreen bool) error {
	if window == nil || window.closed.Load() {
		return fmt.Errorf("app: window is closed")
	}
	control, ok := window.control.(monitorControl)
	if !ok {
		return fmt.Errorf("%w: fullscreen on all monitors", ErrUnsupported)
	}
	err := control.SetFullscreenAllMonitors(fullscreen)
	if errors.Is(err, platform.ErrFullscreenAllMonitorsUnsupported) || errors.Is(err, platform.ErrFullscreenUnsupported) {
		return fmt.Errorf("%w: fullscreen on all monitors", ErrUnsupported)
	}
	return err
}

// SetFullscreenOnMonitor requests fullscreen on the display identified by
// Monitors. SetFullscreen(false) restores the prior window placement. Like
// SetFullscreen, it is safe from any goroutine and reports the transition via
// OnFullscreen. ErrMonitorUnavailable reports an absent display and
// ErrUnsupported reports an adapter without display targeting.
func (window *Window) SetFullscreenOnMonitor(id string) error {
	if window == nil || window.closed.Load() {
		return fmt.Errorf("app: window is closed")
	}
	if id == "" {
		return ErrMonitorUnavailable
	}
	control, ok := window.control.(fullscreenMonitorControl)
	if !ok {
		return fmt.Errorf("%w: fullscreen on a specific monitor", ErrUnsupported)
	}
	err := control.SetFullscreenOnMonitor(id)
	switch {
	case errors.Is(err, platform.ErrFullscreenUnsupported):
		return fmt.Errorf("%w: fullscreen on a specific monitor", ErrUnsupported)
	case errors.Is(err, platform.ErrMonitorUnavailable):
		return ErrMonitorUnavailable
	default:
		return err
	}
}
