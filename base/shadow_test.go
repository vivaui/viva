package base_test

import (
	"testing"

	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/gfx"
)

func TestBoxShadowsPaintOrderAndZeroWarmAllocs(t *testing.T) {
	var (
		view   base.View
		canvas gfx.Canvas
		theme  = gfx.LightTheme()
		bounds = gfx.Rect{Width: 320, Height: 200}
	)
	outer := gfx.BoxShadow{
		Style: gfx.ShadowStyle{OffsetY: 6, Blur: 12, Spread: 1},
		Color: gfx.Color{Alpha: 0.25},
	}
	inset := gfx.BoxShadow{
		Style: gfx.ShadowStyle{OffsetY: 2, Blur: 6, Spread: 1, Inset: true},
		Color: gfx.Color{Alpha: 0.35},
	}
	build := func(f *base.Frame) {
		f.Column().Size(120, 80).Radius(8).
			Background(gfx.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}).
			Border(1, gfx.Color{Alpha: 0.2}).
			Shadows(outer, inset).
			Children(func() {
				f.Slot().Size(20, 20).Background(gfx.Color{Blue: 1, Alpha: 1})
			})
	}

	canvas.Reset()
	view.Draw(&canvas, theme, bounds, build)
	shadows := canvas.Shadows()
	rects := canvas.Rectangles()
	triangles := canvas.Triangles()
	if len(shadows) != 2 {
		t.Fatalf("got %d shadows, want 2", len(shadows))
	}
	if shadows[0].Style.Inset {
		t.Fatalf("first shadow = %+v, want outer shadow", shadows[0])
	}
	if !shadows[1].Style.Inset {
		t.Fatalf("second shadow = %+v, want inset shadow", shadows[1])
	}
	if len(rects) < 2 {
		t.Fatalf("got %d rectangles, want background fill and child", len(rects))
	}
	fill := rects[0]
	child := rects[len(rects)-1]
	if !(shadows[0].Order < fill.Order) {
		t.Fatalf("outer shadow order %d must be before fill order %d", shadows[0].Order, fill.Order)
	}
	if !(fill.Order < shadows[1].Order) {
		t.Fatalf("inset shadow order %d must be after fill order %d", shadows[1].Order, fill.Order)
	}
	if !(shadows[1].Order < child.Order) {
		t.Fatalf("inset shadow order %d must be before child order %d", shadows[1].Order, child.Order)
	}
	if len(triangles) == 0 {
		t.Fatalf("got 0 triangles, want rounded border outline")
	}
	if !(shadows[1].Order < triangles[0].Order) {
		t.Fatalf("inset shadow order %d must be before border order %d", shadows[1].Order, triangles[0].Order)
	}

	// InsetShadow appends without dropping outer Shadows.
	canvas.Reset()
	view.Draw(&canvas, theme, bounds, func(f *base.Frame) {
		f.Column().Size(120, 80).Radius(8).
			Background(gfx.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}).
			Shadows(outer).
			InsetShadow(gfx.ShadowStyle{OffsetY: 3, Blur: 8}, gfx.Color{Alpha: 0.2}).
			InsetShadow(gfx.ShadowStyle{Spread: 1}, gfx.Color{Alpha: 0.4})
	})
	shadows = canvas.Shadows()
	if len(shadows) != 3 || shadows[0].Style.Inset || !shadows[1].Style.Inset || !shadows[2].Style.Inset {
		t.Fatalf("Shadows().InsetShadow().InsetShadow() produced %+v, want 1 outer then 2 inset", shadows)
	}

	// Non-tail InsetShadow on an earlier sibling must not corrupt the later sibling's layers.
	canvas.Reset()
	view.Draw(&canvas, theme, bounds, func(f *base.Frame) {
		a := f.Column().Size(40, 40).Shadows(outer)
		f.Column().Size(40, 40).Shadows(inset)
		a.InsetShadow(gfx.ShadowStyle{Spread: 2}, gfx.Color{Alpha: 0.5})
	})
	if len(canvas.Shadows()) != 3 {
		t.Fatalf("got %d shadows for interleaved siblings, want 3", len(canvas.Shadows()))
	}

	// Empty Shadows() on a plain node keeps Ext == 0 (preserving plainSurface/plainButton fast paths).
	var plainExt int32 = -1
	canvas.Reset()
	view.Draw(&canvas, theme, bounds, func(f *base.Frame) {
		box := f.Column().Size(40, 40).Shadows()
		plainExt = box.N().Ext
	})
	if plainExt != 0 {
		t.Fatalf("empty Shadows() on plain node allocated Ext=%d, want 0", plainExt)
	}
	if got := canvas.Shadows(); len(got) != 0 {
		t.Fatalf("empty Shadows() emitted %d shadows, want 0", len(got))
	}

	// Empty Shadows() clears previously configured custom shadows.
	canvas.Reset()
	view.Draw(&canvas, theme, bounds, func(f *base.Frame) {
		f.Column().Size(40, 40).Shadows(outer, inset).Shadows()
	})
	if got := canvas.Shadows(); len(got) != 0 {
		t.Fatalf("Shadows(outer, inset).Shadows() emitted %d shadows, want 0", len(got))
	}

	// Warm frame allocates 0.
	allocs := testing.AllocsPerRun(50, func() {
		canvas.Reset()
		view.Draw(&canvas, theme, bounds, build)
	})
	if allocs != 0 {
		t.Fatalf("warm paint with Box.Shadows allocated %g times, want 0", allocs)
	}
	emptyAllocs := testing.AllocsPerRun(50, func() {
		canvas.Reset()
		view.Draw(&canvas, theme, bounds, func(f *base.Frame) {
			f.Column().Size(40, 40).Shadows()
		})
	})
	if emptyAllocs != 0 {
		t.Fatalf("warm paint with empty Box.Shadows allocated %g times, want 0", emptyAllocs)
	}
}
