// Package pixelgrid maps logical coordinates to device pixel boundaries.
package pixelgrid

import "math"

// Edge returns the nearest device pixel boundary. Multiply in float64 before
// rounding: at fractional scales a float32 product can round up to a half
// pixel and put a clip one pixel past a fill at the same logical coordinate.
func Edge(value, scale float32) float64 {
	return math.Floor(float64(value)*float64(scale) + 0.5)
}
