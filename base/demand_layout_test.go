package base

import (
	"slices"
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

// Giving a column an empty extension forces general layout without
// changing the requested geometry or paint.
func TestSingleLabelColumnMatchesGeneralLayout(t *testing.T) {
	type result struct {
		col, label Rect
		natural    float32
		pref, raw  [2]float32
		texts      []gfx.Text
		fast       bool
	}
	for step := range 144 {
		draw := func(general bool) result {
			canvas := testCanvas()
			var view View
			f := view.Begin(canvas, gfx.LightTheme(), Rect{X: -0.75, Y: 3.5, Width: float32(60 + step), Height: 100})
			var col, label Box
			f.Row().Fill().Items([]Align{Auto, Baseline, Center}[step%3]).Children(func() {
				col = f.Column().PadSides(0.75, 4, 1.25, 6).MinHeight(17)
				if general {
					f.Extra(col.i)
				}
				switch step % 4 {
				case 0:
					col.Width(55.5).Shrink(0)
				case 1:
					col.WidthPercent(75)
				case 2:
					col.MinWidth(40).MaxWidth(84)
				}
				col.Children(func() {
					value := []string{"", "abcdef", "示例 العربية"}[step/4%3]
					label = f.Text(value).LineHeight(17.5)
					switch step / 12 {
					case 1:
						label.Pad(2)
					case 2:
						label.Italic().TextEnd()
					case 3:
						col.Height(41)
					case 4:
						label.Self(Stretch)
					case 5:
						label.MarginSides(1, 2, 3, 4)
					case 6:
						label.Height(12)
					case 7:
						label.Grow(1)
					case 8:
						label.Self(Center)
					case 9:
						col.Justify(End)
					case 10:
						label.MinWidth(70)
					case 11:
						label.N().Flags |= flagWrap
					}
				})
				f.Text("after")
			})
			f.End()
			n := &f.Nodes[label.i]
			return result{col.Rect(), label.Rect(), n.Natural, n.Pref, n.Raw, canvas.Texts(), n.singleLabel}
		}
		a, b := draw(false), draw(true)
		if b.fast || a.fast != (step < 60) || a.col != b.col || a.label != b.label || a.natural != b.natural || a.pref != b.pref || a.raw != b.raw || !slices.Equal(a.texts, b.texts) {
			t.Fatalf("step %d: got %+v, want %+v", step, a, b)
		}
	}
}
