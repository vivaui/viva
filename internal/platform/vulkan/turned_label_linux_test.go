//go:build linux && !android

package vulkan

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

// A turned line is drawn into the parallelogram of its quad, here one that runs down.
func TestVulkanTurnedLabelIsDrawnAlongItsQuad(t *testing.T) {
	offscreen := newTestOffscreen(t, 100, 100)
	pixels := renderScene(t, offscreen, nil, []platform.TextLabel{{
		Value: "x", X: 30, Y: 45, Width: 40, Height: 10, FontSize: 10, Color: platform.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1},
		HasQuad: true, Quad: [4]gfx.Point{{X: 55, Y: 30}, {X: 55, Y: 70}, {X: 45, Y: 30}, {X: 45, Y: 70}},
	}})
	if !isPainted(pixels, 50, 32) || !isPainted(pixels, 50, 68) || isPainted(pixels, 35, 50) || isPainted(pixels, 65, 50) {
		t.Errorf("top %v, bottom %v, left %v, right %v", isPainted(pixels, 50, 32), isPainted(pixels, 50, 68), isPainted(pixels, 35, 50), isPainted(pixels, 65, 50))
	}
}
