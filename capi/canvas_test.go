//go:build darwin || linux || windows

package capi_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/capi"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

// The self-drawn canvas acceptance harness: the same edit-area scene is
// declared by testdata/viva_canvas_client.c through the C ABI and by the
// native Go Box API. The control's hit rectangle, clipped primitives, texts,
// image label and rendered pixels (at scale 1 and 2 when an offscreen
// renderer is available) must match, and wrong-phase, malformed and stale
// calls must be rejected with the documented status codes.

var canvasPNG = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d,
	0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x04, 0x00, 0x00, 0x00, 0x04,
	0x08, 0x02, 0x00, 0x00, 0x00, 0x26, 0x93, 0x09, 0x29, 0x00, 0x00, 0x00,
	0x41, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x00, 0x34, 0x00, 0xcb, 0xff,
	0x02, 0xff, 0x00, 0x00, 0x00, 0xc8, 0x00, 0x00, 0x00, 0xff, 0xff, 0xc8,
	0x00, 0x00, 0xff, 0xc8, 0x00, 0xff, 0x00, 0x00, 0x00, 0xc8, 0x00, 0x00,
	0x00, 0xff, 0x00, 0x00, 0x00, 0xff, 0xff, 0xc8, 0x00, 0xff, 0x00, 0x00,
	0x00, 0xc8, 0x00, 0x00, 0x00, 0xc8, 0x00, 0x00, 0x00, 0xff, 0xff, 0xc8,
	0x00, 0xff, 0x00, 0x00, 0x03, 0x00, 0xdd, 0xef, 0x12, 0x37, 0x15, 0x6d,
	0x9b, 0xf6, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae, 0x42,
	0x60, 0x82,
}

func openCanvasLibrary(t *testing.T) library {
	t.Helper()
	lib, err := openLibrary(canvasClientPath)
	if err != nil {
		t.Fatalf("open canvas client: %v", err)
	}
	t.Cleanup(lib.close)
	return lib
}

func canvasSym(t *testing.T, lib library, name string) uintptr {
	t.Helper()
	sym, err := lib.symbol(name)
	if err != nil {
		t.Fatalf("canvas client symbol %s: %v", name, err)
	}
	return sym
}

func canvasCall(t *testing.T, lib library, name string, instance uintptr, a, b uint64) int32 {
	t.Helper()
	return callPlugin(canvasSym(t, lib, name), instance, a, b)
}

func mountCanvas(t *testing.T, lib library, probe uint32) *capi.Instance {
	t.Helper()
	slot, err := capi.Mount(lib.entry)
	if err != nil {
		t.Fatalf("Mount canvas client: %v", err)
	}
	t.Cleanup(func() { _ = slot.Close() })
	if st := canvasCall(t, lib, "viva_canvas_set_scene", slot.InstancePointer(), 0, 0); st != 0 {
		t.Fatalf("canvas set scene: %s", capi.Status(st))
	}
	if st := canvasCall(t, lib, "viva_canvas_set_probe", slot.InstancePointer(), uint64(probe), 0); st != 0 {
		t.Fatalf("canvas set probe: %s", capi.Status(st))
	}
	return slot
}

// canvasGoElement declares the native Go spelling of viva_canvas_client.c's
// control and paint callback, with the same element-local coordinates.
func canvasGoElement(bitmap gfx.Bitmap) {
	handlers := &ui.Handlers{
		Role: gfx.RoleButton,
		Key:  func(gfx.KeyEvent) gfx.EventResult { return gfx.EventResult{} },
	}
	ui.Control("Canvas Edit", handlers).Width(220).Height(140).Clip().
		Draw(func(d *ui.DrawContext) {
			theme := d.Theme
			canvas := d.Canvas
			origin := d.Rect
			local := func(x, y, width, height float32) gfx.Rect {
				return gfx.Rect{X: origin.X + x, Y: origin.Y + y, Width: width, Height: height}
			}
			fade := func(c gfx.Color) gfx.Color {
				c.Alpha *= d.Opacity
				return c
			}
			canvas.Fill(local(0, 0, origin.Width, origin.Height), fade(theme.Background))
			canvas.Fill(local(8, 8, 120, 64), fade(theme.Card))
			canvas.Rounded(local(16, 20, 80, 40), 10, fade(theme.Primary))

			path := gfx.NewPath(24, 24,
				gfx.MoveTo(2, 2),
				gfx.LineTo(22, 2),
				gfx.LineTo(22, 18),
				gfx.QuadTo(18, 22, 12, 22),
				gfx.CubicTo(8, 20, 4, 20, 4, 16),
				gfx.ClosePath(),
			)
			canvas.DrawPath(path, local(110, 10, 60, 50), gfx.PathStyle{
				Fill:        fade(theme.Accent),
				Stroke:      fade(ui.RGBA(20, 20, 20, 1)),
				StrokeWidth: 2,
				FillRule:    gfx.PathFillNonZero,
				Cap:         gfx.CapRound,
				Join:        gfx.JoinRound,
			})
			canvas.LabelAligned("Canvas: edit area", local(16, 84, 180, 24),
				gfx.TextStyle{Size: 16, Weight: 0.4, Color: fade(theme.Foreground)}, gfx.AlignStart)
			canvas.DrawBitmap(bitmap, local(150, 84, 24, 24))
			canvas.Rounded(local(180, 20, 80, 30), 6, fade(theme.Success))
			canvas.LabelAligned("Clipped edge", local(120, 112, 160, 20),
				gfx.TextStyle{Size: 14, Weight: 0, Color: fade(theme.Danger)}, gfx.AlignStart)
		})
}

func canvasGoView(bitmap gfx.Bitmap) func() {
	return func() {
		ui.Column().Fill().Children(func() { canvasGoElement(bitmap) })
	}
}

func rectClose(a, b gfx.Rect) bool {
	const eps = 0.01
	d := func(x, y float32) bool {
		if x-y > eps || y-x > eps {
			return false
		}
		return true
	}
	return d(a.X, b.X) && d(a.Y, b.Y) && d(a.Width, b.Width) && d(a.Height, b.Height)
}

func compareCanvasSnapshots(t *testing.T, cSnap, goSnap app.Snapshot) {
	t.Helper()
	if len(cSnap.Primitives) != len(goSnap.Primitives) {
		t.Fatalf("canvas primitive count: C=%d Go=%d", len(cSnap.Primitives), len(goSnap.Primitives))
	}
	for i := range cSnap.Primitives {
		c, g := cSnap.Primitives[i], goSnap.Primitives[i]
		if c.Kind != g.Kind || !rectClose(c.Bounds, g.Bounds) || !approx(c.Radius, g.Radius) ||
			!colorNear(c.Color, g.Color) || c.Clipped != g.Clipped || !rectClose(c.Clip, g.Clip) {
			t.Fatalf("canvas primitive %d: C={%v %v r=%v %v clipped=%v %v} Go={%v %v r=%v %v clipped=%v %v}",
				i, c.Kind, c.Bounds, c.Radius, c.Color, c.Clipped, c.Clip,
				g.Kind, g.Bounds, g.Radius, g.Color, g.Clipped, g.Clip)
		}
	}
	if len(cSnap.Texts) != len(goSnap.Texts) {
		t.Fatalf("canvas text count: C=%d Go=%d", len(cSnap.Texts), len(goSnap.Texts))
	}
	for i := range cSnap.Texts {
		c, g := cSnap.Texts[i], goSnap.Texts[i]
		if c.Value != g.Value || !rectClose(c.Bounds, g.Bounds) || !approx(c.Style.Size, g.Style.Size) ||
			!approx(c.Style.Weight, g.Style.Weight) || !colorNear(c.Style.Color, g.Style.Color) ||
			c.HasClip != g.HasClip || !rectClose(c.ClipOf, g.ClipOf) {
			t.Fatalf("canvas text %d: C={%q %v %+v clip=%v %v} Go={%q %v %+v clip=%v %v}",
				i, c.Value, c.Bounds, c.Style, c.HasClip, c.ClipOf,
				g.Value, g.Bounds, g.Style, g.HasClip, g.ClipOf)
		}
	}
	cImages, goImages := imageLabels(cSnap), imageLabels(goSnap)
	if len(cImages) != 1 || len(goImages) != 1 {
		t.Fatalf("canvas image labels: C=%d Go=%d", len(cImages), len(goImages))
	}
	cImg, goImg := cImages[0], goImages[0]
	if !rectClose(cImg.Bounds, goImg.Bounds) || cImg.Clipped != goImg.Clipped || !rectClose(cImg.Clip, goImg.Clip) ||
		cImg.BitmapWidth != goImg.BitmapWidth || cImg.BitmapHeight != goImg.BitmapHeight ||
		!bytes.Equal(cImg.Bitmap, goImg.Bitmap) {
		t.Fatalf("canvas image label: C={bounds=%v clipped=%v clip=%v %dx%d bytes=%d} Go={bounds=%v clipped=%v clip=%v %dx%d bytes=%d}",
			cImg.Bounds, cImg.Clipped, cImg.Clip, cImg.BitmapWidth, cImg.BitmapHeight, len(cImg.Bitmap),
			goImg.Bounds, goImg.Clipped, goImg.Clip, goImg.BitmapWidth, goImg.BitmapHeight, len(goImg.Bitmap))
	}
}

func imageLabels(snap app.Snapshot) []app.Label {
	var out []app.Label
	for _, label := range snap.Labels {
		if label.BitmapWidth > 0 && label.BitmapHeight > 0 {
			out = append(out, label)
		}
	}
	return out
}

func TestCanvasMatchesGoReferenceAndPixels(t *testing.T) {
	lib := openCanvasLibrary(t)
	slot := mountCanvas(t, lib, 0)
	image, err := capi.NewImage(canvasPNG)
	if err != nil {
		t.Fatalf("decode canvas image: %v", err)
	}
	bitmap := image.Bitmap()
	warmHeadless(t)

	config := ui.PageConfig{}
	for _, scale := range []float64{1, 2} {
		options := headless.Options{Scale: scale, ReferenceText: true}
		cSession := openHeadlessView(t, func() {
			ui.Column().Fill().Children(func() { slot.Draw() })
		}, config, options)
		goSession := openHeadlessView(t, canvasGoView(bitmap), config, options)

		cSnap := cSession.Snapshot()
		goSnap := goSession.Snapshot()
		compareCanvasSnapshots(t, cSnap, goSnap)

		hit := hitOf(t, cSnap, "Canvas Edit")
		if hit.Bounds.Width != 220 || hit.Bounds.Height != 140 {
			t.Fatalf("canvas hit bounds = %v, want 220x140", hit.Bounds)
		}
		if !hit.Focusable || hit.Role != gfx.RoleButton {
			t.Fatalf("canvas hit = %+v, want focusable button", hit)
		}
		// The overflowing rounded block stays outside the element clip.
		clipped := false
		for _, prim := range cSnap.Primitives {
			if colorNear(prim.Color, ui.LightTheme().Success) && approx(prim.Bounds.Width, 80) {
				clipped = prim.Clipped && rectClose(prim.Clip, hit.Bounds)
			}
		}
		if !clipped {
			t.Fatal("overflow rounded primitive was not clipped to the element rectangle")
		}
		foundClippedText := false
		for _, text := range cSnap.Texts {
			if text.Value == "Clipped edge" {
				foundClippedText = text.HasClip && rectClose(text.ClipOf, hit.Bounds)
			}
		}
		if !foundClippedText {
			t.Fatal("overflow text was not clipped to the element rectangle")
		}

		cImage, err := cSession.Image()
		if err != nil {
			if errors.Is(err, headless.ErrNoRenderer) {
				t.Logf("canvas pixels unavailable at scale %g without -tags vivahead: %v", scale, err)
				continue
			}
			t.Fatalf("C canvas image: %v", err)
		}
		goImage, err := goSession.Image()
		if err != nil {
			t.Fatalf("Go canvas image: %v", err)
		}
		compareImages(t, cImage, goImage)
		if scale == 1 {
			theme := ui.LightTheme()
			at := func(x, y float32) (int, int) {
				return int(x*float32(scale) + 0.5), int(y*float32(scale) + 0.5)
			}
			insideX, insideY := at(hit.Bounds.X+190, hit.Bounds.Y+35)
			r, g, b := rgb8(theme.Success)
			pixelNear(t, cImage, insideX, insideY, r, g, b, "overflow block inside clip")
			outsideX, outsideY := at(hit.Bounds.X+225, hit.Bounds.Y+35)
			r, g, b = rgb8(theme.Background)
			pixelNear(t, cImage, outsideX, outsideY, r, g, b, "overflow block outside clip")
		}
	}
}

// Supplying the frame timestamp in VivaPaintInfo must not make a static
// canvas time-dependent. Exercise the memoized View path, not slot.Draw.
func TestCanvasStaticPaintMemo(t *testing.T) {
	lib := openCanvasLibrary(t)
	slot := mountCanvas(t, lib, 0)
	paints := func() int32 {
		return canvasCall(t, lib, "viva_canvas_stat", slot.InstancePointer(), 1, 0)
	}
	session := openHeadlessView(t, func() {
		ui.Column().Fill().Children(slot.View)
	}, ui.PageConfig{}, headless.Options{Scale: 1, ReferenceText: true})
	if got := paints(); got != 1 {
		t.Fatalf("initial paint callbacks = %d, want 1", got)
	}
	for frame, want := range []int32{1, 2, 2} {
		if frame == 1 {
			slot.Invalidate()
		}
		if err := session.Frame(); err != nil {
			t.Fatal(err)
		}
		if got := paints(); got != want {
			t.Fatalf("paint callbacks = %d, want %d", got, want)
		}
		hitOf(t, session.Snapshot(), "Canvas Edit")
	}
}

func TestCanvasHitFocusKeyboard(t *testing.T) {
	lib := openCanvasLibrary(t)
	slot := mountCanvas(t, lib, 0)
	page := ui.NewPage(ui.PageConfig{View: func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	}})
	cfg := app.Config{Width: 320, Height: 260, Invalidator: new(app.Invalidator)}
	driver, err := app.NewDriver(desktop.Configure(page, cfg), nil)
	if err != nil {
		t.Fatalf("NewDriver: %v", err)
	}
	t.Cleanup(driver.Close)
	snap := driver.Snapshot()
	hit := hitOf(t, snap, "Canvas Edit")
	if hit.Bounds.Width != 220 || hit.Bounds.Height != 140 {
		t.Fatalf("canvas hit bounds = %v", hit.Bounds)
	}
	node := accessNodeByLabel(t, driver.Accessibility(), "Canvas Edit")
	if node.Role != gfx.RoleButton || !node.Focusable {
		t.Fatalf("canvas accessibility = %+v", node)
	}
	cx, cy := hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2
	if err := driver.Move(cx, cy); err != nil {
		t.Fatalf("Move: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after move: %v", err)
	}
	if err := driver.Press(cx, cy, gfx.PointerButtonPrimary); err != nil {
		t.Fatalf("Press: %v", err)
	}
	if err := driver.Release(cx, cy, gfx.PointerButtonPrimary); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if err := driver.Paint(); err != nil {
		t.Fatalf("Paint after click: %v", err)
	}
	if node := accessNodeByLabel(t, driver.Accessibility(), "Canvas Edit"); !node.Focused {
		t.Fatalf("canvas control not focused after click: %+v", node)
	}
	if got := canvasCall(t, lib, "viva_canvas_stat", slot.InstancePointer(), 3, 0); got != 0 {
		t.Fatalf("key events before key = %d", got)
	}
	if err := driver.Key(gfx.KeySpace, 0); err != nil {
		t.Fatalf("Key: %v", err)
	}
	if got := canvasCall(t, lib, "viva_canvas_stat", slot.InstancePointer(), 3, 0); got < 1 {
		t.Fatalf("canvas control got no key event after focus: %d", got)
	}
}

func TestCanvasPhaseMalformedAndStaleRejection(t *testing.T) {
	lib := openCanvasLibrary(t)
	// Probe bits: 1 wrong-phase declaration, 2 paint validation, 4 malformed
	// draw args, 8 duplicate pending draw, 16 text and path command limits.
	slot := mountCanvas(t, lib, 1|2|4|8|16)
	instance := slot.InstancePointer()
	warmHeadless(t)
	session := openHeadlessView(t, func() {
		ui.Column().Fill().Children(func() { slot.Draw() })
	}, ui.PageConfig{}, headless.Options{Scale: 1, ReferenceText: true})
	_ = session.Snapshot()

	want := func(which uint32, status capi.Status, what string) {
		t.Helper()
		got := capi.Status(canvasCall(t, lib, "viva_canvas_stat", instance, uint64(which), 0))
		if got != status {
			t.Fatalf("%s = %s, want %s", what, got, status)
		}
	}
	want(0, capi.StatusWrongPhase, "paint op during declaration")
	want(16, capi.StatusWrongPhase, "declaration op during paint (slot)")
	want(16+8, capi.StatusWrongPhase, "declaration op during paint (layout)")
	for _, index := range []uint32{1, 2, 3, 4, 5, 6, 7, 9} {
		want(16+index, capi.StatusInvalidArg, "malformed paint args probe")
	}
	want(16+10, capi.StatusLimit, "oversized paint text span")
	if got := canvasCall(t, lib, "viva_canvas_stat", instance, 16+11, 0); got != 7 {
		t.Fatalf("full path draws within the command budget = %d, want 7", got)
	}
	want(16+12, capi.StatusLimit, "path command budget exhausted")
	for _, index := range []uint32{0, 1, 2, 4} {
		want(32+index, capi.StatusInvalidArg, "malformed/duplicate draw args probe")
	}
	want(32+3, capi.StatusOK, "first valid pending draw")
	if got := canvasCall(t, lib, "viva_canvas_stat", instance, 1, 0); got <= 0 {
		t.Fatalf("paint callback calls = %d, want > 0", got)
	}
	want(4, 0, "paint info mismatch flag")
	want(5, 1, "registered image handle")
	before := canvasCall(t, lib, "viva_canvas_stat", instance, 1, 0)

	for which, what := range []string{"paint op with returned paint ctx", "declaration op with returned paint ctx", "paint op with returned declaration ctx"} {
		st := capi.Status(canvasCall(t, lib, "viva_canvas_stale_probe", instance, uint64(which), 0))
		if st != capi.StatusStaleCtx {
			t.Fatalf("%s = %s, want STALE_CTX", what, st)
		}
	}
	if after := canvasCall(t, lib, "viva_canvas_stat", instance, 1, 0); after != before {
		t.Fatalf("stale probe called paint callback: before=%d after=%d", before, after)
	}
	if stats := capi.Stats(); stats.RejectedWrongPhase == 0 || stats.PaintRect == 0 || stats.PaintRounded == 0 ||
		stats.PaintPath == 0 || stats.PaintText == 0 || stats.PaintImage == 0 || stats.Draw == 0 {
		t.Fatalf("canvas counters not recorded: %+v", stats)
	}
}

func TestCanvasPaintGrid(t *testing.T) {
	warmHeadless(t)
	lib := openCanvasLibrary(t)
	const probe = 32
	first, other := mountCanvas(t, lib, probe), mountCanvas(t, lib, probe)
	var reference gfx.Canvas
	width, height := reference.MonoCellSize(15, gfx.MonoSystem)
	theme := ui.LightTheme()
	fade := func(c gfx.Color) gfx.Color { c.Alpha *= 0.5; return c }
	check := func(slot *capi.Instance) uint32 {
		t.Helper()
		before := capi.Stats()
		instance := slot.InstancePointer()
		calls := canvasCall(t, lib, "viva_canvas_stat", instance, 1, 0)
		session := openHeadlessView(t, func() {
			ui.Column().Fill().PadSides(10, 10, 10, 10).Opacity(0.5).Children(func() { slot.Draw() })
		}, ui.PageConfig{}, headless.Options{Scale: 1, ReferenceText: true})
		var owner uint32
		for frame := 0; frame < 2; frame++ {
			if frame != 0 {
				slot.Invalidate()
				if err := session.Frame(); err != nil {
					t.Fatal(err)
				}
			}
			if line := canvasCall(t, lib, "viva_canvas_stat", instance, 6, 0); line != 0 {
				t.Fatalf("grid probe failed at viva_canvas_client.c:%d", line)
			}
			snap := session.Snapshot()
			if len(snap.Texts) != 2 || len(snap.Runs) != 3 {
				t.Fatalf("expected exactly one committed batch, got %d rows, %d runs", len(snap.Texts), len(snap.Runs))
			}
			a, b := snap.Texts[0], snap.Texts[1]
			if frame == 0 {
				owner = a.Identity.Owner
			}
			if owner&(1<<31) == 0 || a.Identity != (gfx.TextIdentity{Owner: owner, Item: 0x123456789abcdef0}) || b.Identity != (gfx.TextIdentity{}) {
				t.Fatalf("grid identities: %+v, %+v (first owner %d)", a.Identity, b.Identity, owner)
			}
			if a.Value != "->界" || b.Value != "Z" || !a.Style.Mono || a.Style.MonoFace != gfx.MonoSystem || a.Style.Size != 15 ||
				a.Style.Color != fade(theme.Foreground) || a.CellWidth != width || b.CellWidth != width || !a.HasClip ||
				!rectClose(a.Bounds, gfx.Rect{X: 13, Y: 14, Width: 12 * width, Height: height}) || b.Bounds.Y != 14+height {
				t.Fatalf("grid text or bounds: %+v, %+v; reference cell %gx%g", a, b, width, height)
			}
			runs := snap.TextRuns(a)
			if len(runs) != 2 || runs[0] != (gfx.TextRun{Bytes: 2, Cells: 2, Italic: true, Ligatures: true, Weight: 0.4, Color: fade(ui.RGBA(12, 34, 56, 128.0/255))}) ||
				runs[1] != (gfx.TextRun{Column: 5, Bytes: 3, Cells: 2, Underline: true, Strike: true, Color: fade(theme.Primary)}) ||
				b.RunCount != 1 || snap.TextRuns(b)[0].Color != fade(theme.Foreground) {
				t.Fatalf("grid runs: %+v", snap.Runs)
			}
		}
		for _, which := range []uint64{3, 4} {
			if got := capi.Status(canvasCall(t, lib, "viva_canvas_stale_probe", instance, which, 0)); got != capi.StatusStaleCtx {
				t.Fatalf("stale grid/mono probe %d: %s", which, got)
			}
		}
		n := int64(canvasCall(t, lib, "viva_canvas_stat", instance, 1, 0) - calls)
		after := capi.Stats()
		if n < 2 || after.PaintGrid-before.PaintGrid != n || after.PaintGridLines-before.PaintGridLines != 2*n ||
			after.PaintGridRuns-before.PaintGridRuns != 3*n || after.MonoCell-before.MonoCell != 2*n ||
			after.RejectedLimit-before.RejectedLimit < 4*n || after.DrawCallbackErrors != before.DrawCallbackErrors {
			t.Fatalf("paints=%d, grid batches/lines/runs=%d/%d/%d, measurements=%d, limits=%d", n, after.PaintGrid-before.PaintGrid,
				after.PaintGridLines-before.PaintGridLines, after.PaintGridRuns-before.PaintGridRuns, after.MonoCell-before.MonoCell, after.RejectedLimit-before.RejectedLimit)
		}
		return owner
	}
	a, b := check(first), check(other)
	if a == b {
		t.Fatalf("two plugin instances share grid owner %d", a)
	}
	if err := first.Disable(); err != nil {
		t.Fatal(err)
	}
	if err := first.Enable(); err != nil {
		t.Fatal(err)
	}
	if st := canvasCall(t, lib, "viva_canvas_set_probe", first.InstancePointer(), probe, 0); st != 0 {
		t.Fatal(capi.Status(st))
	}
	if c := check(first); c == a || c == b {
		t.Fatalf("fresh instance reused owner %d", c)
	}
}

func TestCanvasPendingDrawWithoutElementRejected(t *testing.T) {
	lib := openCanvasLibrary(t)
	slot, err := capi.Mount(lib.entry)
	if err != nil {
		t.Fatalf("Mount canvas client: %v", err)
	}
	t.Cleanup(func() { _ = slot.Close() })
	if st := canvasCall(t, lib, "viva_canvas_set_scene", slot.InstancePointer(), 2, 0); st != 0 {
		t.Fatalf("set scene 2: %s", capi.Status(st))
	}
	page := ui.NewPage(ui.PageConfig{View: func() {
		ui.Column().Fill().Children(func() { slot.View() })
	}})
	cfg := app.Config{Width: 300, Height: 240, Invalidator: new(app.Invalidator)}
	driver, err := app.NewDriver(desktop.Configure(page, cfg), nil)
	if err != nil {
		t.Fatalf("NewDriver: %v", err)
	}
	t.Cleanup(driver.Close)
	before := capi.Stats().DrawCallbacks
	_ = driver.Snapshot()
	if err := capi.LastError(); err == nil || !strings.Contains(err.Error(), "draw was left pending") {
		t.Fatalf("pending draw error = %v, want draw left pending", err)
	}
	if slot.State() == capi.StateActive {
		t.Fatalf("slot still active after pending draw error")
	}
	if after := capi.Stats().DrawCallbacks; after != before {
		t.Fatalf("pending draw callback ran %d times", after-before)
	}
}
