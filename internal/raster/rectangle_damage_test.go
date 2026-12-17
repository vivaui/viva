package raster

import (
	"testing"

	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

func rectangleDamageArea(region *Region) int { return region.Area() }

// Inserting a shape in the middle shifts later slots, but shapes matched by ID
// and unchanged do not damage; the inserted shape does.
func TestRectangleDamageSuffixSkipsShiftedShapes(t *testing.T) {
	rect := func(id scene.ID, x, y float32) render.Rectangle {
		return render.Rectangle{ID: id, Bounds: scene.Rect{X: x, Y: y, Width: 20, Height: 10}, Color: scene.Color{Alpha: 1}}
	}
	left, right := rect(1, 0, 0), rect(2, 100, 0)
	caret := rect(3, 40, 20)
	old := []render.Rectangle{left, right}
	next := []render.Rectangle{left, caret, right}
	var damage Region
	var scratch RectangleDamage
	scratch.AddSuffix(&damage, old, next, 1)
	if got, want := rectangleDamageArea(&damage), 20*10; got != want {
		t.Fatalf("inserting a shape damaged %d px, want the shape's %d px", got, want)
	}
}

// Swapping the painting order of overlapping shapes that kept their IDs can
// composite them differently, so the suffix is damaged rather than skipped.
func TestRectangleDamageSuffixDamagesReorderedShapes(t *testing.T) {
	first := render.Rectangle{ID: 1, Bounds: scene.Rect{X: 0, Y: 0, Width: 20, Height: 20}, Color: scene.Color{Red: 1, Alpha: 1}}
	second := render.Rectangle{ID: 2, Bounds: scene.Rect{X: 10, Y: 0, Width: 20, Height: 20}, Color: scene.Color{Blue: 1, Alpha: 1}}
	var damage Region
	var scratch RectangleDamage
	scratch.AddSuffix(&damage, []render.Rectangle{first, second}, []render.Rectangle{second, first}, 1)
	if damage.Area() == 0 {
		t.Fatal("reordered shapes damaged nothing")
	}
}
