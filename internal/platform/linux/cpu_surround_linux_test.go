package linux

import (
	"bytes"
	"os"
	"testing"

	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/raster"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

func TestCPUWindowSolidSurround(t *testing.T) {
	if os.Getenv("VIVA_LINUX_XCB_SMOKE") == "" {
		t.Skip("requires X11")
	}
	t.Setenv("VIVA_SOFTWARE_RENDERING", "1")
	a := &linuxApplication{}
	defer a.closeAll()
	const width, height = 720, 480
	c, err := a.OpenWindow(platform.Config{Title: "Surround", Width: width, Height: height, WindowMode: platform.WindowTitled})
	if err != nil {
		t.Fatal(err)
	}
	state := c.(*nativeWindow).state
	waitExpose(t, state)
	r := state.renderer.(*cpuWindowRenderer)
	rects := []render.Rectangle{
		{Kind: scene.KindRectangle, Bounds: scene.Rect{Width: width, Height: height}, Color: scene.Color{Blue: 1, Alpha: 1}},
		{Kind: scene.KindRectangle, Bounds: scene.Rect{Width: width, Height: height}, Color: scene.Color{Green: .32, Alpha: 1}},
		{Kind: scene.KindRectangle, Bounds: scene.Rect{X: 14, Y: 60, Width: 130, Height: 50}, Color: scene.Color{Blue: .72, Alpha: .6}, Radius: 8},
	}
	label := platform.TextLabel{Value: "Hello 终端", X: 71, Y: 36, Width: 140, Height: 24, FontSize: 16, Color: platform.Color{Alpha: 1}}
	for i := range 5 {
		rects[1].Color.Red = float32(i) / 5
		rects[2].Bounds.X += 35
		if i == 1 {
			r.trimIdle()
		}
		if i == 2 {
			rects[1].Radius = 5
		}
		if i == 3 {
			rects[1].Radius = 0
		}
		if err := r.scene.Set(rects, []platform.TextLabel{label}); err != nil {
			t.Fatal(err)
		}
		_, _, ok := r.scene.SolidSurround()
		if ok != (i != 2) {
			t.Fatalf("frame %d foreground eligibility=%v", i, ok)
		}
		// Force BadGC on the fill only. The full fallback must repair the exterior.
		called := false
		orig := state.win.api.polyFillRectangle
		state.win.api.polyFillRectangle = func(c uintptr, d, gc, n uint32, b *xcbRectangle) xcbVoidCookie {
			called = true
			if i == 3 {
				gc = 0
			}
			return orig(c, d, gc, n, b)
		}
		shared := r.sharedCanvas != nil
		err := r.present()
		state.win.api.polyFillRectangle = orig
		if err != nil {
			t.Fatal(err)
		}
		if called != (shared && ok && r.depth == 24) {
			t.Fatalf("frame %d unexpected fill path %v", i, called)
		}
		want, err := newSoftScene(r.services, width, height, 1, platform.Color{}, rects, []platform.TextLabel{label})
		if err != nil {
			t.Fatal(err)
		}
		want.Paint()
		pix := readWindowPixels(t, state.win, 0, 0, width, height)
		for j := 0; j < len(want.Canvas.Pix); j += 4 {
			if !bytes.Equal(pix[j:j+3], want.Canvas.Pix[j:j+3]) {
				t.Fatalf("frame %d pixel %d differs: %v vs %v", i, j/4, pix[j:j+3], want.Canvas.Pix[j:j+3])
			}
		}
		want.Close()
	}
}

func BenchmarkCPUSolidSurround(b *testing.B) {
	s := &softScene{Canvas: raster.NewCanvas(1600, 900), Scale: 1, Rects: []render.Rectangle{
		{Kind: scene.KindRectangle, Bounds: scene.Rect{Width: 1600, Height: 900}, Color: scene.Color{Alpha: 1}},
		{Kind: scene.KindRectangle, Bounds: scene.Rect{X: 32, Y: 32, Width: 350, Height: 155}, Radius: 6},
	}}
	s.DamageAll()
	b.ReportAllocs()
	for b.Loop() {
		if _, _, ok := s.SolidSurround(); !ok {
			b.Fatal("missing foreground")
		}
	}
}
