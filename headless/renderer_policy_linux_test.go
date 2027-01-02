//go:build linux && !android

package headless

import (
	"errors"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/internal/platform/linux"
	"github.com/vivaui/viva/internal/platform/vulkan"
)

func TestRendererPolicyScreenshots(t *testing.T) {
	t.Setenv("VIVA_SOFTWARE_RENDERING", "1")
	frame := app.Snapshot{Width: 24, Height: 16, Clear: app.Color{Red: 1, Alpha: 1}}
	for _, mode := range []app.Renderer{app.RendererAuto, app.RendererCPU, app.RendererGPU} {
		r := newRenderer(app.Config{Renderer: mode})
		defer r.close()
		img, err := r.render(frame, 1)
		if mode == app.RendererGPU && vulkan.DeviceIsSoftware() {
			if !errors.Is(err, app.ErrNoGraphics) || r.offscreen != nil {
				t.Fatalf("hardware required: %T %v", r.offscreen, err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if _, cpu := r.offscreen.(*linux.CPUOffscreen); cpu != (mode != app.RendererGPU) || img.Pix[0] != 255 {
			t.Fatalf("mode %d: %T, pixel %v", mode, r.offscreen, img.Pix[:4])
		}
	}
}
