package base

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

// countingEngine counts what the page asks the platform's text engine.
type countingEngine struct {
	cellEngine
	widths map[string]int
}

func (engine *countingEngine) Width(value string, size, weight float32) float32 {
	engine.widths[value]++
	return engine.cellEngine.Width(value, size, weight)
}

// A line of a width the caller fixed is measured only where it is drawn, and is
// still cut there when it does not fit.
func TestFixedWidthLinesAreMeasuredWhereTheyAreDrawn(t *testing.T) {
	canvas := new(gfx.Canvas)
	engine := &countingEngine{widths: map[string]int{}}
	canvas.SetTextEngine(engine)
	page := NewPage(PageConfig{View: func() {
		Scroll().Height(100).Children(func() {
			Text("shown and far too long for its room").Width(40)
			Row().Height(500)
			Text("out of sight").Width(40)
		})
	}})
	canvas.Reset()
	canvas.BeginFrame()
	page.Paint(canvas, Size{Width: 300, Height: 200})
	canvas.EndFrame()
	if engine.widths["out of sight"] != 0 {
		t.Error("a line out of sight was measured although its width is given")
	}
	for _, text := range canvas.Texts() {
		if text.Value == "shown and far too long for its room" {
			if !text.HasClip || text.ClipOf.Width > 40 {
				t.Errorf("the line is not cut at its width: %+v", text)
			}
			return
		}
	}
	t.Fatal("the line in sight was not painted")
}
