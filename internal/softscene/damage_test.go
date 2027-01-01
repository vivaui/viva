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

// Inserting or removing a shape in the middle of the list shifts every later
// slot. The shifted shapes keep their ID and appearance, so only the inserted
// or removed shape repaints, and the canvas still matches a full paint. Empty
// zero-ID overlay rectangles, like a native text input's hidden caret, take no
// part.
func TestSuffixUpdateDamagesOnlyChangedShapes(t *testing.T) {
	rect := func(id scene.ID, x, y, width, height float32, color scene.Color) render.Rectangle {
		return render.Rectangle{ID: id, Bounds: scene.Rect{X: x, Y: y, Width: width, Height: height}, Color: color}
	}
	overlay := []render.Rectangle{{}, {}}
	white := scene.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}
	ink := scene.Color{Alpha: 1}
	background := rect(1, 0, 0, 400, 300, white)
	left := rect(2, 10, 10, 60, 30, ink)
	right := rect(3, 300, 200, 80, 40, ink)
	clock := rect(4, 320, 8, 60, 20, ink)
	base := append([]render.Rectangle{background, left, right, clock}, overlay...)
	caret := rect(5, 80, 40, 2, 16, ink)
	withCaret := append([]render.Rectangle{background, left, caret, right, clock}, overlay...)

	s := damageTestScene(t, base)
	if _, err := s.Apply(platform.Frame{Update: render.Update{First: 2, Count: len(withCaret) - 2}, Rectangles: withCaret}); err != nil {
		t.Fatal(err)
	}
	painted := s.Paint()
	want := paintedArea([]render.Scissor{raster.Box(&caret, 1)})
	if got := paintedArea(painted); got != want {
		t.Fatalf("inserting a caret repainted %+v (%d pixels), want only the caret's %d pixels", painted, got, want)
	}
	if whole := damageTestScene(t, withCaret); !bytes.Equal(s.Canvas.Pix, whole.Canvas.Pix) {
		t.Fatal("the partial repaint differs from a full paint after an insertion")
	}

	if _, err := s.Apply(platform.Frame{Update: render.Update{First: 2, Count: len(base) - 2, Shrink: true}, Rectangles: base}); err != nil {
		t.Fatal(err)
	}
	painted = s.Paint()
	if got := paintedArea(painted); got != want {
		t.Fatalf("removing a caret repainted %+v (%d pixels), want only the caret's %d pixels", painted, got, want)
	}
	if whole := damageTestScene(t, base); !bytes.Equal(s.Canvas.Pix, whole.Canvas.Pix) {
		t.Fatal("the partial repaint differs from a full paint after a removal")
	}
}

// Toggling a caret that is inserted and removed in the middle of the scene
// every frame allocates nothing to track and paint its damage.
func TestSteadySuffixToggleAllocatesNothing(t *testing.T) {
	rect := func(id scene.ID, x, y, width, height float32) render.Rectangle {
		return render.Rectangle{ID: id, Bounds: scene.Rect{X: x, Y: y, Width: width, Height: height}, Color: scene.Color{Alpha: 1}}
	}
	background := render.Rectangle{ID: 1, Bounds: scene.Rect{Width: 400, Height: 300}, Color: scene.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}}
	base := []render.Rectangle{background}
	for i := range 32 {
		base = append(base, rect(scene.ID(2+i), 10, float32(10+i*8), 100, 6))
	}
	caret := rect(scene.ID(100), 40, 40, 2, 16)
	withCaret := append([]render.Rectangle{background, base[1], caret}, base[2:]...)
	s := damageTestScene(t, base)
	grow := platform.Frame{Update: render.Update{First: 1, Count: len(withCaret) - 1}, Rectangles: withCaret}
	shrink := platform.Frame{Update: render.Update{First: 1, Count: len(base) - 1, Shrink: true}, Rectangles: base}
	for _, frame := range []platform.Frame{grow, shrink} {
		if _, err := s.Apply(frame); err != nil {
			t.Fatal(err)
		}
		s.Paint()
	}
	step := 0
	if allocs := testing.AllocsPerRun(50, func() {
		frame := shrink
		if step%2 == 0 {
			frame = grow
		}
		step++
		if _, err := s.Apply(frame); err != nil {
			t.Fatal(err)
		}
		s.Paint()
	}); allocs != 0 {
		t.Fatalf("%g allocations per suffix toggle frame, want 0", allocs)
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

// A bitmap drawn smaller than it is stored is resampled once and, when it
// changes at the same size, resampled into the same picture instead of a new
// one, and the repaint shows the new pixels.
func TestRedrawnScaledBitmapReusesItsPicture(t *testing.T) {
	pixels := make([]byte, 16*16*4)
	for index := range pixels {
		pixels[index] = byte(index * 13)
	}
	label := platform.TextLabel{
		X: 4, Y: 4, Width: 8, Height: 8,
		Bitmap: pixels, BitmapWidth: 16, BitmapHeight: 16, BitmapStride: 16 * 4,
		BitmapID: 7, BitmapVersion: 1,
	}
	s, err := New(noText{}, 40, 40, 1, scene.Color{Alpha: 1}, nil, []platform.TextLabel{label})
	if err != nil {
		t.Fatal(err)
	}
	s.Paint()
	first := s.labels[0].image.pixels
	if len(first) != 8*8*4 {
		t.Fatalf("the scaled picture is %d bytes, want %d", len(first), 8*8*4)
	}
	for index := range pixels {
		pixels[index] = 255 - pixels[index]
	}
	next := label
	next.BitmapVersion = 2
	if _, err := s.Apply(platform.Frame{TextLabels: []platform.TextLabel{next}}); err != nil {
		t.Fatal(err)
	}
	second := s.labels[0].image.pixels
	if len(second) == 0 || &second[0] != &first[0] {
		t.Fatal("redrawing the scaled bitmap allocated a new picture")
	}
	s.Paint()
	fresh, err := New(noText{}, 40, 40, 1, scene.Color{Alpha: 1}, nil, []platform.TextLabel{next})
	if err != nil {
		t.Fatal(err)
	}
	fresh.Paint()
	if !bytes.Equal(s.Canvas.Pix, fresh.Canvas.Pix) {
		t.Fatal("the repainted canvas differs from one painted from the new pixels")
	}
}
