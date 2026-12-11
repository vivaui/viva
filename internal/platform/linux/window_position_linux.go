//go:build !android

package linux

import (
	"encoding/binary"
	"fmt"
	"math"

	"github.com/vivaui/viva/internal/platform"
)

// SetPosition posts a logical content-origin move request to the X11 event
// loop. The window manager's later ConfigureNotify reports the frame granted.
func (window *nativeWindow) SetPosition(x, y int) error {
	if window == nil || window.closed.Load() {
		return fmt.Errorf("linux: window is closed")
	}
	if x < -32768 || x > 32767 || y < -32768 || y > 32767 {
		return fmt.Errorf("linux: invalid window position %d,%d", x, y)
	}
	window.state.win.postClientPosition(int32(x), int32(y))
	return nil
}

// positionScale uses the current display's coordinate projection to select the
// destination monitor, then converts the requested point at that monitor's scale.
func (win *window) positionScale(x, y int) float32 {
	scale := win.displayScale()
	if win.tracker == nil || len(win.tracker.monitors) < 2 {
		return scale
	}
	centerX := int(math.Round(float64(x)*float64(scale))) + int(win.width)/2
	centerY := int(math.Round(float64(y)*float64(scale))) + int(win.height)/2
	monitor, ok := notificationMonitorAt(win.tracker.monitors, centerX, centerY)
	if !ok {
		return scale
	}
	if targetScale := win.tracker.scaleOf(monitor); targetScale > 0 {
		return targetScale
	}
	return scale
}

func (state *linuxWindowState) positionFrameExtents() [4]uint32 {
	win := state.win
	if state.config.WindowMode != platform.WindowTitled || win.tracker == nil {
		return [4]uint32{}
	}
	atom, err := win.api.atom(win.connection, "_NET_FRAME_EXTENTS")
	if err != nil {
		return [4]uint32{}
	}
	data, ok := win.tracker.property(win.id, atom, xcbAtomCardinal)
	if !ok || len(data) < 16 {
		return [4]uint32{}
	}
	var extents [4]uint32
	for index := range extents {
		extents[index] = binary.LittleEndian.Uint32(data[index*4:])
	}
	return extents
}

func positionCoordinates(x, y int, scale float32, margin int, extents [4]uint32) (int16, int16) {
	px := int(math.Round(float64(x)*float64(scale))) - margin - int(extents[0])
	py := int(math.Round(float64(y)*float64(scale))) - margin - int(extents[2])
	return clampInt16(px), clampInt16(py)
}

var _ platform.WindowPositioner = (*nativeWindow)(nil)
