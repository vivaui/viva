package linux

import (
	"bytes"
	"fmt"
	"os"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform/vulkan"
	"github.com/vivaui/viva/internal/platform/windowframe"

	"github.com/ebitengine/purego"

	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

type xcbGetImageCookie struct{ Sequence uint32 }

type xcbGetImageReply struct {
	ResponseType uint8
	Depth        uint8
	Sequence     uint16
	Length       uint32
	Visual       uint32
	Pad          [20]byte
}

// readWindowPixels reads a rectangle of a window through the X server, as
// another client sees it.
func readWindowPixels(t *testing.T, win *window, x, y int16, width, height uint16) []byte {
	t.Helper()
	pixels, depth := readX11Pixels(win.api, win.connection, win.id, x, y, width, height)
	if pixels == nil {
		t.Fatal("the X server returned no image")
	}
	if depth != win.depth {
		t.Fatalf("image depth %d, window depth %d", depth, win.depth)
	}
	if want := int(width) * int(height) * 4; len(pixels) < want {
		t.Fatalf("image has %d bytes, want at least %d", len(pixels), want)
	}
	return pixels
}

func readX11Pixels(api *xcbAPI, connection uintptr, drawable uint32, x, y int16, width, height uint16) ([]byte, uint8) {
	var getImage func(uintptr, uint8, uint32, int16, int16, uint16, uint16, uint32) xcbGetImageCookie
	purego.RegisterLibFunc(&getImage, api.library, "xcb_get_image")
	var getImageReply func(uintptr, xcbGetImageCookie, *unsafe.Pointer) *xcbGetImageReply
	purego.RegisterLibFunc(&getImageReply, api.library, "xcb_get_image_reply")
	var imageData func(*xcbGetImageReply) *byte
	purego.RegisterLibFunc(&imageData, api.library, "xcb_get_image_data")
	var dataLength func(*xcbGetImageReply) int32
	purego.RegisterLibFunc(&dataLength, api.library, "xcb_get_image_data_length")

	cookie := getImage(connection, xcbImageFormatZPixmap, drawable, x, y, width, height, ^uint32(0))
	var nativeError unsafe.Pointer
	reply := getImageReply(connection, cookie, &nativeError)
	if nativeError != nil {
		api.free(nativeError)
	}
	if reply == nil {
		return nil, 0
	}
	defer api.free(unsafe.Pointer(reply))
	length := int(dataLength(reply))
	return append([]byte(nil), unsafe.Slice(imageData(reply), length)...), reply.Depth
}

// With the CPU renderer forced, a window still opens and shows what the scene
// paints: the pixels read back from the server are the scene's colors, both in
// a partial update and outside it.
func TestSoftwareRendererOpensAWindow(t *testing.T) {
	if testing.Short() || os.Getenv("VIVA_LINUX_XCB_SMOKE") == "" {
		t.Skip("set VIVA_LINUX_XCB_SMOKE=1 with an X11 display")
	}
	t.Setenv("VIVA_SOFTWARE_RENDERING", "1")
	application := &linuxApplication{}
	blue := scene.Color{Blue: 1, Alpha: 1}
	control, err := application.OpenWindow(platform.Config{
		Title:      "Viva software smoke",
		Width:      64,
		Height:     48,
		WindowMode: platform.WindowTitled,
		Rectangles: []render.Rectangle{{Kind: scene.KindRectangle, Bounds: scene.Rect{Width: 64, Height: 48}, Color: blue}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(application.closeAll)
	state := control.(*nativeWindow).state
	waitExpose(t, state)
	if _, ok := state.renderer.(*cpuWindowRenderer); !ok {
		t.Fatalf("renderer is %T, want the CPU renderer", state.renderer)
	}
	red := scene.Color{Red: 1, Alpha: 1}
	rectangles := []render.Rectangle{
		{Kind: scene.KindRectangle, Bounds: scene.Rect{Width: 64, Height: 48}, Color: blue},
		{Kind: scene.KindRectangle, Bounds: scene.Rect{X: 16, Y: 12, Width: 16, Height: 12}, Color: red},
	}
	if _, err := state.renderer.apply(platform.Frame{Update: render.Update{Count: len(rectangles), Rebuild: true}, Rectangles: rectangles}); err != nil {
		t.Fatal(err)
	}
	if err := state.renderer.present(); err != nil {
		t.Fatal(err)
	}
	// GetImage is the same connection's request after PutImage: the server
	// applies them in order.
	inside := readWindowPixels(t, state.win, 24, 18, 1, 1)
	if inside[0] != 0 || inside[1] != 0 || inside[2] != 255 {
		t.Fatalf("pixel inside the red rectangle is %v, want red", inside[:4])
	}
	outside := readWindowPixels(t, state.win, 2, 2, 1, 1)
	if outside[0] != 255 || outside[1] != 0 || outside[2] != 0 {
		t.Fatalf("pixel outside the red rectangle is %v, want blue", outside[:4])
	}
}

// A Vulkan device that is a CPU rasterizer (lavapipe) is not used for windows:
// the CPU renderer draws the same scene with damage tracking. A machine with a
// hardware Vulkan device is the fast path and is left alone.
func TestSoftwareVulkanDeviceDrawsOnTheCPU(t *testing.T) {
	if testing.Short() || os.Getenv("VIVA_LINUX_XCB_SMOKE") == "" {
		t.Skip("set VIVA_LINUX_XCB_SMOKE=1 with an X11 display")
	}
	t.Setenv("VIVA_SOFTWARE_RENDERING", "")
	t.Setenv("VIVA_LINUX_RENDERER", "")
	application := &linuxApplication{}
	control, err := application.OpenWindow(platform.Config{Title: "Viva device choice", Width: 64, Height: 48, WindowMode: platform.WindowTitled})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(application.closeAll)
	state := control.(*nativeWindow).state
	waitExpose(t, state)
	if !vulkan.DeviceIsSoftware() {
		t.Skip("this machine has a hardware Vulkan device")
	}
	if _, ok := state.renderer.(*cpuWindowRenderer); !ok {
		t.Fatalf("no hardware Vulkan device produced %T, want the CPU renderer", state.renderer)
	}
}

// A CPU window with a drawn frame presents through a 32-bit drawable: the
// content is opaque in the middle, the shadow shows in the margin, the margin
// away from the content is transparent, and the content's rounded corner is
// not square.
func TestSoftwareRendererDrawsTheFrame(t *testing.T) {
	if testing.Short() || os.Getenv("VIVA_LINUX_XCB_SMOKE") == "" {
		t.Skip("set VIVA_LINUX_XCB_SMOKE=1 with an X11 display")
	}
	t.Setenv("VIVA_SOFTWARE_RENDERING", "1")
	t.Setenv("VIVA_LINUX_FRAME", "force")
	red := scene.Color{Red: 1, Alpha: 1}
	application := &linuxApplication{}
	control, err := application.OpenWindow(platform.Config{
		Title:      "Viva frame smoke",
		Width:      100,
		Height:     80,
		WindowMode: platform.WindowCustomTitlebar,
		Rectangles: []render.Rectangle{{Kind: scene.KindRectangle, Bounds: scene.Rect{Width: 100, Height: 80}, Color: red}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(application.closeAll)
	state := control.(*nativeWindow).state
	waitExpose(t, state)
	renderer, ok := state.renderer.(*cpuWindowRenderer)
	if !ok {
		t.Fatalf("renderer is %T, want the CPU renderer", state.renderer)
	}
	win := state.win
	if win.margin == 0 || win.depth != 32 || !renderer.alpha() {
		t.Fatalf("frame margin %d depth %d alpha %v, want a 32-bit framed window", win.margin, win.depth, renderer.alpha())
	}
	if err := state.renderer.present(); err != nil {
		t.Fatal(err)
	}
	content := windowframe.Content(win.width, win.height, win.margin)
	margin := int(win.margin)
	centerX, centerY := margin+int(content.Width)/2, margin+int(content.Height)/2

	center := readWindowPixels(t, win, int16(centerX), int16(centerY), 1, 1)
	if center[0] != 0 || center[1] != 0 || center[2] != 255 || center[3] != 255 {
		t.Fatalf("content center is %v, want opaque red", center[:4])
	}
	far := readWindowPixels(t, win, 1, 1, 1, 1)
	if far[3] != 0 {
		t.Fatalf("a far margin pixel has alpha %d, want 0", far[3])
	}
	shadow := readWindowPixels(t, win, int16(margin-1), int16(centerY), 1, 1)
	if shadow[3] == 0 {
		t.Fatal("the shadow next to the content is transparent")
	}
	corner := readWindowPixels(t, win, int16(margin), int16(margin), 1, 1)
	if corner[0] == 0 && corner[1] == 0 && corner[2] == 255 {
		t.Fatal("the content's rounded corner is drawn as square content")
	}
	inside := readWindowPixels(t, win, int16(margin+12), int16(margin+12), 1, 1)
	if inside[0] != 0 || inside[1] != 0 || inside[2] != 255 {
		t.Fatalf("a pixel inside the rounded corner is %v, want red", inside[:4])
	}
}

func waitExpose(t *testing.T, s *linuxWindowState) {
	deadline := time.Now().Add(time.Second * 3)
	for !s.exposed {
		if time.Now().After(deadline) {
			t.Fatal("no expose")
		}
		e := s.nextEvent()
		if e == nil {
			time.Sleep(time.Millisecond)
			continue
		}
		closed, err := s.handleEvent(e)
		s.win.api.free(e)
		if closed || err != nil {
			t.Fatal(closed, err)
		}
	}
}

func BenchmarkCPUScrollRows(b *testing.B) {
	for _, scale := range []float32{1, 1.5, 2} {
		b.Run(fmt.Sprint(scale), func(b *testing.B) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			svc, err := newTextServices()
			if err != nil {
				b.Fatal(err)
			}
			defer svc.close()
			var sets [2][]platform.TextLabel
			for j := range sets {
				for i := range 44 {
					id := i + j*3
					sets[j] = append(sets[j], platform.TextLabel{Identity: gfx.TextIdentity{Owner: 1, Item: uint64(id + 1)}, Value: fmt.Sprintf("row %d user@host $ seq 1 1000000 0123456789 abcdefghijklmnopqrstuvwxyz", id), X: 8, Y: float32(i * 18), Width: 1220, Height: 18, FontSize: 13, Mono: true, CellWidth: 8, Color: platform.Color{Alpha: 1}, Layer: 1})
				}
			}
			s, err := newSoftScene(svc, int(1280*scale), int(800*scale), scale, platform.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}, nil, sets[0])
			if err != nil {
				b.Fatal(err)
			}
			defer s.Close()
			s.Paint()
			var sum int64
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := s.Apply(platform.Frame{TextLabels: sets[(i+1)%2]}); err != nil {
					b.Fatal(err)
				}
				for _, d := range s.Paint() {
					sum += int64((d.Right - d.Left) * (d.Bottom - d.Top))
				}
			}
			b.ReportMetric(float64(sum)*100/float64(b.N*s.Canvas.Width*s.Canvas.Height), "pct-presented")
		})
	}
}

func TestCPUWindowLargeTransfers(t *testing.T) {
	if testing.Short() || os.Getenv("VIVA_LINUX_XCB_SMOKE") == "" {
		t.Skip("requires an X11 display")
	}
	t.Setenv("VIVA_SOFTWARE_RENDERING", "1")
	a := &linuxApplication{}
	defer a.closeAll()
	c, err := a.OpenWindow(platform.Config{Title: "Viva CPU transfer", Width: 800, Height: 600, WindowMode: platform.WindowTitled})
	if err != nil {
		t.Fatal(err)
	}
	state := c.(*nativeWindow).state
	waitExpose(t, state)
	r := state.renderer.(*cpuWindowRenderer)
	t.Logf("shared=%v", r.shm != nil)
	shared := r.sharedCanvas
	if r.shm != nil && (shared == nil || &shared.Pix[0] != &r.shm.pixels[0]) {
		t.Fatal("MIT-SHM retained a separate, copied output canvas")
	}
	for i := range 4 {
		if i == 1 {
			before := readWindowPixels(t, state.win, 40, 40, 1, 1)
			r.trimIdle()
			if r.sharedCanvas != shared || shared != nil && shared.Pix == nil {
				t.Fatal("the idle trim released the shared mapping")
			}
			if after := readWindowPixels(t, state.win, 40, 40, 1, 1); !bytes.Equal(before, after) {
				t.Fatalf("the displayed image changed during idle trim: %v -> %v", before, after)
			}
			if shared != nil && r.margin == 0 {
				t.Logf("reclaimed idle canvas=%v", shared.Pix[40*shared.Stride+40*4+3] == 0)
			}
		}
		if i == 2 && r.shm != nil {
			// Trigger a real BadShmSeg while retaining the valid mapping
			// for the ordinary retry and detaching its actual ID afterwards.
			seg := r.shm
			id, detach := seg.id, seg.detach
			seg.id = 0
			seg.detach = func(c uintptr, _ uint32) xcbVoidCookie { return detach(c, id) }
		}
		r.scene.Clear = scene.Color{Red: float32(i % 2), Alpha: 1}
		r.scene.Damage.Set(render.Scissor{Left: 10, Top: 10, Right: 720, Bottom: 560})
		if err := r.present(); err != nil {
			t.Fatal(err)
		}
		if i >= 2 && (!r.noSHM || r.shm != nil || r.sharedCanvas != nil) {
			t.Fatal("failed shared image still in use")
		}
		if p := readWindowPixels(t, state.win, 720-1, 560-1, 1, 1); p[2] != byte(i%2*255) {
			t.Fatalf("stale pixels on transfer %d: %v", i, p)
		}
	}
}

func TestCPUWindowResizeStorage(t *testing.T) {
	if testing.Short() || os.Getenv("VIVA_LINUX_XCB_SMOKE") == "" {
		t.Skip("requires an X11 display")
	}
	t.Setenv("VIVA_SOFTWARE_RENDERING", "1")
	a := &linuxApplication{}
	defer a.closeAll()
	c, err := a.OpenWindow(platform.Config{Title: "Viva CPU resize", Width: 800, Height: 600, WindowMode: platform.WindowTitled})
	if err != nil {
		t.Fatal(err)
	}
	state := c.(*nativeWindow).state
	waitExpose(t, state)
	r := state.renderer.(*cpuWindowRenderer)
	shared := r.sharedCanvas != nil
	t.Logf("shared=%v, margin=%d", shared, r.margin)
	if shared && r.margin == 0 {
		id := r.shm.id
		if n := testing.AllocsPerRun(10, func() {
			for _, w := range [...]uint32{799, 800} {
				if err := r.resize(w, 600); err != nil {
					t.Fatal(err)
				}
				if r.sharedCanvas != r.scene.Canvas || r.shm.id != id || r.sharedCanvas.Stride != 4*int(w) || len(r.sharedCanvas.Pix) != int(w)*600*4 {
					t.Fatal("nearby resize replaced or detached the shared image")
				}
			}
		}); n != 0 {
			t.Fatalf("nearby resize allocated %v times", n)
		}
	}
	// Keep the test drawable large and vary the upload stride inside it.
	for i, size := range [][2]uint32{{799, 599}, {160, 120}, {800, 600}, {384, 280}, {797, 598}} {
		w, h := size[0], size[1]
		r.scene.Clear = scene.Color{Red: float32((i + 1) % 2), Alpha: 1}
		if err := r.resize(w, h); err != nil {
			t.Fatal(err)
		}
		if err := r.present(); err != nil {
			t.Fatal(err)
		}
		if (r.sharedCanvas != nil) != (shared && w*h*4 >= cpuSharedImageMin) {
			t.Fatalf("wrong canvas storage for %dx%d", w, h)
		}
		if r.sharedCanvas == nil && r.shm != nil && r.shm.pixels != nil {
			t.Fatal("kept oversized mapping")
		}
		p := readWindowPixels(t, state.win, int16(w)-int16(r.margin)-20, int16(h)-int16(r.margin)-20, 1, 1)
		if p[2] != byte((i+1)%2*255) {
			t.Fatalf("stale pixels after resize to %dx%d: %v", w, h, p)
		}
	}
}
