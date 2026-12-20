package base

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestBaselineDemandFollowsNestedAlignment(t *testing.T) {
	canvas := testCanvas()
	var view View
	for _, align := range []Align{Center, Baseline, Center, Baseline} {
		canvas.Reset()
		f := view.Begin(canvas, gfx.LightTheme(), gfx.Rect{Width: 400, Height: 120})
		var sibling, label Box
		f.Row().Items(align).Children(func() {
			sibling = f.Text("A").FontSize(22)
			f.Column().Children(func() {
				f.Row()
				f.Row().Children(func() { label = f.Text("B").FontSize(14) })
			})
		})
		f.End()
		if align == Baseline {
			line := func(b Box, size float32) float32 { return canvas.LabelBaseline(b.Rect(), gfx.TextStyle{Size: size}) }
			if delta := line(sibling, 22) - line(label, 14); delta < -0.01 || delta > 0.01 {
				t.Fatalf("nested baseline delta %g", delta)
			}
		} else if label.N().Baseline != 0 {
			t.Fatal("measured a baseline with no alignment consumer")
		}
	}
}

func TestFrameReleasesLargeCullRuns(t *testing.T) {
	var view View
	canvas := testCanvas()
	for _, count := range []int{9000, runMin, 2, runMin} {
		canvas.Reset()
		f := view.Begin(canvas, gfx.LightTheme(), gfx.Rect{Width: 400, Height: 200})
		column := f.Column().Children(func() {
			for range count {
				f.Text("x").Height(18)
			}
		})
		f.End()
		if (f.runOf(column.i) != nil) != (count >= runMin) {
			t.Fatalf("run at %d", count)
		}
		t.Logf("%d rows, cull cap %d, run cap %d", count, cap(f.cull), cap(f.runChildren))
		if count <= runMin && (cap(f.cull) > 4096 || cap(f.runChildren) > 4096) {
			t.Fatal("large culling buffers outlived their rows")
		}
	}
}
