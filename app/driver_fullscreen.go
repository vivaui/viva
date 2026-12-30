//go:build darwin || windows || linux

package app

import (
	"fmt"
	"math"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

// SetFullscreenMonitor sets the simulated monitor's full bounds in logical
// pixels, not its work area. The default monitor is 1920 by 1080 at (0, 0).
// Updating the monitor while fullscreen resizes the window without changing
// the placement that will be restored.
func (driver *Driver) SetFullscreenMonitor(bounds gfx.Rect) error {
	if bounds.Width < 1 || bounds.Height < 1 ||
		!finiteFullscreenCoordinate(bounds.X) || !finiteFullscreenCoordinate(bounds.Y) ||
		!finiteFullscreenCoordinate(bounds.Width) || !finiteFullscreenCoordinate(bounds.Height) {
		return fmt.Errorf("app: fullscreen monitor dimensions must be positive")
	}
	if driver.closed {
		return fmt.Errorf("app: driver is closed")
	}
	driver.fullscreenMonitor = bounds
	if driver.fullscreen {
		return driver.applyFullscreenFrame(driver.fullscreenBounds())
	}
	return nil
}

// SetMonitors defines the simulated desktop's displays, in device pixels of the
// virtual screen, which SetFullscreenAllMonitors covers with one window. Exactly
// one display is primary and at (0,0), as on a real desktop. Without it the
// desktop has the one display SetFullscreenMonitor describes.
func (driver *Driver) SetMonitors(monitors []Monitor) error {
	if driver.closed {
		return fmt.Errorf("app: driver is closed")
	}
	primaries := 0
	for _, monitor := range monitors {
		if monitor.Width < 1 || monitor.Height < 1 || monitor.Scale <= 0 {
			return fmt.Errorf("app: monitor dimensions and scale must be positive")
		}
		if monitor.Primary {
			primaries++
			if monitor.X != 0 || monitor.Y != 0 {
				return fmt.Errorf("app: the primary monitor must be at (0, 0)")
			}
		}
	}
	if len(monitors) > 0 && primaries != 1 {
		return fmt.Errorf("app: exactly one monitor must be primary")
	}
	driver.monitorMu.Lock()
	driver.monitors = append(driver.monitors[:0], monitors...)
	driver.monitorMu.Unlock()
	if driver.fullscreen && (driver.fullscreenSpan || driver.fullscreenDisplay != "") {
		return driver.applyFullscreenFrame(driver.fullscreenBounds())
	}
	return nil
}

// Monitors lists the simulated displays, the primary first. Unlike the other
// Driver methods it may be called from any goroutine, as Window.Monitors is.
func (driver *Driver) Monitors() []Monitor {
	driver.monitorMu.Lock()
	listed := append([]Monitor(nil), driver.monitors...)
	driver.monitorMu.Unlock()
	if len(listed) > 0 {
		return listed
	}
	scale := driver.displayScale()
	bounds := driver.fullscreenMonitor
	if bounds.Width == 0 {
		bounds = gfx.Rect{Width: 1920, Height: 1080}
	}
	return []Monitor{{
		X: int(bounds.X * scale), Y: int(bounds.Y * scale),
		Width: int(bounds.Width * scale), Height: int(bounds.Height * scale),
		Scale: scale, Primary: true,
	}}
}

// fullscreenBounds is the content area a fullscreen window takes, in logical
// pixels: the one monitor, or the box around all of them.
func (driver *Driver) fullscreenBounds() gfx.Rect {
	bounds := driver.fullscreenMonitor
	if bounds.Width == 0 {
		bounds = gfx.Rect{Width: 1920, Height: 1080}
	}
	scale := driver.displayScale()
	if driver.fullscreenDisplay != "" {
		for _, monitor := range driver.monitors {
			if monitor.ID == driver.fullscreenDisplay {
				return gfx.Rect{
					X: float32(monitor.X) / scale, Y: float32(monitor.Y) / scale,
					Width: float32(monitor.Width) / scale, Height: float32(monitor.Height) / scale,
				}
			}
		}
	}
	if !driver.fullscreenSpan || len(driver.monitors) == 0 {
		return bounds
	}
	left, top, right, bottom := driver.monitors[0].X, driver.monitors[0].Y, 0, 0
	for _, monitor := range driver.monitors {
		left, top = min(left, monitor.X), min(top, monitor.Y)
		right, bottom = max(right, monitor.X+monitor.Width), max(bottom, monitor.Y+monitor.Height)
	}
	return gfx.Rect{
		X: float32(left) / scale, Y: float32(top) / scale,
		Width: float32(right-left) / scale, Height: float32(bottom-top) / scale,
	}
}

// SetFullscreenAllMonitors is SetFullscreen with the window covering every
// simulated monitor. Leaving is SetFullscreen(false).
func (driver *Driver) SetFullscreenAllMonitors(fullscreen bool) error {
	return driver.setFullscreen(fullscreen, fullscreen, "")
}

// SetFullscreen changes the simulated native state and restores the previous
// content placement on exit. Like other Driver methods it is not concurrent.
func (driver *Driver) SetFullscreen(fullscreen bool) error {
	return driver.setFullscreen(fullscreen, false, "")
}

// SetFullscreenOnMonitor enters fullscreen on a simulated monitor by ID.
func (driver *Driver) SetFullscreenOnMonitor(id string) error {
	for _, monitor := range driver.monitors {
		if id != "" && monitor.ID == id {
			return driver.setFullscreen(true, false, id)
		}
	}
	return ErrMonitorUnavailable
}

func (driver *Driver) setFullscreen(fullscreen, span bool, id string) error {
	if driver.closed {
		return fmt.Errorf("app: driver is closed")
	}
	if err := driver.Pump(); err != nil {
		return err
	}
	driver.fullscreenTarget = fullscreen
	driver.fullscreenSpanTarget, driver.fullscreenDisplayTarget = span, id
	if driver.fullscreenChanging {
		return nil
	}
	driver.fullscreenChanging = true
	defer func() { driver.fullscreenChanging = false }()
	for driver.fullscreen != driver.fullscreenTarget {
		driver.fullscreenSpan, driver.fullscreenDisplay = driver.fullscreenSpanTarget, driver.fullscreenDisplayTarget
		if err := driver.transitionFullscreen(driver.fullscreenTarget); err != nil {
			return err
		}
	}
	// A window already fullscreen changes between one monitor and all of them
	// without leaving, and without replacing the placement restored on exit.
	if driver.fullscreen && (driver.fullscreenSpan != driver.fullscreenSpanTarget || driver.fullscreenDisplay != driver.fullscreenDisplayTarget) {
		driver.fullscreenSpan, driver.fullscreenDisplay = driver.fullscreenSpanTarget, driver.fullscreenDisplayTarget
		return driver.applyFullscreenFrame(driver.fullscreenBounds())
	}
	return nil
}

func (driver *Driver) transitionFullscreen(fullscreen bool) error {
	if driver.fullscreen == fullscreen {
		return nil
	}
	bounds := driver.fullscreenRestore
	if fullscreen {
		driver.fullscreenRestore = driver.Frame()
		bounds = driver.fullscreenBounds()
	}
	driver.fullscreen = fullscreen
	driver.painter.fullscreen = fullscreen
	if driver.config.OnFullscreen != nil {
		driver.config.OnFullscreen(fullscreen)
	}
	err := driver.applyFullscreenFrame(bounds)
	if err == nil && !fullscreen && driver.config.OnFrameChange != nil {
		driver.config.OnFrameChange(driver.Frame())
	}
	return err
}

func finiteFullscreenCoordinate(value float32) bool {
	return !math.IsNaN(float64(value)) && !math.IsInf(float64(value), 0)
}

func (driver *Driver) applyFullscreenFrame(bounds gfx.Rect) error {
	driver.origin = gfx.Point{X: bounds.X, Y: bounds.Y}
	driver.storeFrame(bounds)
	_, err := driver.painter.resize(platform.Size{Width: bounds.Width, Height: bounds.Height, Scale: driver.painter.scale})
	return err
}

// Fullscreen reports the state SetFullscreen last reported.
func (driver *Driver) Fullscreen() bool { return driver.fullscreen }

// displayScale is the simulated display's device pixels per logical pixel, 1
// while the driver has not been told one.
func (driver *Driver) displayScale() float32 {
	if driver.painter.scale > 0 {
		return driver.painter.scale
	}
	return 1
}
