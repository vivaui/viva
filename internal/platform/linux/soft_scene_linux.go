//go:build !android

package linux

import (
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
	"github.com/vivaui/viva/internal/softscene"
)

// softScene is the retained scene of a window drawn by the CPU (ADR 0064), with
// the text drawn by the platform's Pango: shared with the other platforms whose
// windows are drawn by the CPU rasterizer.
type softScene = softscene.Scene

// newSoftScene makes a scene for a canvas of the given device size. rectangles
// and labels are the window's first content.
func newSoftScene(services *textServices, width, height int, scale float32, clear platform.Color, rectangles []render.Rectangle, labels []platform.TextLabel) (*softScene, error) {
	return softscene.New(linuxTextRasterizer{services}, width, height, scale,
		scene.Color{Red: float32(clear.Red), Green: float32(clear.Green), Blue: float32(clear.Blue), Alpha: float32(clear.Alpha)},
		rectangles, labels)
}

// linuxTextRasterizer gives the shared scene the glyphs Pango draws.
type linuxTextRasterizer struct{ services *textServices }

func (r linuxTextRasterizer) Rasterize(label platform.TextLabel, scale float32, skip, width, height int, allowLCD bool, dst []byte) ([]byte, bool, error) {
	return r.services.rasterizeWindow(label, scale, skip, width, height, allowLCD, dst)
}

func (r linuxTextRasterizer) Spans() []softscene.Span {
	spans := r.services.spans
	out := make([]softscene.Span, len(spans))
	for index, span := range spans {
		out[index] = softscene.Span{Left: span.Left, Right: span.Right, Color: span.Color}
	}
	return out
}
