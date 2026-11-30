package linux

import (
	"slices"

	"github.com/vivaui/viva/internal/platform"
)

// The monitor list a window reports (platform.Monitor) and the monitor indices
// the window manager is asked to span (_NET_WM_FULLSCREEN_MONITORS). Both are
// worked out here from the monitors as the display server numbers them (RandR
// monitors on X11, GDK monitors under GTK), in the virtual screen's own
// coordinates: the first is the "monitor index" EWMH means, and the origin
// need not be the primary monitor's corner.

// primaryMonitorIndex is the monitor the desktop's origin is on: the one the
// server calls primary, else the one that holds the virtual screen's origin
// (an X server with no primary set), else the first. It is -1 for no monitors.
func primaryMonitorIndex(monitors []monitorGeometry) int {
	for index, monitor := range monitors {
		if monitor.Primary {
			return index
		}
	}
	for index, monitor := range monitors {
		if monitor.X <= 0 && monitor.Y <= 0 && monitor.X+monitor.Width > 0 && monitor.Y+monitor.Height > 0 {
			return index
		}
	}
	if len(monitors) == 0 {
		return -1
	}
	return 0
}

// listedMonitors converts the server's monitors to the list a window reports:
// device pixels with the primary monitor's top-left corner as the origin, the
// primary one first and the others from left to right, then top to bottom.
// scales are the monitors' device pixels per logical pixel, one each in the same order; a
// missing or non-positive one reads as 1.
func listedMonitors(monitors []monitorGeometry, scales []float32) []platform.Monitor {
	primary := primaryMonitorIndex(monitors)
	if primary < 0 {
		return nil
	}
	originX, originY := monitors[primary].X, monitors[primary].Y
	listed := make([]platform.Monitor, 0, len(monitors))
	for index, monitor := range monitors {
		scale := float32(1)
		if index < len(scales) && scales[index] > 0 {
			scale = scales[index]
		}
		listed = append(listed, platform.Monitor{
			X: monitor.X - originX, Y: monitor.Y - originY, Width: monitor.Width, Height: monitor.Height,
			Scale: scale, Primary: index == primary,
		})
	}
	// The primary monitor stays first; the others read left to right, then top to bottom.
	slices.SortStableFunc(listed, func(a, b platform.Monitor) int {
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
	return listed
}

// fullscreenEdges are the four monitors _NET_WM_FULLSCREEN_MONITORS names: the
// indices of the monitors whose top, bottom, left and right edges form the edges of the bounding
// box of all monitors, in the order the property gives them. A monitor with an empty size is
// not counted. ok is false when there is none.
func fullscreenEdges(monitors []monitorGeometry) (edges [4]uint32, ok bool) {
	top, bottom, left, right := -1, -1, -1, -1
	for index, monitor := range monitors {
		if monitor.Width <= 0 || monitor.Height <= 0 {
			continue
		}
		if top < 0 || monitor.Y < monitors[top].Y {
			top = index
		}
		if bottom < 0 || monitor.Y+monitor.Height > monitors[bottom].Y+monitors[bottom].Height {
			bottom = index
		}
		if left < 0 || monitor.X < monitors[left].X {
			left = index
		}
		if right < 0 || monitor.X+monitor.Width > monitors[right].X+monitors[right].Width {
			right = index
		}
	}
	if top < 0 {
		return edges, false
	}
	return [4]uint32{uint32(top), uint32(bottom), uint32(left), uint32(right)}, true
}

// singleMonitorEdges names one monitor four times: the window manager takes
// that as fullscreen on that monitor alone, the way to leave a span.
func singleMonitorEdges(index int) [4]uint32 {
	return [4]uint32{uint32(index), uint32(index), uint32(index), uint32(index)}
}

// monitorIndexAt is the index of the monitor that holds the point, else the
// primary one: where a window whose center is at (x, y) is shown.
func monitorIndexAt(monitors []monitorGeometry, x, y int) int {
	for index, monitor := range monitors {
		if x >= monitor.X && x < monitor.X+monitor.Width && y >= monitor.Y && y < monitor.Y+monitor.Height {
			return index
		}
	}
	return max(primaryMonitorIndex(monitors), 0)
}
