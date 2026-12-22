package image_test

import (
	"math"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/image"
)

var testBitmap = gfx.Bitmap{
	Pix: make([]byte, 40*20*4), Width: 40, Height: 20, Stride: 40 * 4, ID: 7, Version: 1,
}

type model struct {
	view    image.State
	page    *ui.Page
	canvas  *gfx.Canvas
	pointer int
	key     int
	scroll  int
	target  gfx.ID
}

func (m *model) viewPage() {
	image.View("Preview", &m.view).Size(200, 120)
}

func draw(page *ui.Page, canvas *gfx.Canvas, view func()) {
	canvas.Reset()
	canvas.BeginFrame()
	page.Draw(canvas, gfx.Rect{Width: 400, Height: 300}, view)
	canvas.EndFrame()
}

func drawClick(page *ui.Page, canvas *gfx.Canvas, view func(), id gfx.ID) {
	canvas.BeginEventPass(id, gfx.ClickInfo{})
	draw(page, canvas, view)
	canvas.EndEventPass()
}

func open(t testing.TB, m *model) {
	t.Helper()
	m.view.Reset().Bitmap(testBitmap).Fit()
	m.view.Pointer = func(event gfx.PointerEvent) gfx.EventResult {
		m.pointer++
		m.target = event.Target
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	m.view.Key = func(event gfx.KeyEvent) gfx.EventResult {
		m.key++
		m.target = event.Target
		return gfx.EventResult{Handled: true}
	}
	m.view.Scroll = func(event gfx.ScrollEvent) gfx.EventResult {
		m.scroll++
		m.target = event.Target
		return gfx.EventResult{Handled: true}
	}
	theme := gfx.LightTheme()
	m.page = ui.NewPage(ui.PageConfig{View: m.viewPage, Theme: &theme})
	m.canvas = new(gfx.Canvas)
	draw(m.page, m.canvas, m.viewPage)
}

func hit(t *testing.T, canvas *gfx.Canvas, label string) gfx.Hit {
	t.Helper()
	hits := canvas.Hits()
	for index := len(hits) - 1; index >= 0; index-- {
		if hits[index].Label == label && !hits[index].ID.IsZero() {
			return hits[index]
		}
	}
	t.Fatalf("no hit labelled %q was painted", label)
	return gfx.Hit{}
}

func paintedImage(t *testing.T, canvas *gfx.Canvas) gfx.Image {
	t.Helper()
	images := canvas.Images()
	if len(images) != 1 {
		t.Fatalf("painted %d images, want 1", len(images))
	}
	return images[0]
}

func closeTo(got, want float32) bool { return math.Abs(float64(got-want)) < .001 }

// Fit centers the whole bitmap in the caller's viewport and keeps its
// proportions; the page names the view for assistive technology.
func TestFitCentersWholeBitmap(t *testing.T) {
	m := new(model)
	open(t, m)

	control := hit(t, m.canvas, "Preview")
	if control.Role != gfx.RoleGroup || !control.Focusable {
		t.Fatalf("control = %+v, want a focusable group", control)
	}
	painted := paintedImage(t, m.canvas)
	if !closeTo(painted.Bounds.X, 0) || !closeTo(painted.Bounds.Y, 10) ||
		!closeTo(painted.Bounds.Width, 200) || !closeTo(painted.Bounds.Height, 100) {
		t.Fatalf("fit bounds = %+v, want 200x100 centered at y=10", painted.Bounds)
	}
	if painted.Bitmap.ID != testBitmap.ID {
		t.Fatalf("painted bitmap ID = %d, want %d", painted.Bitmap.ID, testBitmap.ID)
	}
}

// Actual maps one bitmap pixel to one device pixel, independent of the display
// scale, and keeps the chained pan while the component clamps it.
func TestActualSizeAndChainedOptions(t *testing.T) {
	m := new(model)
	open(t, m)
	m.canvas.SetPixelScale(2)
	m.view.Actual()
	draw(m.page, m.canvas, m.viewPage)

	painted := paintedImage(t, m.canvas)
	if !closeTo(painted.Bounds.Width*2, float32(testBitmap.Width)) ||
		!closeTo(painted.Bounds.Height*2, float32(testBitmap.Height)) {
		t.Fatalf("actual bounds = %+v at 2x, want 40x20 device pixels", painted.Bounds)
	}

	m.view.Zoom(16).Pan(gfx.Point{X: 1e6, Y: -1e6})
	draw(m.page, m.canvas, m.viewPage)
	painted = paintedImage(t, m.canvas)
	if !closeTo(painted.Bounds.Width, 320) || !closeTo(painted.Bounds.Height, 160) {
		t.Fatalf("zoomed bounds = %+v, want 320x160", painted.Bounds)
	}
	if !closeTo(painted.Bounds.X, 0) || !closeTo(painted.Bounds.Y, -40) {
		t.Fatalf("panned bounds = %+v, want the clamps at x=0 y=-40", painted.Bounds)
	}

	m.view.Fit()
	draw(m.page, m.canvas, m.viewPage)
	if painted = paintedImage(t, m.canvas); !closeTo(painted.Bounds.Width, 200) {
		t.Fatalf("Fit after Zoom bounds = %+v, want the fitted width", painted.Bounds)
	}
}

// The wrapper routes the control's pointer, key and wheel events to the
// caller's callbacks, which a page uses to drag and zoom.
func TestInteractionCallbacksReceiveEvents(t *testing.T) {
	m := new(model)
	open(t, m)
	control := hit(t, m.canvas, "Preview")

	if result := m.page.Pointer(gfx.PointerEvent{
		Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, Target: control.ID,
		X: control.Bounds.X + 2, Y: control.Bounds.Y + 2,
	}); !result.Handled || m.pointer != 1 || m.target != control.ID {
		t.Fatalf("pointer = %+v after %d calls, target %v; want %v", result, m.pointer, m.target, control.ID)
	}
	if result := m.page.Key(gfx.KeyEvent{Key: gfx.KeyLeft, Target: control.ID}); !result.Handled || m.key != 1 || m.target != control.ID {
		t.Fatalf("key = %+v after %d calls, target %v; want %v", result, m.key, m.target, control.ID)
	}
	if result := m.page.Wheel(gfx.ScrollEvent{Target: control.ID, DeltaY: 1}); !result.Handled || m.scroll != 1 || m.target != control.ID {
		t.Fatalf("wheel = %+v after %d calls, target %v; want %v", result, m.scroll, m.target, control.ID)
	}
}

// A click on the view is reported after View and not in an ordinary paint.
func TestClickedReportsTheEventPass(t *testing.T) {
	m := new(model)
	open(t, m)
	control := hit(t, m.canvas, "Preview")
	drawClick(m.page, m.canvas, m.viewPage, control.ID)
	if !m.view.Clicked() {
		t.Fatal("Clicked did not report the event pass's click")
	}
	draw(m.page, m.canvas, m.viewPage)
	if m.view.Clicked() {
		t.Fatal("Clicked reported a click in an ordinary paint")
	}
}

// An empty bitmap paints the viewport surface but no image command.
func TestEmptyBitmapPaintsNoImage(t *testing.T) {
	m := new(model)
	open(t, m)
	m.view.Reset()
	draw(m.page, m.canvas, m.viewPage)
	if images := m.canvas.Images(); len(images) != 0 {
		t.Fatalf("empty bitmap painted %d images", len(images))
	}
}

// A warm repaint allocates nothing: the handlers and draw function are made
// once and the component keeps its own layout.
func TestWarmPaintAllocatesNothing(t *testing.T) {
	m := new(model)
	open(t, m)
	if allocations := testing.AllocsPerRun(100, func() { draw(m.page, m.canvas, m.viewPage) }); allocations != 0 {
		t.Fatalf("warm paint allocated %v times, want 0", allocations)
	}
}

func BenchmarkViewPaint(b *testing.B) {
	m := new(model)
	open(b, m)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		draw(m.page, m.canvas, m.viewPage)
	}
}

// Wheel zooms around the pointer: the bitmap point under it stays under it.
func TestWheelZoomAnchorsAtPointer(t *testing.T) {
	m := new(model)
	open(t, m)
	m.view.ZoomAt(gfx.Point{X: 100, Y: 60}, 2)
	draw(m.page, m.canvas, m.viewPage)
	before := paintedImage(t, m.canvas).Bounds
	anchor := gfx.Point{X: 60, Y: 40}
	bitmapX := (anchor.X - before.X) / before.Width * float32(testBitmap.Width)
	bitmapY := (anchor.Y - before.Y) / before.Height * float32(testBitmap.Height)

	if result := m.view.Wheel(gfx.ScrollEvent{X: anchor.X, Y: anchor.Y, DeltaY: -40}); !result.Handled || !result.Repaint {
		t.Fatalf("wheel = %+v, want a handled zoom", result)
	}
	draw(m.page, m.canvas, m.viewPage)
	after := paintedImage(t, m.canvas).Bounds
	if after.Width <= before.Width {
		t.Fatalf("wheel up did not zoom in: %+v -> %+v", before, after)
	}
	gotX := (anchor.X - after.X) / after.Width * float32(testBitmap.Width)
	gotY := (anchor.Y - after.Y) / after.Height * float32(testBitmap.Height)
	if !closeTo(gotX, bitmapX) || !closeTo(gotY, bitmapY) {
		t.Fatalf("bitmap point under the pointer moved from %v,%v to %v,%v", bitmapX, bitmapY, gotX, gotY)
	}
	if result := m.view.Wheel(gfx.ScrollEvent{X: 300, Y: 40, DeltaY: -40}); result.Handled {
		t.Fatal("wheel outside the view was handled")
	}
}

// Wheel zoom is proportional to the travel: two half steps end where one full
// step does, so a trackpad zooms continuously rather than in fixed steps.
func TestWheelZoomIsProportionalToTravel(t *testing.T) {
	widthAfter := func(steps ...float32) float32 {
		t.Helper()
		m := new(model)
		open(t, m)
		m.view.ZoomAt(gfx.Point{X: 100, Y: 60}, 2)
		draw(m.page, m.canvas, m.viewPage)
		for _, delta := range steps {
			if result := m.view.Wheel(gfx.ScrollEvent{X: 100, Y: 60, DeltaY: delta, Precise: true}); !result.Handled {
				t.Fatal("wheel was not handled")
			}
			draw(m.page, m.canvas, m.viewPage)
		}
		return paintedImage(t, m.canvas).Bounds.Width
	}
	if two, one := widthAfter(-5, -5), widthAfter(-10); !closeTo(two, one) {
		t.Fatalf("two steps of -5 gave width %v, one of -10 gave %v", two, one)
	}
}

// Drag pans the zoomed picture and clamps it so the viewport shows no empty
// space; a press outside the view is left to the page.
func TestDragPansAndClampsThePicture(t *testing.T) {
	m := new(model)
	open(t, m)
	m.view.Zoom(16)
	draw(m.page, m.canvas, m.viewPage)
	before := paintedImage(t, m.canvas).Bounds

	down := gfx.PointerEvent{Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, X: 100, Y: 60}
	if result := m.view.Drag(down); !result.Handled {
		t.Fatal("press on the picture was not handled")
	}
	move := down
	move.Kind, move.X, move.Y, move.Captured = gfx.PointerMove, down.X+20, down.Y+10, true
	if result := m.view.Drag(move); !result.Handled || !result.Repaint {
		t.Fatalf("drag move = %+v, want a handled pan", result)
	}
	up := move
	up.Kind = gfx.PointerUp
	if result := m.view.Drag(up); !result.Handled {
		t.Fatal("drag release was not handled")
	}
	draw(m.page, m.canvas, m.viewPage)
	after := paintedImage(t, m.canvas).Bounds
	if !closeTo(after.X-before.X, 20) || !closeTo(after.Y-before.Y, 10) {
		t.Fatalf("drag moved the picture from %+v to %+v, want +20,+10", before, after)
	}

	m.view.Drag(down)
	far := move
	far.X, far.Y = 100000, -100000
	m.view.Drag(far)
	m.view.Drag(up)
	draw(m.page, m.canvas, m.viewPage)
	clamped := paintedImage(t, m.canvas).Bounds
	if clamped.X > 0.001 || clamped.Y > 0.001 || clamped.X+clamped.Width < 200-.001 || clamped.Y+clamped.Height < 120-.001 {
		t.Fatalf("clamped drag exposed empty space: %+v in 200x120", clamped)
	}
	if result := m.view.Drag(gfx.PointerEvent{Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, X: 300, Y: 60}); result.Handled {
		t.Fatal("press outside the view was handled")
	}
}

// ZoomBy keeps the viewport center over the same bitmap point and stops at the
// zoom limits.
func TestZoomByKeepsCenterAndLimits(t *testing.T) {
	m := new(model)
	open(t, m)
	m.view.ZoomBy(2)
	draw(m.page, m.canvas, m.viewPage)
	zoomed := paintedImage(t, m.canvas).Bounds
	if !closeTo(zoomed.X+zoomed.Width/2, 100) || !closeTo(zoomed.Y+zoomed.Height/2, 60) {
		t.Fatalf("zoom around the center moved it to %+v", zoomed)
	}

	m.view.ZoomBy(1e6)
	draw(m.page, m.canvas, m.viewPage)
	maxed := paintedImage(t, m.canvas).Bounds
	m.view.ZoomBy(1e6)
	draw(m.page, m.canvas, m.viewPage)
	if again := paintedImage(t, m.canvas).Bounds; !closeTo(again.Width, maxed.Width) || maxed.Width <= zoomed.Width {
		t.Fatalf("zoom in after limit: %+v -> %+v (zoomed %+v)", maxed, again, zoomed)
	}

	m.view.ZoomBy(1e-9)
	draw(m.page, m.canvas, m.viewPage)
	small := paintedImage(t, m.canvas).Bounds
	m.view.ZoomBy(1e-9)
	draw(m.page, m.canvas, m.viewPage)
	if again := paintedImage(t, m.canvas).Bounds; !closeTo(again.Width, small.Width) || small.Width >= zoomed.Width {
		t.Fatalf("zoom out after limit: %+v -> %+v (zoomed %+v)", small, again, zoomed)
	}
}

// Zooms and drags allocate nothing once the view has been painted.
func TestWheelAndDragAllocateNothing(t *testing.T) {
	m := new(model)
	open(t, m)
	m.view.Zoom(16)
	draw(m.page, m.canvas, m.viewPage)
	down := gfx.PointerEvent{Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, X: 100, Y: 60}
	move := down
	move.Kind, move.X, move.Captured = gfx.PointerMove, 102, true
	up := move
	up.Kind = gfx.PointerUp
	delta := float32(-1)
	if allocations := testing.AllocsPerRun(100, func() {
		m.view.Wheel(gfx.ScrollEvent{X: 100, Y: 60, DeltaY: delta, Precise: true})
		delta = -delta
		m.view.Drag(down)
		m.view.Drag(move)
		m.view.Drag(up)
	}); allocations != 0 {
		t.Fatalf("wheel and drag allocated %v times, want 0", allocations)
	}
}

func BenchmarkWheelZoomPan(b *testing.B) {
	m := new(model)
	open(b, m)
	m.view.Zoom(2)
	down := gfx.PointerEvent{Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, X: 100, Y: 60}
	move := down
	move.Kind, move.X, move.Captured = gfx.PointerMove, 102, true
	up := move
	up.Kind = gfx.PointerUp
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		m.view.Wheel(gfx.ScrollEvent{X: 100, Y: 60, DeltaY: -1, Precise: true})
		m.view.Drag(down)
		m.view.Drag(move)
		m.view.Drag(up)
	}
}

// Wheel zooms around the pointer: the bitmap point under it stays under it.
