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

func TestFixedLabelRowMatchesFlexAcrossFrames(t *testing.T) {
	var fast, general View
	type geom struct {
		rect      Rect
		pref, raw [2]float32
		basis     float32
	}
	for step := range 96 {
		draw := func(view *View, force bool) ([]geom, []gfx.Text) {
			canvas := testCanvas()
			f := view.Begin(canvas, gfx.LightTheme(), Rect{X: float32(step/24) * 0.7, Y: 0.25, Width: 210, Height: 80})
			r := f.Row().Height(31).Gap(float32(step/12%2) * 1.3)
			r.Children(func() {
				for i := range 5 + step%2 {
					col := f.Column().Width(51.1).Shrink(0).PadSides(1, 2.5, 0, 3)
					if force {
						f.Extra(col.i)
					}
					if i == 2 {
						col.Width(float32(step%6)*10.3).MaxWidth(43).PadSides(0.25, float32(step%3), 1.5, 4)
					}
					if i == 4 {
						switch step % 12 {
						case 8:
							col.Shrink(1)
						case 9:
							col.Self(Baseline)
						case 10:
							col.Height(15)
						case 11:
							col.MarginSides(0, 1, 2, 3)
						}
					}
					col.Children(func() { f.Text([]string{"small", "longer 文本"}[(step+i)%2]) })
				}
			})
			f.End()
			if r.N().fixedLabels != (!force && step%12 < 8) {
				t.Fatalf("step %d, general %v: unexpected row path", step, force)
			}
			var boxes []geom
			for _, n := range f.Nodes {
				boxes = append(boxes, geom{n.Rect, n.Pref, n.Raw, n.Base})
			}
			return boxes, canvas.Texts()
		}
		a, x := draw(&fast, false)
		b, y := draw(&general, true)
		if !slices.Equal(a, b) || !slices.Equal(x, y) {
			t.Fatalf("step %d: layout differs: %v vs %v", step, a, b)
		}
	}
}

func TestFixedLabelPaintMatchesGeneralPath(t *testing.T) {
	for step := range 32 {
		draw := func(force bool) ([]gfx.Text, []gfx.Rectangle) {
			var view View
			canvas := testCanvas()
			canvas.Clip(Rect{X: float32(step/8) * 58, Y: 2, Width: 108, Height: 27})
			f := view.Begin(canvas, gfx.LightTheme(), Rect{Width: 400, Height: 80})
			r := f.Row().Height(32)
			r.Children(func() {
				for col := range 7 {
					b := f.Column().Width(54).Shrink(0).PadSides(0, 2, 0, 3)
					if force {
						f.Extra(b.i)
					}
					b.Children(func() {
						text := f.Text([]string{"short", "مرحبا", "text that will be clipped", ""}[(col+step)%4])
						if col == 3 {
							switch step % 8 {
							case 1:
								b.Background(f.Palette.Primary)
							case 2:
								b.Clip()
							case 3:
								b.Disabled(true)
							case 4:
								text.Background(f.Palette.Primary)
							case 5:
								text.TextEnd().Italic()
							case 6:
								text.Color(f.Palette.Primary)
							case 7:
								text.Border(1, f.Palette.Foreground)
							}
						}
					})
				}
			})
			f.End()
			if r.N().fixedLabels != (!force && step%8 != 7) {
				t.Fatalf("step %d: unexpected layout path", step)
			}
			return canvas.Texts(), canvas.Rectangles()
		}
		a, b := draw(false)
		x, y := draw(true)
		if !slices.Equal(a, x) || !slices.Equal(b, y) {
			t.Fatalf("step %d: label or decoration mismatch", step)
		}
	}
}

func TestFixedControlRowMatchesFlex(t *testing.T) {
	type result struct {
		row, leaf Rect
		pref, raw [2]float32
		basis     float32
	}
	for i := range 144 {
		draw := func(force bool) (result, bool) {
			var v View
			c := testCanvas()
			f := v.Begin(c, gfx.LightTheme(), Rect{X: 0.25, Y: -0.75, Width: float32(i + 6), Height: 100})
			var leaf Box
			parent := f.Row().PadSides(0.5, 2, 1, 2.75).MinWidth(11).MaxHeight(45)
			if force {
				f.Extra(parent.i)
			}
			parent.Children(func() {
				leaf = f.Slot().Size(float32(i%30), float32(i%57)).MinWidth(7).MaxHeight(43)
				switch i % 6 {
				case 1:
					leaf.Self(Center)
				case 2:
					leaf.Shrink(1)
				case 3:
					leaf.Grow(1)
				case 4:
					leaf.WidthPercent(50)
				case 5:
					leaf.Margin(3)
				}
			})
			f.End()
			return result{parent.Rect(), leaf.Rect(), parent.N().Pref, parent.N().Raw, leaf.N().Base}, parent.N().fixedLeaf
		}
		got, fast := draw(false)
		want, _ := draw(true)
		if got != want || fast != (i%6 == 0) {
			t.Fatalf("step %d: fast %v, got %+v, want %+v", i, fast, got, want)
		}
	}
}
