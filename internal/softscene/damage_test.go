package softscene

import (
	"bytes"
	"testing"

	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/raster"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

func damageTestScene(t *testing.T, rects []render.Rectangle) *Scene {
	t.Helper()
	s, err := New(noText{}, 400, 300, 1, scene.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}, rects, nil)
	if err != nil {
		t.Fatal(err)
	}
	s.Paint()
	return s
}

func paintedArea(rects []render.Scissor) int {
	total := 0
	for _, box := range rects {
		total += (box.Right - box.Left) * (box.Bottom - box.Top)
	}
	return total
}

// A caret in the content and a clock in a corner that change in one frame
// repaint their own pixels, not the box around both, and the canvas ends as a
// full paint of the new scene would leave it.
func TestDistantChangesRepaintOnlyTheirAreas(t *testing.T) {
	background := render.Rectangle{Bounds: scene.Rect{Width: 400, Height: 300}, Color: scene.Color{Red: 0.9, Green: 0.9, Blue: 0.9, Alpha: 1}}
	caret := render.Rectangle{Bounds: scene.Rect{X: 40, Y: 250, Width: 2, Height: 16}, Color: scene.Color{Alpha: 1}}
	clock := render.Rectangle{Bounds: scene.Rect{X: 330, Y: 6, Width: 60, Height: 14}, Color: scene.Color{Blue: 1, Alpha: 1}}
	s := damageTestScene(t, []render.Rectangle{background, caret, clock})

	next := []render.Rectangle{background, caret, clock}
	next[1].Bounds.X = 48
	next[2].Color = scene.Color{Red: 1, Alpha: 1}
	if _, err := s.Apply(platform.Frame{Update: render.Update{First: 1, Count: 2}, Rectangles: next}); err != nil {
		t.Fatal(err)
	}
	painted := s.Paint()
	want := 0
	for _, instance := range []*render.Rectangle{&caret, &next[1], &next[2]} {
		want += paintedArea([]render.Scissor{raster.Box(instance, 1)})
	}
	if got := paintedArea(painted); len(painted) < 2 || got > want {
		t.Fatalf("a caret and a clock repainted %+v (%d pixels), want at most their boxes' %d pixels", painted, got, want)
	}
	whole := damageTestScene(t, next)
	if !bytes.Equal(s.Canvas.Pix, whole.Canvas.Pix) {
		t.Fatal("the partial repaint differs from a full paint of the new scene")
	}
}

// A change that covers most of the window repaints the window whole, as one
// rectangle.
func TestLargeDamageRepaintsTheWholeCanvas(t *testing.T) {
	background := render.Rectangle{Bounds: scene.Rect{Width: 400, Height: 300}, Color: scene.Color{Red: 0.9, Green: 0.9, Blue: 0.9, Alpha: 1}}
	panel := render.Rectangle{Bounds: scene.Rect{Width: 380, Height: 280}, Color: scene.Color{Green: 1, Alpha: 1}}
	s := damageTestScene(t, []render.Rectangle{background, panel})
	next := []render.Rectangle{background, panel}
	next[1].Color = scene.Color{Red: 1, Alpha: 1}
	if _, err := s.Apply(platform.Frame{Update: render.Update{First: 1, Count: 1}, Rectangles: next}); err != nil {
		t.Fatal(err)
	}
	if painted := s.Paint(); len(painted) != 1 || painted[0] != s.Canvas.Bounds() {
		t.Fatalf("a change over most of the window repainted %+v, want the whole canvas", painted)
	}
}

// A window whose caret and clock change every frame allocates nothing to track
// and paint the damage.
func TestSteadyDistantChangesAllocateNothing(t *testing.T) {
	background := render.Rectangle{Bounds: scene.Rect{Width: 400, Height: 300}, Color: scene.Color{Red: 0.9, Green: 0.9, Blue: 0.9, Alpha: 1}}
	caret := render.Rectangle{Bounds: scene.Rect{X: 40, Y: 250, Width: 2, Height: 16}, Color: scene.Color{Alpha: 1}}
	clock := render.Rectangle{Bounds: scene.Rect{X: 330, Y: 6, Width: 60, Height: 14}, Color: scene.Color{Blue: 1, Alpha: 1}}
	s := damageTestScene(t, []render.Rectangle{background, caret, clock})
	next := []render.Rectangle{background, caret, clock}
	frame := platform.Frame{Update: render.Update{First: 1, Count: 2}, Rectangles: next}
	step := 0
	if allocs := testing.AllocsPerRun(50, func() {
		step++
		next[1].Bounds.X = float32(40 + step%8)
		next[2].Color.Red = float32(step % 2)
		if _, err := s.Apply(frame); err != nil {
			t.Fatal(err)
		}
		s.Paint()
	}); allocs != 0 {
		t.Fatalf("%g allocations per frame, want 0", allocs)
	}
}
