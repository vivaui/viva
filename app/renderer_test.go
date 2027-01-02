//go:build darwin || windows || linux

package app

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

func TestRendererReachesWindow(t *testing.T) {
	if (Config{}).Renderer != RendererAuto {
		t.Fatal("zero config must select Auto")
	}
	if _, err := (Config{Renderer: 255}).normalize(); err == nil {
		t.Fatal("invalid renderer accepted")
	}
	for _, mode := range []Renderer{RendererAuto, RendererCPU, RendererGPU} {
		c, err := (Config{Renderer: mode}).normalize()
		if err != nil {
			t.Fatal(err)
		}
		painter, err := newPainter(&gfx.Canvas{}, &c)
		if err != nil {
			t.Fatal(err)
		}
		native, frames := nativeWindowConfig(&c, painter)
		if frames != nil {
			frames.stop()
		}
		if native.Renderer != platform.Renderer(mode) {
			t.Fatalf("mode %d became %d", mode, native.Renderer)
		}
	}
}
