package softscene

import (
	"testing"

	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/raster"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

func TestSolidSurroundMatchesRaster(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 2} {
		const w, h = 560, 420
		rects := []render.Rectangle{
			{Kind: scene.KindRectangle, Bounds: scene.Rect{Width: 600, Height: 500}, Color: scene.Color{Red: 1, Alpha: 1}},
			{Kind: scene.KindRectangle, Bounds: scene.Rect{Width: 600, Height: 500}, Color: scene.Color{Red: .3, Green: .5, Blue: .777, Alpha: 1}},
			{Kind: scene.KindShadow, Bounds: scene.Rect{X: 31.25, Y: 61, Width: 32, Height: 32}, Color: scene.Color{Alpha: .4}, Radius: 8},
			{Kind: scene.KindRectangle, Bounds: scene.Rect{X: 120.5, Y: 42, Width: 44, Height: 19.2}, Color: scene.Color{Red: .6, Alpha: .8}, Layer: 1},
		}
		rects[2].Shadow.Blur = 3
		rects[2].Shadow.OffsetY = 9
		labels := scrollingLabels(1, 2)
		s, err := New(new(rowRasterizer), w, h, scale, scene.Color{}, rects, labels)
		if err != nil {
			t.Fatal(err)
		}
		color, box, ok := s.SolidSurround()
		if !ok {
			t.Fatal("full repaint did not split")
		}
		s.Paint()
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				if x >= box.Left && x < box.Right && y >= box.Top && y < box.Bottom {
					continue
				}
				buf := s.Canvas.Pix[y*s.Canvas.Stride+x*4:]
				pix := uint32(buf[0]) | uint32(buf[1])<<8 | uint32(buf[2])<<16 | uint32(buf[3])<<24
				if pix != color {
					t.Fatalf("scale %v pixel %d,%d outside %v: %#x want %#x", scale, x, y, box, pix, color)
				}
			}
		}
		check := func(reason string) {
			t.Helper()
			if _, _, ok := s.SolidSurround(); ok {
				t.Fatalf("split %s", reason)
			}
		}
		check("empty damage")
		s.Damage.Set(render.Scissor{Right: 40, Bottom: 50})
		check("partial damage")
		s.DamageAll()
		s.SetOverlay(raster.Label{}, true)
		check("overlay")
		s.SetOverlay(raster.Label{}, false)
		s.Views = []platform.NativeView{{}}
		check("native view")
		s.Views = nil
		s.labels[0].placed.HasQuad = true
		check("warped label")
		s.labels[0].placed.HasQuad = false
		s.Rects = s.Rects[1:]
		s.Rects[0].Color.Alpha = .8
		check("transparency")
		s.Rects[0].Color.Alpha = 1
		s.Rects[0].Clipped = true
		s.Rects[0].Clip = scene.Rect{Width: 200, Height: 100}
		check("clipped background")
		s.Rects[0].Clipped = false
		s.Rects[0].Radius = 12
		check("rounded background")
		s.Rects[0].Radius = 0
		s.Rects[0].Layer = 1
		check("elevated layer")
		s.Close()
	}
}
