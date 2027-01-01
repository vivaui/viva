package windows

import (
	"bytes"
	"errors"
	"image"
	"testing"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/raster"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

func newDamageScreen(t *testing.T, width, height int) *Offscreen {
	t.Helper()
	offscreen, err := NewOffscreen(width, height, 1, platform.Color{})
	if errors.Is(err, platform.ErrNoGraphics) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(offscreen.Close)
	return offscreen
}

func scissorArea(box render.Scissor) int {
	if box.Right <= box.Left || box.Bottom <= box.Top {
		return 0
	}
	return (box.Right - box.Left) * (box.Bottom - box.Top)
}

func assertSamePixels(t *testing.T, got, want *image.RGBA) {
	t.Helper()
	if !bytes.Equal(got.Pix, want.Pix) {
		for y := 0; y < got.Rect.Dy(); y++ {
			for x := 0; x < got.Rect.Dx(); x++ {
				if got.RGBAAt(x, y) != want.RGBAAt(x, y) {
					t.Fatalf("partial paint differs from a full paint at (%d,%d): got %v want %v", x, y, got.RGBAAt(x, y), want.RGBAAt(x, y))
				}
			}
		}
		t.Fatal("partial paint differs from a full paint")
	}
}

// Two distant changes in one frame repaint their own boxes, not the whole
// target, and the target ends identical to a full paint of the new scene.
func TestPartialRectangleUpdateRepaintsOnlyChangedAreas(t *testing.T) {
	const width, height = 200, 120
	screen := newDamageScreen(t, width, height)
	background := render.Rectangle{ID: 1, Bounds: scene.Rect{Width: width, Height: height}, Color: scene.Color{Red: 0.1, Green: 0.1, Blue: 0.1, Alpha: 1}}
	panel := render.Rectangle{ID: 2, Bounds: scene.Rect{X: 10, Y: 10, Width: 80, Height: 40}, Color: scene.Color{Red: 1, Alpha: 1}}
	caret := render.Rectangle{ID: 3, Bounds: scene.Rect{X: 20, Y: 80, Width: 2, Height: 16}, Color: scene.Color{Alpha: 1}}
	clock := render.Rectangle{ID: 4, Bounds: scene.Rect{X: 150, Y: 10, Width: 30, Height: 10}, Color: scene.Color{Blue: 1, Alpha: 1}}
	rectangles := []render.Rectangle{background, panel, caret, clock}
	renderScene(t, screen, rectangles, nil)

	next := append([]render.Rectangle(nil), rectangles...)
	next[2].Bounds.X = 60
	next[3].Color = scene.Color{Green: 1, Alpha: 1}
	if err := screen.renderer.apply(platform.Frame{Update: render.Update{First: 2, Count: 2}, Rectangles: next}); err != nil {
		t.Fatal(err)
	}
	got, err := screen.Image()
	if err != nil {
		t.Fatal(err)
	}
	wantArea := scissorArea(raster.Box(&rectangles[2], 1)) + scissorArea(raster.Box(&next[2], 1)) + scissorArea(raster.Box(&clock, 1))
	damage := screen.renderer.presentDamage
	if damage.Empty() || damage.Area() > wantArea || damage.Area() >= width*height/2 {
		t.Fatalf("damage = %+v (%d px), want at most the changed boxes' %d px and less than half the target", damage.Rects(), damage.Area(), wantArea)
	}
	full := renderScene(t, newDamageScreen(t, width, height), next, nil)
	assertSamePixels(t, got, full)
}

// Inserting a shape in the middle shifts every later slot. The shifted shapes
// keep their IDs, so only the inserted shape's box damages.
func TestPartialSuffixUpdateDamagesOnlyInsertedShape(t *testing.T) {
	const width, height = 200, 100
	screen := newDamageScreen(t, width, height)
	rect := func(id scene.ID, x, y, w, h float32, color scene.Color) render.Rectangle {
		return render.Rectangle{ID: id, Bounds: scene.Rect{X: x, Y: y, Width: w, Height: h}, Color: color}
	}
	white := scene.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}
	ink := scene.Color{Alpha: 1}
	background := rect(1, 0, 0, width, height, white)
	left := rect(2, 10, 10, 60, 30, ink)
	right := rect(3, 120, 50, 60, 30, ink)
	clock := rect(4, 150, 8, 30, 12, ink)
	base := []render.Rectangle{background, left, right, clock}
	renderScene(t, screen, base, nil)

	caret := rect(5, 80, 12, 2, 16, ink)
	withCaret := []render.Rectangle{background, left, caret, right, clock}
	if err := screen.renderer.apply(platform.Frame{Update: render.Update{First: 2, Count: len(withCaret) - 2}, Rectangles: withCaret}); err != nil {
		t.Fatal(err)
	}
	got, err := screen.Image()
	if err != nil {
		t.Fatal(err)
	}
	damage := screen.renderer.presentDamage
	if want := scissorArea(raster.Box(&caret, 1)); damage.Area() != want {
		t.Fatalf("inserting a caret damaged %+v (%d px), want only its box's %d px", damage.Rects(), damage.Area(), want)
	}
	full := renderScene(t, newDamageScreen(t, width, height), withCaret, nil)
	assertSamePixels(t, got, full)
}

func bitmapLabel(x, y float32, width, height int, red, green, blue byte, id uint64, version uint32) platform.TextLabel {
	pixels := make([]byte, width*height*4)
	for index := 0; index < len(pixels); index += 4 {
		pixels[index], pixels[index+1], pixels[index+2], pixels[index+3] = blue, green, red, 255
	}
	return platform.TextLabel{
		X: x, Y: y, Width: float32(width), Height: float32(height),
		Bitmap: pixels, BitmapWidth: width, BitmapHeight: height, BitmapStride: width * 4,
		BitmapID: id, BitmapVersion: version,
		Identity: gfx.TextIdentity{Owner: 1, Item: id},
	}
}

// Changing, moving and removing a label repaint only its old and new boxes,
// and the target matches a full paint after each step.
func TestPartialLabelChangesDamageOnlyTheirBoxes(t *testing.T) {
	const width, height = 220, 120
	first := bitmapLabel(10, 10, 16, 12, 255, 0, 0, 1, 1)
	second := bitmapLabel(90, 40, 16, 12, 0, 255, 0, 2, 1)
	third := bitmapLabel(180, 90, 16, 12, 0, 0, 255, 3, 1)
	labels := []platform.TextLabel{first, second, third}
	screen := newDamageScreen(t, width, height)
	renderScene(t, screen, nil, labels)

	// Content changed: the label's own box.
	changed := append([]platform.TextLabel(nil), labels...)
	changed[1] = bitmapLabel(90, 40, 16, 12, 255, 255, 0, 2, 2)
	if err := screen.renderer.apply(platform.Frame{TextLabels: changed}); err != nil {
		t.Fatal(err)
	}
	got, err := screen.Image()
	if err != nil {
		t.Fatal(err)
	}
	if want := scissorArea(labelDamageBox(&changed[1], 1, width, height)); screen.renderer.presentDamage.Area() != want || want == 0 {
		t.Fatalf("changing a label damaged %+v (%d px), want its box's %d px", screen.renderer.presentDamage.Rects(), screen.renderer.presentDamage.Area(), want)
	}
	assertSamePixels(t, got, renderScene(t, newDamageScreen(t, width, height), nil, changed))

	// Moved: the old and the new box.
	moved := append([]platform.TextLabel(nil), changed...)
	moved[0].X = 50
	if err := screen.renderer.apply(platform.Frame{TextLabels: moved}); err != nil {
		t.Fatal(err)
	}
	got, err = screen.Image()
	if err != nil {
		t.Fatal(err)
	}
	oldBox := labelDamageBox(&changed[0], 1, width, height)
	newBox := labelDamageBox(&moved[0], 1, width, height)
	if want := scissorArea(oldBox) + scissorArea(newBox); screen.renderer.presentDamage.Area() != want {
		t.Fatalf("moving a label damaged %+v (%d px), want old and new boxes' %d px", screen.renderer.presentDamage.Rects(), screen.renderer.presentDamage.Area(), want)
	}
	assertSamePixels(t, got, renderScene(t, newDamageScreen(t, width, height), nil, moved))

	// Removed: its old box, erased to the clear color.
	removed := []platform.TextLabel{moved[0], moved[2]}
	if err := screen.renderer.apply(platform.Frame{TextLabels: removed}); err != nil {
		t.Fatal(err)
	}
	got, err = screen.Image()
	if err != nil {
		t.Fatal(err)
	}
	if want := scissorArea(labelDamageBox(&moved[1], 1, width, height)); screen.renderer.presentDamage.Area() != want {
		t.Fatalf("removing a label damaged %+v (%d px), want its old box's %d px", screen.renderer.presentDamage.Rects(), screen.renderer.presentDamage.Area(), want)
	}
	assertSamePixels(t, got, renderScene(t, newDamageScreen(t, width, height), nil, removed))
}

// Invalidating rasterized text without a new frame still repaints the labels
// whose textures the next draw replaces.
func TestInvalidatedLabelsDamageTheirBoxes(t *testing.T) {
	const width, height = 160, 80
	label := bitmapLabel(30, 20, 16, 12, 255, 255, 255, 1, 1)
	screen := newDamageScreen(t, width, height)
	renderScene(t, screen, nil, []platform.TextLabel{label})
	screen.renderer.invalidateText()
	got, err := screen.Image()
	if err != nil {
		t.Fatal(err)
	}
	want := scissorArea(labelDamageBox(&label, 1, width, height))
	if screen.renderer.presentDamage.Area() != want || want == 0 {
		t.Fatalf("an invalidated label damaged %+v (%d px), want its box's %d px", screen.renderer.presentDamage.Rects(), screen.renderer.presentDamage.Area(), want)
	}
	assertSamePixels(t, got, renderScene(t, newDamageScreen(t, width, height), nil, []platform.TextLabel{label}))
}

// A resize, scale change, clear colour change or rebuild paints the whole
// target; a pending damage region is dropped in favour of it.
func TestFullDamageTriggersPaintEverything(t *testing.T) {
	box := render.Scissor{Left: 10, Top: 10, Right: 20, Bottom: 20}
	newRenderer := func() renderer {
		renderer := renderer{drawnWidth: 100, drawnHeight: 50, drawnScale: 1}
		renderer.drawnClear = renderer.clearTargetColor()
		return renderer
	}
	for _, test := range []struct {
		name string
		draw func(*renderer) (raster.Region, bool)
	}{
		{"partial", func(r *renderer) (raster.Region, bool) {
			r.damage.Add(box)
			return r.takeDamage(100, 50, 1)
		}},
		{"resize", func(r *renderer) (raster.Region, bool) {
			r.damage.Add(box)
			return r.takeDamage(120, 50, 1)
		}},
		{"scale", func(r *renderer) (raster.Region, bool) {
			r.damage.Add(box)
			return r.takeDamage(100, 50, 2)
		}},
		{"clear colour", func(r *renderer) (raster.Region, bool) {
			r.color.Red = 1
			r.damage.Add(box)
			return r.takeDamage(100, 50, 1)
		}},
		{"whole flag", func(r *renderer) (raster.Region, bool) {
			r.damage.Add(box)
			r.markDamageAll()
			return r.takeDamage(100, 50, 1)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			renderer := newRenderer()
			damage, changed := test.draw(&renderer)
			if !changed {
				t.Fatal("no damage reported")
			}
			whole := render.Scissor{Right: 100, Bottom: 50}
			if test.name == "resize" {
				whole = render.Scissor{Right: 120, Bottom: 50}
			}
			rects := damage.Rects()
			if test.name == "partial" {
				if len(rects) != 1 || rects[0] != box {
					t.Fatalf("partial damage = %+v, want %+v", rects, box)
				}
				return
			}
			if len(rects) != 1 || rects[0] != whole {
				t.Fatalf("%s damage = %+v, want the whole target %+v", test.name, rects, whole)
			}
		})
	}
}

// The clear colour the shader writes for a partial clear matches the value
// ClearRenderTargetView writes, including for transparent composition targets.
func TestPartialClearColourMatchesTheClearValue(t *testing.T) {
	var renderer renderer
	renderer.color = platform.Color{Red: 1, Green: 0.5, Blue: 0.25, Alpha: 1}
	color, ok := renderer.clearInstanceColor()
	if !ok {
		t.Fatal("opaque clear colour cannot be drawn partially")
	}
	target := renderer.clearTargetColor()
	if [4]float32{color[0] * color[3], color[1] * color[3], color[2] * color[3], color[3]} != target {
		t.Fatalf("shader clear = %v, want target clear %v", color, target)
	}

	renderer.composition = true
	renderer.color = platform.Color{Red: 1, Green: 0.5, Alpha: 0.5}
	color, ok = renderer.clearInstanceColor()
	if !ok {
		t.Fatal("composition clear colour cannot be drawn partially")
	}
	target = renderer.clearTargetColor()
	if got := [4]float32{color[0] * color[3], color[1] * color[3], color[2] * color[3], color[3]}; got != target {
		t.Fatalf("shader composition clear = %v, want target clear %v", got, target)
	}

	renderer.color = platform.Color{Red: 1}
	// Composition premultiplies the transparent clear to zero. A plain
	// target preserves RGB even at alpha zero, which the shader cannot do.
	if got, ok := renderer.clearInstanceColor(); !ok || got != [4]float32{} {
		t.Fatalf("transparent composition clear = %v, %v", got, ok)
	}
	renderer.composition = false
	if _, ok := renderer.clearInstanceColor(); ok {
		t.Fatal("a clear colour with colour but no alpha cannot be written by the shader")
	}
}

// A whole-frame Present uploads the entire back buffer, and on the
// flip-sequential chain the pixels outside a partial draw's damage hold older
// frames. Only a draw that painted the whole target may present whole, and a
// draw with no damage presents nothing.
func TestPresentPlanOnlyPresentsWhatWasPainted(t *testing.T) {
	renderer := renderer{width: 200, height: 100}
	whole := render.Scissor{Right: 200, Bottom: 100}
	if plan := renderer.presentPlan(); plan != presentNone {
		t.Fatalf("no damage planned %v, want presentNone", plan)
	}
	renderer.presentDamage.Add(render.Scissor{Left: 10, Top: 10, Right: 50, Bottom: 30})
	if plan := renderer.presentPlan(); plan != presentRects {
		t.Fatalf("partial damage planned %v, want presentRects", plan)
	}
	renderer.presentDamage.Reset()
	renderer.presentDamage.Add(whole)
	if plan := renderer.presentPlan(); plan != presentFull {
		t.Fatalf("whole-target damage planned %v, want presentFull", plan)
	}
}

func TestWholeFrameSwapChainSkipsUndamagedFrames(t *testing.T) {
	renderer := renderer{width: 200, height: 100, dirtyRectsDisabled: true}
	whole := render.Scissor{Right: 200, Bottom: 100}
	if damage, changed := renderer.takeDamage(200, 100, 1); !changed || len(damage.Rects()) != 1 || damage.Rects()[0] != whole {
		t.Fatalf("first frame damage = %v, changed = %v", damage.Rects(), changed)
	}
	if damage, changed := renderer.takeDamage(200, 100, 1); changed {
		t.Fatalf("unchanged frame paints %v", damage.Rects())
	}
	renderer.damage.Add(render.Scissor{Left: 10, Top: 10, Right: 20, Bottom: 30})
	damage, changed := renderer.takeDamage(200, 100, 1)
	renderer.presentDamage = damage
	if !changed || renderer.presentPlan() != presentFull {
		t.Fatalf("changed frame should repaint before whole-buffer Present, damage = %v", damage.Rects())
	}
	if damage, changed := renderer.takeDamage(200, 100, 1); changed {
		t.Fatalf("consumed damage still paints %v", damage.Rects())
	}
}

func TestPresentParametersLayout(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("presentParameters is laid out for 64-bit Windows")
	}
	if size := unsafe.Sizeof(presentParameters{}); size != 32 {
		t.Fatalf("DXGI_PRESENT_PARAMETERS is %d bytes, want 32", size)
	}
	var params presentParameters
	if offset := unsafe.Offsetof(params.DirtyRects); offset != 8 {
		t.Fatalf("DirtyRects offset = %d, want 8", offset)
	}
	if offset := unsafe.Offsetof(params.ScrollRect); offset != 16 {
		t.Fatalf("ScrollRect offset = %d, want 16", offset)
	}
	if offset := unsafe.Offsetof(params.ScrollOffset); offset != 24 {
		t.Fatalf("ScrollOffset offset = %d, want 24", offset)
	}
}

// A caret toggling in the middle of a terminal screen repaints only its box;
// the same scene rebuilt and painted whole is the baseline cost.
func BenchmarkCaretFrame(b *testing.B) {
	for _, partial := range []bool{true, false} {
		name := "full"
		if partial {
			name = "partial"
		}
		b.Run(name, func(b *testing.B) {
			screen, err := NewOffscreen(800, 600, 1, platform.Color{Alpha: 1})
			if errors.Is(err, platform.ErrNoGraphics) {
				b.Skip(err)
			}
			if err != nil {
				b.Fatal(err)
			}
			defer screen.Close()
			rows := make([]render.Rectangle, 0, 32)
			rows = append(rows, render.Rectangle{ID: 1, Bounds: scene.Rect{Width: 800, Height: 600}, Color: scene.Color{Red: 0.1, Green: 0.1, Blue: 0.1, Alpha: 1}})
			for index := 0; index < 30; index++ {
				rows = append(rows, render.Rectangle{ID: scene.ID(2 + index), Bounds: scene.Rect{X: 20, Y: float32(20 + index*18), Width: 700, Height: 14}, Color: scene.Color{Red: 0.8, Green: 0.8, Blue: 0.8, Alpha: 1}})
			}
			caret := render.Rectangle{ID: 999, Bounds: scene.Rect{X: 200, Y: 200, Width: 2, Height: 16}, Color: scene.Color{Alpha: 1}}
			labels := terminalScrollLabels(28, 0)
			if err := screen.Set(rows, labels); err != nil {
				b.Fatal(err)
			}
			if err := screen.renderer.draw(800, 600, 1); err != nil {
				b.Fatal(err)
			}
			withCaret := append([]render.Rectangle{rows[0], rows[1], caret}, rows[2:]...)
			b.ReportAllocs()
			b.ResetTimer()
			for index := 0; index < b.N; index++ {
				if !partial {
					rectangles := rows
					if index%2 == 1 {
						rectangles = withCaret
					}
					if err := screen.renderer.apply(platform.Frame{Update: render.Update{Count: len(rectangles), Rebuild: true}, Rectangles: rectangles, TextLabels: labels}); err != nil {
						b.Fatal(err)
					}
				} else if index%2 == 0 {
					if err := screen.renderer.apply(platform.Frame{Update: render.Update{First: 1, Count: len(withCaret) - 1}, Rectangles: withCaret}); err != nil {
						b.Fatal(err)
					}
				} else {
					if err := screen.renderer.apply(platform.Frame{Update: render.Update{First: 1, Count: len(rows) - 1, Shrink: true}, Rectangles: rows}); err != nil {
						b.Fatal(err)
					}
				}
				if err := screen.renderer.draw(800, 600, 1); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
