//go:build !android

package linux

import (
	"bytes"
	"testing"
	"time"
	"unsafe"

	"github.com/vivaui/viva/internal/platform/windowframe"

	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/raster"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

type putCall struct {
	width, height uint16
	x, y          int16
	depth         uint8
	data          []byte
}

// fakePutImageAPI records what a CPU renderer sends. capture off leaves the
// pixels alone, for allocation measurements.
func fakePutImageAPI(calls *[]putCall, capture bool) *xcbAPI {
	return &xcbAPI{
		generateID: func(uintptr) uint32 { return 1 },
		createGC:   func(uintptr, uint32, uint32, uint32, *uint32) xcbVoidCookie { return xcbVoidCookie{} },
		freeGC:     func(uintptr, uint32) xcbVoidCookie { return xcbVoidCookie{} },
		flush:      func(uintptr) int32 { return 0 },
		requestCheck: func(uintptr, xcbVoidCookie) *xcbGenericError {
			return nil
		},
		putImage: func(_ uintptr, _ uint8, _ uint32, _ uint32, width, height uint16, x, y int16, _ uint8, depth uint8, length uint32, data *byte) xcbVoidCookie {
			call := putCall{width: width, height: height, x: x, y: y, depth: depth}
			if capture {
				call.data = append([]byte(nil), unsafe.Slice(data, int(length))...)
				*calls = append(*calls, call)
			}
			return xcbVoidCookie{}
		},
	}
}

func testCPUWindow(canvas *raster.Canvas, calls *[]putCall, capture bool) *cpuWindowRenderer {
	return &cpuWindowRenderer{
		scene: &softScene{Canvas: canvas, Scale: 1, Clear: scene.Color{Alpha: 1}},
		win:   &window{api: fakePutImageAPI(calls, capture), connection: 1, id: 2},
		gc:    3,
		depth: 24,
		scale: 1,
		full:  true,
	}
}

func patternedCanvas(width, height int) *raster.Canvas {
	canvas := raster.NewCanvas(width, height)
	for i := range canvas.Pix {
		canvas.Pix[i] = byte(i * 7)
	}
	return canvas
}

// A damaged rectangle narrower than the canvas is packed into the scratch
// buffer row by row, and what the server receives is exactly those canvas
// pixels at the rectangle's place.
func TestCPUWindowPushPacksTheDamagedRectangle(t *testing.T) {
	canvas := patternedCanvas(8, 6)
	var calls []putCall
	renderer := testCPUWindow(canvas, &calls, true)
	damage := render.Scissor{Left: 2, Top: 1, Right: 6, Bottom: 4}

	if err := renderer.push(canvas, damage); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 {
		t.Fatalf("%d requests, want 1", len(calls))
	}
	call := calls[0]
	if call.width != 4 || call.height != 3 || call.x != 2 || call.y != 1 || call.depth != 24 {
		t.Fatalf("request %dx%d at %d,%d depth %d", call.width, call.height, call.x, call.y, call.depth)
	}
	want := make([]byte, 4*4*3)
	for row := range 3 {
		from := (1+row)*canvas.Stride + 2*4
		copy(want[row*16:(row+1)*16], canvas.Pix[from:from+16])
	}
	if !bytes.Equal(call.data, want) {
		t.Fatalf("sent pixels differ from the canvas: %v", call.data)
	}
	if cap(renderer.scratch) == 0 {
		t.Fatal("a narrow rectangle was not packed")
	}
}

// A rectangle as wide as the canvas is sent straight from the canvas rows,
// without the scratch copy.
func TestCPUWindowPushSendsFullWidthRowsDirectly(t *testing.T) {
	canvas := patternedCanvas(8, 6)
	var calls []putCall
	renderer := testCPUWindow(canvas, &calls, true)
	damage := render.Scissor{Left: 0, Top: 2, Right: 8, Bottom: 5}

	if err := renderer.push(canvas, damage); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 {
		t.Fatalf("%d requests, want 1", len(calls))
	}
	if renderer.scratch != nil {
		t.Fatal("a full-width rectangle was copied")
	}
	want := canvas.Pix[2*canvas.Stride : 5*canvas.Stride]
	if !bytes.Equal(calls[0].data, want) {
		t.Fatal("sent pixels differ from the canvas rows")
	}
}

// present paints the pending damage, sends it, and leaves nothing pending; a
// second present with no new frame sends nothing.
func TestCPUWindowPresentPaintsAndClearsDamage(t *testing.T) {
	canvas := raster.NewCanvas(8, 6)
	var calls []putCall
	renderer := testCPUWindow(canvas, &calls, true)
	renderer.scene.Rects = []render.Rectangle{{
		Kind:   scene.KindRectangle,
		Bounds: scene.Rect{Width: 8, Height: 6},
		Color:  scene.Color{Red: 1, Alpha: 1},
	}}
	renderer.scene.DamageAll()

	if err := renderer.present(); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 {
		t.Fatalf("%d requests, want 1", len(calls))
	}
	if call := calls[0]; call.width != 8 || call.height != 6 {
		t.Fatalf("sent %dx%d, want the whole 8x6 canvas", call.width, call.height)
	}
	// The scene's red reached the server: BGRA order.
	if pixel := calls[0].data[:4]; pixel[0] != 0 || pixel[1] != 0 || pixel[2] != 255 {
		t.Fatalf("first pixel %v, want red", pixel)
	}
	if renderer.scene.Pending() {
		t.Fatal("damage remains after present")
	}
	if err := renderer.present(); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 {
		t.Fatalf("a present with no damage sent %d requests", len(calls)-1)
	}
	if renderer.rebuilds != 1 || renderer.partials != 0 {
		t.Fatalf("counters rebuilds=%d partials=%d", renderer.rebuilds, renderer.partials)
	}
}

// presentFull paints and sends the whole canvas even when no damage is
// pending, as after the display server discarded the window's pixels.
func TestCPUWindowPresentFullSendsEverything(t *testing.T) {
	canvas := raster.NewCanvas(8, 6)
	var calls []putCall
	renderer := testCPUWindow(canvas, &calls, true)
	renderer.scene.Rects = []render.Rectangle{{
		Kind:   scene.KindRectangle,
		Bounds: scene.Rect{Width: 8, Height: 6},
		Color:  scene.Color{Green: 1, Alpha: 1},
	}}
	renderer.scene.DamageAll()
	if err := renderer.present(); err != nil {
		t.Fatal(err)
	}

	if err := renderer.presentFull(); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 {
		t.Fatalf("%d requests, want 2", len(calls))
	}
	if call := calls[1]; call.width != 8 || call.height != 6 {
		t.Fatalf("presentFull sent %dx%d", call.width, call.height)
	}
}

// A steady window that redraws the same scene and presents it allocates
// nothing: the scene, the scratch buffer and the rasterizer are retained.
func TestCPUWindowSteadyPresentAllocatesNothing(t *testing.T) {
	canvas := raster.NewCanvas(64, 48)
	var calls []putCall
	renderer := testCPUWindow(canvas, &calls, false)
	rects := []render.Rectangle{{Kind: scene.KindRectangle, Bounds: scene.Rect{Width: 64, Height: 48}, Color: scene.Color{Red: 0.2, Green: 0.3, Blue: 0.4, Alpha: 1}}}
	frame := platform.Frame{Update: render.Update{Count: 1, Rebuild: true}, Rectangles: rects}
	steady := func() {
		if _, err := renderer.apply(frame); err != nil {
			t.Fatal(err)
		}
		if err := renderer.present(); err != nil {
			t.Fatal(err)
		}
	}
	steady()
	// The first present may grow the rasterizer's scratch lists; measure after it.
	if allocs := testing.AllocsPerRun(50, steady); allocs != 0 {
		t.Fatalf("%g allocations per steady present, want 0", allocs)
	}
}

// BenchmarkCPUWindowPresent measures the presenter around the rasterizer: a
// whole-window repaint, and the band a text field redraws as the user types.
// PutImage is a no-op here, so the numbers cover the scene paint and the copy
// into the request, not the X server.
func BenchmarkCPUWindowPresent(b *testing.B) {
	canvas := raster.NewCanvas(1280, 800)
	var calls []putCall
	renderer := testCPUWindow(canvas, &calls, false)
	renderer.scene.Rects = []render.Rectangle{
		{Kind: scene.KindRectangle, Bounds: scene.Rect{Width: 1280, Height: 800}, Color: scene.Color{Red: 0.97, Green: 0.97, Blue: 0.98, Alpha: 1}},
		{Kind: scene.KindRectangle, Bounds: scene.Rect{Width: 220, Height: 800}, Color: scene.Color{Red: 0.93, Green: 0.94, Blue: 0.96, Alpha: 1}},
	}
	for i := range 24 {
		renderer.scene.Rects = append(renderer.scene.Rects, render.Rectangle{
			Kind: scene.KindRectangle, Bounds: scene.Rect{X: 12, Y: float32(40 + i*28), Width: 196, Height: 24},
			Color: scene.Color{Red: 0.1, Green: 0.25, Blue: 0.9, Alpha: 0.12}, Radius: 6,
		})
	}
	b.Run("full", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(1280 * 800 * 4)
		for range b.N {
			renderer.scene.DamageAll()
			if err := renderer.present(); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("typing", func(b *testing.B) {
		damage := render.Scissor{Left: 260, Top: 300, Right: 460, Bottom: 332}
		b.ReportAllocs()
		b.SetBytes(int64((damage.Right - damage.Left) * (damage.Bottom - damage.Top) * 4))
		for range b.N {
			renderer.scene.Damage.Set(damage)
			if err := renderer.present(); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// framedCPUWindow makes a CPU renderer of a 100x80 window with the standard
// margin and a content rectangle, without an X server or text services.
func framedCPUWindow(t *testing.T) (*cpuWindowRenderer, *[]putCall) {
	t.Helper()
	const width, height, margin = 100, 80, 24
	var calls []putCall
	content := raster.NewCanvas(int(windowframe.ContentSize(width, margin)), int(windowframe.ContentSize(height, margin)))
	renderer := &cpuWindowRenderer{
		scene: &softScene{Canvas: content, Scale: 1, Clear: scene.Color{Alpha: 1}, Rects: []render.Rectangle{{
			Kind:   scene.KindRectangle,
			Bounds: scene.Rect{Width: float32(content.Width), Height: float32(content.Height)},
			Color:  scene.Color{Red: 0.2, Green: 0.4, Blue: 0.8, Alpha: 1},
		}}},
		win: &window{api: fakePutImageAPI(&calls, true), connection: 1, id: 2},
		gc:  3, depth: 32, margin: margin, width: width, height: height, scale: 1, full: true,
	}
	renderer.out = raster.NewCanvas(width, height)
	renderer.scene.DamageAll()
	return renderer, &calls
}

func outPixel(canvas *raster.Canvas, x, y int) [4]byte {
	index := y*canvas.Stride + x*4
	return [4]byte{canvas.Pix[index], canvas.Pix[index+1], canvas.Pix[index+2], canvas.Pix[index+3]}
}

// A window with a drawn frame presents the content over the shadow in a 32-bit
// picture: the margin is transparent away from the content, the shadow is
// visible next to it, and the content's rounded corner skips to the shadow.
func TestCPUWindowComposesTheDrawnFrame(t *testing.T) {
	renderer, calls := framedCPUWindow(t)
	if err := renderer.present(); err != nil {
		t.Fatal(err)
	}
	out := renderer.out
	if len(*calls) != 1 || (*calls)[0].width != 100 || (*calls)[0].height != 80 || (*calls)[0].depth != 32 {
		t.Fatalf("a framed present sent %+v, want the whole 100x80 window at depth 32", *calls)
	}
	content := [4]byte{204, 102, 51, 255} // blue 0.8, green 0.4, red 0.2, opaque
	if got := outPixel(out, 50, 40); got != content {
		t.Fatalf("content center = %v, want %v", got, content)
	}
	if got := outPixel(out, 1, 1); got[3] != 0 {
		t.Fatalf("a far margin pixel has alpha %d, want 0", got[3])
	}
	if got := outPixel(out, 23, 40); got[3] == 0 {
		t.Fatal("the shadow next to the content is transparent")
	}
	if got := outPixel(out, 24, 24); got == content {
		t.Fatal("the content's rounded corner is drawn as square content")
	}
	if got := outPixel(out, 37, 37); got != content {
		t.Fatalf("a pixel inside the rounded corner = %v, want content", got)
	}
}

// A damaged rectangle is composed into the window picture at the margin's
// offset, and only that rectangle is sent to the server.
func TestCPUWindowComposesPartialDamage(t *testing.T) {
	renderer, calls := framedCPUWindow(t)
	if err := renderer.present(); err != nil {
		t.Fatal(err)
	}
	renderer.scene.Damage.Set(render.Scissor{Left: 10, Top: 5, Right: 18, Bottom: 11})
	if err := renderer.present(); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 2 {
		t.Fatalf("%d requests, want 2", len(*calls))
	}
	call := (*calls)[1]
	if call.width != 8 || call.height != 6 || call.x != 34 || call.y != 29 {
		t.Fatalf("damage sent as %dx%d at %d,%d, want 8x6 at 34,29", call.width, call.height, call.x, call.y)
	}
}

// Damage that reaches a rounded corner is composed again from the content and
// the cached shadow, so the corner does not become square.
func TestCPUWindowComposesDamageInARoundedCorner(t *testing.T) {
	renderer, _ := framedCPUWindow(t)
	if err := renderer.present(); err != nil {
		t.Fatal(err)
	}
	content := outPixel(renderer.out, 50, 40)
	renderer.scene.Damage.Set(render.Scissor{Left: 0, Top: 0, Right: 11, Bottom: 11})
	if err := renderer.present(); err != nil {
		t.Fatal(err)
	}
	if got := outPixel(renderer.out, 24, 24); got == content {
		t.Fatal("damage in the corner drew square content")
	}
}

// Taking the frame margin away drops the composed canvas and presents the scene
// itself, which then covers the whole window.
func TestCPUWindowDropsTheFrameMargin(t *testing.T) {
	renderer, calls := framedCPUWindow(t)
	if err := renderer.present(); err != nil {
		t.Fatal(err)
	}
	if err := renderer.setFrameMargin(0); err != nil {
		t.Fatal(err)
	}
	if renderer.alpha() || renderer.out != nil || renderer.frameMargin() != 0 {
		t.Fatalf("margin 0 left alpha=%v out=%v margin=%d", renderer.alpha(), renderer.out != nil, renderer.frameMargin())
	}
	if err := renderer.resize(renderer.width, renderer.height); err != nil {
		t.Fatal(err)
	}
	if err := renderer.present(); err != nil {
		t.Fatal(err)
	}
	call := (*calls)[len(*calls)-1]
	if call.width != 100 || call.height != 80 || call.depth != 32 {
		t.Fatalf("a marginless present sent %dx%d depth %d", call.width, call.height, call.depth)
	}
}

// BenchmarkCPUWindowFramePresent measures composing a framed window: the full
// pass draws the shadow and masks four corners; a typing band copies only its
// damage. PutImage is a no-op here.
func BenchmarkCPUWindowFramePresent(b *testing.B) {
	const width, height, margin = 1280, 800, 24
	var calls []putCall
	content := raster.NewCanvas(int(windowframe.ContentSize(width, margin)), int(windowframe.ContentSize(height, margin)))
	renderer := &cpuWindowRenderer{
		scene: &softScene{Canvas: content, Scale: 1, Clear: scene.Color{Alpha: 1}, Rects: []render.Rectangle{{
			Kind:   scene.KindRectangle,
			Bounds: scene.Rect{Width: float32(content.Width), Height: float32(content.Height)},
			Color:  scene.Color{Red: 0.2, Green: 0.4, Blue: 0.8, Alpha: 1},
		}}},
		win: &window{api: fakePutImageAPI(&calls, false), connection: 1, id: 2},
		gc:  3, depth: 32, margin: margin, width: width, height: height, scale: 1, full: true,
	}
	renderer.out = raster.NewCanvas(width, height)
	renderer.scene.DamageAll()
	renderer.present()
	b.Run("full", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(width * height * 4)
		for range b.N {
			renderer.scene.DamageAll()
			renderer.full = true
			if err := renderer.present(); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("typing", func(b *testing.B) {
		damage := render.Scissor{Left: 260, Top: 300, Right: 460, Bottom: 332}
		b.ReportAllocs()
		b.SetBytes(int64((damage.Right - damage.Left) * (damage.Bottom - damage.Top) * 4))
		for range b.N {
			renderer.full = false
			renderer.scene.Damage.Set(damage)
			if err := renderer.present(); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// Two damaged rectangles far apart are painted and sent as two requests of
// their own pixels, not as the box around both.
func TestCPUWindowSendsDistantDamageSeparately(t *testing.T) {
	canvas := raster.NewCanvas(64, 48)
	var calls []putCall
	renderer := testCPUWindow(canvas, &calls, true)
	renderer.scene.Rects = []render.Rectangle{{Kind: scene.KindRectangle, Bounds: scene.Rect{Width: 64, Height: 48}, Color: scene.Color{Red: 1, Alpha: 1}}}
	renderer.scene.DamageAll()
	if err := renderer.present(); err != nil {
		t.Fatal(err)
	}
	caret := render.Scissor{Left: 4, Top: 30, Right: 6, Bottom: 40}
	clock := render.Scissor{Left: 50, Top: 2, Right: 62, Bottom: 8}
	renderer.scene.Damage.Add(caret)
	renderer.scene.Damage.Add(clock)
	if err := renderer.present(); err != nil {
		t.Fatal(err)
	}
	sent := calls[1:]
	if len(sent) != 2 {
		t.Fatalf("%d requests for two distant changes, want 2: %+v", len(sent), sent)
	}
	area := 0
	for _, call := range sent {
		area += int(call.width) * int(call.height)
	}
	if want := 2*10 + 12*6; area != want {
		t.Fatalf("sent %d pixels for a caret and a clock, want %d", area, want)
	}
}

// Only VIVA_LINUX_RENDERER=vulkan selects the software Vulkan device; other
// values are ignored like an unset variable.
func TestLinuxRendererEnvOnlySelectsVulkan(t *testing.T) {
	previous := invalidRendererReported.Swap(true)
	defer invalidRendererReported.Store(previous)
	for value, want := range map[string]bool{"": false, "vulkan": true, "dev-opengl": false} {
		t.Setenv("VIVA_LINUX_RENDERER", value)
		if got := vulkanRenderingRequested(); got != want {
			t.Fatalf("VIVA_LINUX_RENDERER=%q: vulkanRenderingRequested() = %v, want %v", value, got, want)
		}
	}
}

// A caret inserted and removed in the middle of the scene is a suffix update
// that shifts every later slot; the CPU renderer sends only the caret's pixels
// to the server, never the shifted shapes.
func TestCPUWindowPresentsOnlyTheCaretOnASuffixUpdate(t *testing.T) {
	canvas := raster.NewCanvas(64, 48)
	var calls []putCall
	renderer := testCPUWindow(canvas, &calls, true)
	rect := func(id scene.ID, x, y, width, height float32, color scene.Color) render.Rectangle {
		return render.Rectangle{ID: id, Kind: scene.KindRectangle, Bounds: scene.Rect{X: x, Y: y, Width: width, Height: height}, Color: color}
	}
	background := rect(1, 0, 0, 64, 48, scene.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1})
	left := rect(2, 2, 2, 20, 10, scene.Color{Blue: 1, Alpha: 1})
	right := rect(3, 40, 30, 20, 10, scene.Color{Green: 1, Alpha: 1})
	base := []render.Rectangle{background, left, right}
	renderer.scene.Rects = base
	renderer.scene.DamageAll()
	if err := renderer.present(); err != nil {
		t.Fatal(err)
	}
	caret := rect(4, 4, 30, 2, 10, scene.Color{Alpha: 1})
	withCaret := []render.Rectangle{background, left, caret, right}
	before := len(calls)
	if _, err := renderer.scene.Apply(platform.Frame{Update: render.Update{First: 1, Count: len(withCaret) - 1}, Rectangles: withCaret}); err != nil {
		t.Fatal(err)
	}
	if err := renderer.present(); err != nil {
		t.Fatal(err)
	}
	sent := calls[before:]
	if len(sent) != 1 || sent[0].width != 2 || sent[0].height != 10 || sent[0].x != 4 || sent[0].y != 30 {
		t.Fatalf("inserting a caret sent %+v, want only the 2x10 caret at 4,30", sent)
	}
	before = len(calls)
	if _, err := renderer.scene.Apply(platform.Frame{Update: render.Update{First: 1, Count: len(base) - 1, Shrink: true}, Rectangles: base}); err != nil {
		t.Fatal(err)
	}
	if err := renderer.present(); err != nil {
		t.Fatal(err)
	}
	sent = calls[before:]
	if len(sent) != 1 || sent[0].width != 2 || sent[0].height != 10 || sent[0].x != 4 || sent[0].y != 30 {
		t.Fatalf("removing a caret sent %+v, want only the 2x10 caret at 4,30", sent)
	}
}

// BenchmarkCPUWindowCaretBlink measures one caret inserted and removed in the
// middle of a scene, the suffix update a blinking text caret produces: only
// the caret's rectangle is painted and sent.
func BenchmarkCPUWindowCaretBlink(b *testing.B) {
	const width, height = 1280, 800
	canvas := raster.NewCanvas(width, height)
	var calls []putCall
	renderer := testCPUWindow(canvas, &calls, false)
	rect := func(id scene.ID, x, y, w, h float32, color scene.Color) render.Rectangle {
		return render.Rectangle{ID: id, Kind: scene.KindRectangle, Bounds: scene.Rect{X: x, Y: y, Width: w, Height: h}, Color: color}
	}
	background := rect(1, 0, 0, width, height, scene.Color{Red: 0.97, Green: 0.97, Blue: 0.98, Alpha: 1})
	base := []render.Rectangle{background}
	for i := range 256 {
		base = append(base, rect(scene.ID(2+i), 12, float32(10+i*3), float32(60+i%37), 2.5, scene.Color{Red: 0.2, Green: 0.3, Blue: 0.4, Alpha: 1}))
	}
	caret := rect(scene.ID(1000), 600, 400, 2, 16, scene.Color{Alpha: 1})
	withCaret := make([]render.Rectangle, 0, len(base)+1)
	withCaret = append(withCaret, base[:128]...)
	withCaret = append(withCaret, caret)
	withCaret = append(withCaret, base[128:]...)
	grow := platform.Frame{Update: render.Update{First: 128, Count: len(withCaret) - 128}, Rectangles: withCaret}
	shrink := platform.Frame{Update: render.Update{First: 128, Count: len(base) - 128, Shrink: true}, Rectangles: base}
	renderer.scene.Rects = base
	renderer.scene.DamageAll()
	renderer.present()
	b.ReportAllocs()
	b.SetBytes(2 * 16 * 4)
	for i := 0; i < b.N; i++ {
		frame := shrink
		if i%2 == 0 {
			frame = grow
		}
		if _, err := renderer.scene.Apply(frame); err != nil {
			b.Fatal(err)
		}
		if err := renderer.present(); err != nil {
			b.Fatal(err)
		}
	}
}

// The packing buffer a narrow rectangle needed is given back once the window
// has been idle, and nothing more is due after that.
func TestCPUWindowTrimsThePackingBufferWhenIdle(t *testing.T) {
	canvas := patternedCanvas(8, 6)
	var calls []putCall
	renderer := testCPUWindow(canvas, &calls, true)
	if _, due := renderer.trimDeadline(); due {
		t.Fatal("a renderer that packed nothing has a trim due")
	}
	before := time.Now()
	if err := renderer.push(canvas, render.Scissor{Left: 2, Top: 1, Right: 6, Bottom: 4}); err != nil {
		t.Fatal(err)
	}
	deadline, due := renderer.trimDeadline()
	if !due || deadline.Before(before.Add(platform.IdleTrimDelay)) {
		t.Fatalf("trim deadline %v (due %v), want %v after the push", deadline, due, platform.IdleTrimDelay)
	}
	renderer.trimIdle()
	if renderer.scratch != nil {
		t.Fatal("the packing buffer was kept after the idle trim")
	}
	if _, due := renderer.trimDeadline(); due {
		t.Fatal("a trim is still due after the trim")
	}
}

// An unmapped window gives back its canvases, and the next present paints and
// sends the whole window as it was.
func TestCPUWindowRepaintsAllAfterReleasingWhileUnmapped(t *testing.T) {
	renderer, calls := framedCPUWindow(t)
	if err := renderer.present(); err != nil {
		t.Fatal(err)
	}
	want := append([]byte(nil), renderer.out.Pix...)
	renderer.releaseUnmapped()
	if renderer.scene.Canvas.Pix != nil || renderer.out.Pix != nil {
		t.Fatal("an unmapped window kept its canvases")
	}
	if err := renderer.present(); err != nil {
		t.Fatal(err)
	}
	last := (*calls)[len(*calls)-1]
	if last.width != 100 || last.height != 80 {
		t.Fatalf("the present after the release sent %dx%d, want the whole 100x80 window", last.width, last.height)
	}
	if !bytes.Equal(renderer.out.Pix, want) {
		t.Fatal("the window drawn again differs from the window before the release")
	}
}

func TestCPUFrameTransientResize(t *testing.T) {
	r, _ := framedCPUWindow(t)
	for _, size := range [][2]uint32{{64, 49}, {49, 64}, {64, 48}, {1, 1}, {23, 80}, {32, 32}, {100, 80}} {
		if err := r.resize(size[0], size[1]); err != nil {
			t.Fatal(err)
		}
		if err := r.present(); err != nil {
			t.Fatal(err)
		}
		want := bytes.Clone(r.out.Pix)
		r.scene.DamageAll()
		if err := r.present(); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(want, r.out.Pix) {
			t.Fatalf("partial composition differs after resize to %v", size)
		}
	}
}
