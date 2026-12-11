//go:build linux && !android

package linux

import (
	"fmt"

	"github.com/vivaui/viva/internal/platform"
)

// Fullscreen on X11 is _NET_WM_STATE_FULLSCREEN, which the window manager
// answers with one monitor. Across all monitors the window also says which
// monitors the picture is to cover: _NET_WM_FULLSCREEN_MONITORS names the
// monitors whose edges are the top, bottom, left and right of the bounding box
// of the area (EWMH), and the window manager sizes the window to it. The same
// message with one index four times goes back to one monitor, so a switch
// between the two never leaves the fullscreen state: the state change is
// reported once, when fullscreen starts or ends.

// monitorWindow is the optional window control the app package looks for.
type monitorWindow interface {
	Monitors() ([]platform.Monitor, error)
	SetFullscreenAllMonitors(bool) error
}

var _ monitorWindow = (*nativeWindow)(nil)

func (window *nativeWindow) SetFullscreen(fullscreen bool) error {
	if window == nil || window.closed.Load() {
		return fmt.Errorf("linux: window is closed")
	}
	command := uint32(commandExitFullscreen)
	if fullscreen {
		command = commandEnterFullscreen
	}
	window.state.win.postClientMessage(window.state.win.commandAtom, command)
	return nil
}

// SetFullscreenAllMonitors is SetFullscreen across every monitor. A desktop with one
// monitor has nothing to span and takes it as SetFullscreen; with several, the window
// manager must support _NET_WM_FULLSCREEN_MONITORS, else the window is left as it is.
func (window *nativeWindow) SetFullscreenAllMonitors(fullscreen bool) error {
	if !fullscreen {
		return window.SetFullscreen(false)
	}
	if window == nil || window.closed.Load() {
		return fmt.Errorf("linux: window is closed")
	}
	win := window.state.win
	win.mu.Lock()
	monitors, err := win.serverMonitors()
	spans := len(monitors) > 1
	supported := true
	if err == nil && spans {
		supported, err = win.supportsHint(win.frame.fullscreenMonitors)
	}
	win.mu.Unlock()
	win.postClientMessage(win.commandAtom, commandWake)
	if err != nil {
		return err
	}
	if !supported {
		return platform.ErrFullscreenAllMonitorsUnsupported
	}
	// The loop reads the monitors again when it acts: they are the ones it spans.
	win.postClientMessage(win.commandAtom, commandFullscreenAllMonitors)
	return nil
}

// Monitors lists the displays: the primary one first, then the others left to right and top
// to bottom, in device pixels with the primary one's top-left corner as the origin. It asks
// the X server, so it is current after a monitor is plugged in, and any goroutine may call it.
func (window *nativeWindow) Monitors() ([]platform.Monitor, error) {
	if window == nil || window.closed.Load() {
		return nil, fmt.Errorf("linux: window is closed")
	}
	win := window.state.win
	win.mu.Lock()
	monitors, err := win.serverMonitors()
	var scales []float32
	if err == nil {
		for _, monitor := range monitors {
			scales = append(scales, win.tracker.scaleOf(monitor))
		}
	}
	win.mu.Unlock()
	// The replies may have moved events into the queue the loop sleeps without looking at.
	win.postClientMessage(win.commandAtom, commandWake)
	if err != nil {
		return nil, err
	}
	return listedMonitors(monitors, scales), nil
}

func (window *nativeWindow) Fullscreen() bool {
	return window != nil && !window.closed.Load() && window.state.win.fullscreen.Load()
}

// serverMonitors reads the monitors from the server, in its numbering. The caller holds mu.
func (win *window) serverMonitors() ([]monitorGeometry, error) {
	if win.connection == 0 || win.tracker == nil {
		return nil, fmt.Errorf("linux: window is closed")
	}
	return win.tracker.readMonitors(nil), nil
}

// enterFullscreen is the request to become fullscreen, on the loop. A window that spans is
// told to cover one monitor again unless span asks for all of them.
func (win *window) enterFullscreen(span bool) {
	monitors := win.currentMonitors()
	if span && len(monitors) > 1 {
		if edges, ok := fullscreenEdges(monitors); ok {
			if !win.spanning {
				x, y := win.rootOrigin()
				win.spanReturn = monitorIndexAt(monitors, int(x)+int(win.width)/2, int(y)+int(win.height)/2)
			}
			win.spanning = true
			win.sendFullscreenMonitors(edges)
		}
	} else if win.spanning {
		win.resetFullscreenMonitors(monitors)
	}
	win.sendToRoot(win.frame.stateAtom, [5]uint32{netWMStateAdd, win.frame.fullscreen, 0, sourceApp})
}

// exitFullscreen leaves fullscreen, and forgets any span so the next fullscreen is on one
// monitor: the window manager keeps the monitors it was given.
func (win *window) exitFullscreen() {
	win.sendToRoot(win.frame.stateAtom, [5]uint32{netWMStateRemove, win.frame.fullscreen, 0, sourceApp})
	if win.spanning {
		win.resetFullscreenMonitors(win.currentMonitors())
	}
}

// currentMonitors reads the monitors again, for the loop.
func (win *window) currentMonitors() []monitorGeometry {
	if win.tracker == nil {
		return nil
	}
	win.tracker.reloadMonitors()
	return win.tracker.monitors
}

// resetFullscreenMonitors names one monitor, the one the window was on before it spanned.
func (win *window) resetFullscreenMonitors(monitors []monitorGeometry) {
	index := win.spanReturn
	if index < 0 || index >= len(monitors) {
		index = max(primaryMonitorIndex(monitors), 0)
	}
	win.spanning = false
	win.sendFullscreenMonitors(singleMonitorEdges(index))
}

func (win *window) sendFullscreenMonitors(edges [4]uint32) {
	win.sendToRoot(win.frame.fullscreenMonitors, [5]uint32{edges[0], edges[1], edges[2], edges[3], sourceApp})
}

func (win *window) observeFullscreen(fullscreen bool) {
	if win.fullscreen.Swap(fullscreen) == fullscreen {
		return
	}
	win.frame.pending = false
	if !fullscreen && win.spanning && win.connection != 0 && win.api != nil {
		// The window manager ended it (a key of its own): the next fullscreen is on one monitor.
		win.resetFullscreenMonitors(win.currentMonitors())
	}
	if win.fullscreenHandler != nil {
		win.fullscreenHandler(fullscreen)
		win.fullscreenNotified = true
	}
}
