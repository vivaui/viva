package base

import (
	"fmt"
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

// batchEngine measures many lines at once, as Windows does on several threads.
type batchEngine struct {
	countingEngine
	batches, batched int
}

func (engine *batchEngine) Widths(widths []float32, values []string, size, weight float32, italic bool) {
	engine.batches++
	engine.batched += len(values)
	for i, value := range values {
		widths[i] = engine.cellEngine.Width(value, size, weight)
	}
}

// A long page's first layout measures its new lines together, lays them out
// where measuring them one by one does, and later layouts measure none.
func TestALongPageMeasuresItsNewLinesTogether(t *testing.T) {
	view := func() {
		Scroll().Fill().Children(func() {
			for i := range 1000 {
				KeyInt(i)
				Row().Children(func() {
					Text(fmt.Sprintf("line %d of the page", i))
					Text("ok")
					Text(fmt.Sprintf("tilted %d", i)).Italic()
				})
			}
		})
	}
	paint := func(engine gfx.TextEngine) []gfx.Text {
		canvas := new(gfx.Canvas)
		canvas.SetTextEngine(engine)
		page := NewPage(PageConfig{View: view})
		for range 3 {
			canvas.Reset()
			canvas.BeginFrame()
			page.Paint(canvas, Size{Width: 400, Height: 300})
			canvas.EndFrame()
		}
		return canvas.Texts()
	}
	single := &countingEngine{widths: map[string]int{}}
	batch := &batchEngine{countingEngine: countingEngine{widths: map[string]int{}}}
	want, got := paint(single), paint(batch)
	if batch.batches != 1 || batch.batched < 1900 {
		t.Fatalf("%d batches of %d lines, want one of the page's new lines", batch.batches, batch.batched)
	}
	measured := 0
	for _, n := range batch.widths {
		measured += n
	}
	if measured > 2*prefetchMisses {
		t.Fatalf("%d lines were measured one at a time beside the batch", measured)
	}
	if len(got) != len(want) {
		t.Fatalf("%d texts drawn, %d without measuring together", len(got), len(want))
	}
	for i := range want {
		if got[i].Value != want[i].Value || got[i].Bounds != want[i].Bounds {
			t.Fatalf("text %d is %q at %v, measured one by one %q at %v", i, got[i].Value, got[i].Bounds, want[i].Value, want[i].Bounds)
		}
	}
}
