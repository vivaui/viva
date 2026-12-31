package base

import (
	"testing"
	"unsafe"

	"github.com/vivaui/viva/gfx"
)

func TestTabularNumsPropagatesToPaintedLabel(t *testing.T) {
	var view View
	var canvas gfx.Canvas
	canvas.SetTree(&tree)
	canvas.SetTextEngine(gfx.ReferenceTextEngine())
	var propBox, tabBox Box
	f := view.Begin(&canvas, gfx.LightTheme(), gfx.Rect{Width: 400, Height: 200})
	f.Row().Children(func() {
		propBox = f.Text("11111").FontSize(14)
		tabBox = f.Text("11111").FontSize(14).TabularNums()
	})
	f.End()
	texts := canvas.Texts()
	if len(texts) != 2 {
		t.Fatalf("painted %d labels, want 2", len(texts))
	}
	if texts[0].Style.TabularNums {
		t.Fatal("default Text unexpectedly has TabularNums set")
	}
	if !texts[1].Style.TabularNums {
		t.Fatal("Box.TabularNums did not propagate to Label TextStyle.TabularNums")
	}
	if !(tabBox.Rect().Width > propBox.Rect().Width) {
		t.Fatalf("tabular box width %v should exceed proportional width %v for 11111", tabBox.Rect().Width, propBox.Rect().Width)
	}
}

func TestTabularNumsInvalidatesWrapCache(t *testing.T) {
	var view View
	var canvas gfx.Canvas
	canvas.SetTree(&tree)
	canvas.SetTextEngine(gfx.ReferenceTextEngine())
	const text = "11111"
	wProp := canvas.TextWidthStyle(text, gfx.TextStyle{Size: 14})
	wTab := canvas.TextWidthStyle(text, gfx.TextStyle{Size: 14, TabularNums: true})
	wrapWidth := (wProp + wTab) / 2
	declare := func(tabular bool) []gfx.Text {
		canvas.Reset()
		f := view.Begin(&canvas, gfx.LightTheme(), gfx.Rect{Width: wrapWidth, Height: 200})
		f.Column().Children(func() {
			box := f.Wrap(text).FontSize(14)
			if tabular {
				box.TabularNums()
			}
		})
		f.End()
		return append([]gfx.Text(nil), canvas.Texts()...)
	}
	propLines := declare(false)
	tabLines := declare(true)
	if len(propLines) != 1 {
		t.Fatalf("proportional lines = %d, want 1", len(propLines))
	}
	if len(tabLines) < 2 {
		t.Fatalf("tabular lines = %d, want >= 2 (wrapCache must invalidate on TabularNums change)", len(tabLines))
	}
	for i, line := range tabLines {
		if !line.Style.TabularNums {
			t.Fatalf("wrapped line %d missing TabularNums", i)
		}
	}
}

func TestTabularNumsWarmPaintAllocatesNothing(t *testing.T) {
	var view View
	var canvas gfx.Canvas
	canvas.SetTree(&tree)
	canvas.SetTextEngine(gfx.ReferenceTextEngine())
	run := func() {
		canvas.Reset()
		f := view.Begin(&canvas, gfx.LightTheme(), gfx.Rect{Width: 400, Height: 200})
		f.Column().Children(func() {
			f.Text("12345.67").FontSize(14).TabularNums()
		})
		f.End()
	}
	run()
	if allocs := testing.AllocsPerRun(50, run); allocs != 0 {
		t.Fatalf("warm paint with TabularNums allocated %v times", allocs)
	}
}

func TestTabularNumsCombinesWithFontFaceAndFixedWidthNaturalText(t *testing.T) {
	var view View
	var canvas gfx.Canvas
	canvas.SetTree(&tree)
	canvas.SetTextEngine(gfx.ReferenceTextEngine())
	face := gfx.FontFamily("Test Sans")
	f := view.Begin(&canvas, gfx.LightTheme(), gfx.Rect{Width: 400, Height: 200})
	f.Column().Children(func() {
		f.Text("11111").FontSize(14).FontFace(face).TabularNums()
	})
	f.End()
	texts := canvas.Texts()
	if len(texts) != 1 || texts[0].Style.Face != face || !texts[0].Style.TabularNums {
		t.Fatalf("combined FontFace+TabularNums painted %+v, want Face=%v TabularNums=true", texts, face)
	}

	const digits = "11111"
	wProp := canvas.TextWidthStyle(digits, gfx.TextStyle{Size: 14})
	wTab := canvas.TextWidthStyle(digits, gfx.TextStyle{Size: 14, TabularNums: true})
	midWidth := (wProp + wTab) / 2
	clips := func(tabular bool) bool {
		canvas.Reset()
		f := view.Begin(&canvas, gfx.LightTheme(), gfx.Rect{Width: 400, Height: 200})
		f.Column().Children(func() {
			box := f.Text(digits).Width(midWidth).FontSize(14)
			if tabular {
				box.TabularNums()
			}
		})
		f.End()
		return len(canvas.Texts()) == 1 && canvas.Texts()[0].HasClip
	}
	if clips(false) {
		t.Fatalf("fixed-width proportional text clipped at width %v (prop=%v tab=%v)", midWidth, wProp, wTab)
	}
	if !clips(true) {
		t.Fatalf("fixed-width tabular text did not clip at width %v (prop=%v tab=%v)", midWidth, wProp, wTab)
	}
	if unsafe.Sizeof(uintptr(0)) == 8 && unsafe.Sizeof(Node{}) != 384 {
		t.Fatalf("Node size = %d bytes, want 384", unsafe.Sizeof(Node{}))
	}
}
