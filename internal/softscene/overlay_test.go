package softscene

import (
	"testing"

	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/raster"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

// noText is a Rasterizer for scenes whose labels are pictures: it never draws
// a glyph.
type noText struct{}

func (noText) Rasterize(label platform.TextLabel, scale float32, skip, width, height int, allowLCD bool, dst []byte) ([]byte, bool, error) {
	return nil, false, nil
}

func (noText) Spans() []Span { return nil }

func overlayPixel(t *testing.T, s *Scene, x, y int) []byte {
	t.Helper()
	offset := y*s.Canvas.Stride + x*4
	return s.Canvas.Pix[offset : offset+4]
}

// The platform's native editor is composited after the frame's content in its
// layer and before anything on a higher layer: a popover over the editor covers
// it, and the editor covers the page under it.
func TestOverlayDrawsAfterItsLayerAndUnderHigherLayers(t *testing.T) {
	clear := scene.Color{Alpha: 1}
	page := render.Rectangle{
		Bounds: scene.Rect{X: 0, Y: 0, Width: 20, Height: 20},
		Color:  scene.Color{Blue: 1, Alpha: 1},
		Layer:  0,
	}
	popover := render.Rectangle{
		Bounds: scene.Rect{X: 10, Y: 0, Width: 10, Height: 20},
		Color:  scene.Color{Green: 1, Alpha: 1},
		Layer:  1,
	}
	s, err := New(noText{}, 20, 20, 1, clear, []render.Rectangle{page, popover}, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.Paint()

	red := make([]byte, 10*10*4)
	for i := 0; i < len(red); i += 4 {
		red[i+2], red[i+3] = 255, 255 // premultiplied BGRA: red
	}
	s.SetOverlay(raster.Label{
		Pix: red, Stride: 10 * 4, Width: 10, Height: 10,
		X: 5, Y: 5, Layer: 0, ShapesBefore: ^uint32(0),
	}, true)
	s.Paint()

	if got := overlayPixel(t, s, 8, 8); got[2] != 255 || got[0] != 0 {
		t.Fatalf("page pixel under the editor = %v, want the editor's red", got)
	}
	if got := overlayPixel(t, s, 12, 8); got[1] != 255 || got[2] != 0 {
		t.Fatalf("pixel under the popover = %v, want the popover's green, not the editor", got)
	}

	s.SetOverlay(raster.Label{}, false)
	s.Paint()
	if got := overlayPixel(t, s, 8, 8); got[0] != 255 || got[2] != 0 {
		t.Fatalf("pixel after the editor left = %v, want the page's blue", got)
	}
}

func TestShrinkingSceneDropsRetiredPixels(t *testing.T) {
	bitmap := []byte{0, 0, 255, 255}
	label := platform.TextLabel{Width: 1, Height: 1, Bitmap: bitmap, BitmapWidth: 1, BitmapHeight: 1, BitmapStride: 4}
	s, err := New(noText{}, 8, 8, 1, scene.Color{Alpha: 1}, nil, []platform.TextLabel{label, label})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.Paint()
	if len(s.drawn) != 2 {
		t.Fatal("fixture failed to draw")
	}
	if err := s.setLabels(nil); err != nil {
		t.Fatal(err)
	}
	s.Paint()
	for _, old := range s.labels[:cap(s.labels)] {
		if old.label.Bitmap != nil || old.placed.Pix != nil || old.hasImage {
			t.Fatal("retained an image after removing its slot")
		}
	}
	for _, old := range s.drawn[:cap(s.drawn)] {
		if old.Pix != nil {
			t.Fatal("draw scratch kept retired pixels")
		}
	}
	if overlayPixel(t, s, 0, 0)[2] != 0 {
		t.Fatal("old image still visible")
	}
}
