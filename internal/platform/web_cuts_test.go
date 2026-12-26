package platform

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

func TestOnlyWhatLiesOverTheViewIsCutAndItIsJoined(t *testing.T) {
	view := NativeView{ID: 1, Layer: 1, Bounds: gfx.Rect{Y: 40, Width: 400, Height: 300}, Covers: []gfx.Rect{{X: 300, Y: 300, Width: 500, Height: 500}}}
	rect := func(x, y, w, h float32, layer uint16, kind scene.Kind) render.Rectangle {
		return render.Rectangle{Kind: kind, Layer: layer, Bounds: scene.Rect{X: x, Y: y, Width: w, Height: h}, Color: scene.Color{Alpha: 1}}
	}
	rects := []render.Rectangle{
		rect(0, 0, 400, 340, 1, scene.KindRectangle),    // the page's own layer: under the view
		rect(100, 60, 100, 50, 2, scene.KindRectangle),  // a menu: a cut
		rect(100, 110, 100, 30, 2, scene.KindRectangle), // its next row touches it: one cut
		rect(100, 60, 130, 90, 3, scene.KindShadow),     // a shadow has no edge to cut at
	}
	labels := []TextLabel{{X: 110, Y: 70, Width: 60, Height: 14, Layer: 2}, {X: 0, Y: 0, Width: 50, Height: 20, Layer: 5}} // the second is outside the view
	cuts := NativeCuts(view, rects, labels, nil)
	want := []gfx.Rect{{X: 100, Y: 60, Width: 100, Height: 80}}
	if len(cuts) != len(want) || cuts[0] != want[0] {
		t.Fatalf("cuts = %v, want %v", cuts, want)
	}
	covers := NativeCovers(view, nil)
	if len(covers) != 1 || covers[0] != (gfx.Rect{X: 300, Y: 300, Width: 100, Height: 40}) {
		t.Fatalf("covers = %v, a cover is cut to the view", covers)
	}
}

func TestNativeCutKeepsOnlyAnOutlineThatContainsAllItsPaint(t *testing.T) {
	view := NativeView{Bounds: gfx.Rect{Y: 50, Width: 400, Height: 250}}
	card := render.Rectangle{Bounds: scene.Rect{X: 40, Y: 20, Width: 120, Height: 100}, Radius: 12, Layer: 1, Color: scene.Color{Alpha: 1}}
	fill, square, corner, clipped, next := card, card, card, card, card
	fill.Bounds, fill.Radius = scene.Rect{X: 41, Y: 21, Width: 118, Height: 98}, 11
	square.Radius = 0
	corner.Bounds, corner.Radius = scene.Rect{X: 40, Y: 100, Width: 20, Height: 20}, 0
	clipped.Clipped, clipped.Clip = true, scene.Rect{X: 80, Width: 100, Height: 200}
	next.Bounds.X = 160
	round := gfx.Clip{Bounds: gfx.Rect(card.Bounds), Radius: 12}
	cut := gfx.Rect{X: 40, Y: 50, Width: 120, Height: 70}
	var masks []gfx.Clip
	for _, test := range []struct {
		name  string
		rects []render.Rectangle
		want  gfx.Clip
	}{
		{"border", []render.Rectangle{card, fill}, round},
		{"background last", []render.Rectangle{fill, card}, round},
		{"square behind", []render.Rectangle{square, card}, gfx.Clip{Bounds: cut}},
		{"square over corner", []render.Rectangle{card, corner}, gfx.Clip{Bounds: cut}},
		{"clipped", []render.Rectangle{clipped}, gfx.Clip{Bounds: gfx.Rect{X: 80, Y: 50, Width: 80, Height: 70}}},
		{"touching", []render.Rectangle{card, next}, gfx.Clip{Bounds: gfx.Rect{X: 40, Y: 50, Width: 240, Height: 70}}},
	} {
		labels := []TextLabel{{X: 90, Y: 70, Width: 40, Height: 14, Layer: 2}}
		cuts := NativeCutsWithMasks(view, test.rects, labels, nil, &masks)
		if len(masks) != 1 || masks[0] != test.want || len(cuts) != 1 || cuts[0] != intersectRect(test.want.Bounds, view.Bounds) {
			t.Errorf("%s: cuts %v with masks %v, want shape %v", test.name, cuts, masks, test.want)
		}
	}
}
