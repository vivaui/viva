package windows

import (
	"bytes"
	"errors"
	"image/color"
	"runtime"
	"testing"
	"unsafe"

	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

func TestWindowUploadModeIsIndependent(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	err := RunApplication(func(application platform.Application) error {
		renderers := make(map[bool]*renderer)
		for _, lowMemory := range []bool{true, false} {
			window, err := application.OpenWindow(platform.Config{
				Title: "Upload test", Width: 64, Height: 64, WindowMode: platform.WindowNotification,
				ClearColor: black, D3D11LegacyUploads: !lowMemory,
			})
			if err != nil {
				return err
			}
			defer window.Close()
			renderers[lowMemory] = &window.(*nativeWindow).state.renderer
		}
		// Upload the first rectangle after both windows have selected a mode.
		frame := platform.Frame{Update: initialUpdate(1), Rectangles: []render.Rectangle{
			{Bounds: scene.Rect{Width: 16, Height: 16}, Color: scene.Color{Red: 1, Alpha: 1}},
		}}
		for lowMemory, drawn := range renderers {
			if err := drawn.apply(frame); err != nil {
				return err
			}
			if got := drawn.upload != 0; got != lowMemory {
				t.Errorf("window with D3D11LegacyUploads=%t has dedicated upload buffer = %t", !lowMemory, got)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestUploadsPreserveOtherInstancesAndBitmapRows(t *testing.T) {
	for _, option := range []struct {
		name       string
		lowMemory  bool
		usage, cpu uint32
	}{
		{"legacy", false, 0, 0},
		{"default", true, dynamicUsage, cpuWriteAccess},
	} {
		t.Run(option.name, func(t *testing.T) {
			screen := newUploadTestScreen(t, 48, 24, option.lowMemory)
			checkPartialSceneUpload(t, screen)

			// GetDesc on the real D3D resources distinguishes the upload paths
			// even when both render the same pixels.
			var constants bufferDesc
			var bitmap textureDesc
			if screen.renderer.constants == 0 || screen.renderer.labels[0].texture == 0 {
				t.Fatal("missing constants or mutable bitmap texture")
			}
			comCall1(screen.renderer.constants, 10, uintptr(unsafe.Pointer(&constants)))
			comCall1(screen.renderer.labels[0].texture, 10, uintptr(unsafe.Pointer(&bitmap)))
			if constants.Usage != option.usage || constants.CPU != option.cpu ||
				bitmap.Usage != option.usage || bitmap.CPU != option.cpu {
				t.Errorf("usage/CPU access: constants %d/%#x, bitmap %d/%#x, want %d/%#x",
					constants.Usage, constants.CPU, bitmap.Usage, bitmap.CPU, option.usage, option.cpu)
			}
			if got, want := screen.renderer.upload != 0, option.lowMemory; got != want {
				t.Errorf("dedicated rectangle upload buffer: got %t, want %t", got, want)
			}
		})
	}
}

func TestLowMemoryUploadsFallBackToDefaultResources(t *testing.T) {
	screen := newUploadTestScreen(t, 48, 24, true)
	const width, height = 7, 6
	pixels := make([]byte, width*height*4)
	for index := range pixels {
		pixels[index] = 255
	}
	labels := []platform.TextLabel{{
		X: 4, Y: 12, Width: width, Height: height,
		BitmapWidth: width, BitmapHeight: height, BitmapStride: width * 4,
		Bitmap: pixels, BitmapID: 1,
	}}
	before := renderScene(t, screen, []render.Rectangle{{
		Bounds: scene.Rect{X: 2, Y: 2, Width: 16, Height: 8},
		Color:  scene.Color{Red: 1, Alpha: 1},
	}}, labels)

	if !screen.renderer.lowMemoryUploads || screen.renderer.upload == 0 {
		t.Fatal("the test scene did not use low-memory uploads")
	}
	if screen.renderer.labels[0].texture == 0 {
		t.Fatal("the test scene did not create a mutable label texture")
	}

	if err := screen.renderer.disableLowMemoryUploads(); err != nil {
		t.Fatal(err)
	}
	if screen.renderer.lowMemoryUploads {
		t.Fatal("low-memory uploads remained enabled after fallback")
	}
	if screen.renderer.upload != 0 || screen.renderer.uploadCapacity != 0 {
		t.Fatalf("dedicated upload buffer survived fallback: %d bytes", screen.renderer.uploadCapacity)
	}
	var constants bufferDesc
	if err := hresult(comCall1(screen.renderer.constants, 10, uintptr(unsafe.Pointer(&constants)))); err != nil {
		t.Fatal(err)
	}
	if constants.Usage != 0 || constants.CPU != 0 {
		t.Fatalf("fallback constants usage/CPU = %d/%#x, want 0/0", constants.Usage, constants.CPU)
	}
	if screen.renderer.labels[0].texture != 0 {
		t.Fatal("mutable label texture was not released for recreation")
	}

	after, err := screen.Image()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before.Pix, after.Pix) {
		t.Fatal("fallback changed rendered pixels")
	}
	var bitmap textureDesc
	if err := hresult(comCall1(screen.renderer.labels[0].texture, 10, uintptr(unsafe.Pointer(&bitmap)))); err != nil {
		t.Fatal(err)
	}
	if bitmap.Usage != 0 || bitmap.CPU != 0 {
		t.Fatalf("fallback bitmap usage/CPU = %d/%#x, want 0/0", bitmap.Usage, bitmap.CPU)
	}
}

func newUploadTestScreen(t testing.TB, width, height int, lowMemory bool) *Offscreen {
	t.Helper()
	screen, err := NewOffscreenWithConfig(platform.Config{
		Width: width, Height: height, ClearColor: black, D3D11LegacyUploads: !lowMemory,
	}, 1)
	if errors.Is(err, platform.ErrNoGraphics) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(screen.Close)
	return screen
}

// BenchmarkD3D11UploadModes submits a changing scene with mutable text
// textures, without the GPU readback performed by Offscreen.Image.
func BenchmarkD3D11UploadModes(b *testing.B) {
	for _, mode := range []struct {
		name      string
		lowMemory bool
	}{
		{"legacy", false},
		{"default", true},
	} {
		b.Run(mode.name, func(b *testing.B) {
			const width, height = 960, 640
			screen := newUploadTestScreen(b, width, height, mode.lowMemory)
			rectangles := make([]render.Rectangle, 1200)
			for index := range rectangles {
				rectangles[index] = render.Rectangle{
					Bounds: scene.Rect{X: float32(index%60) * 16, Y: float32(index/60) * 16, Width: 14, Height: 14},
					Color:  scene.Color{Red: 1, Alpha: 1},
				}
			}
			bitmaps := [2][16 * 8 * 4]byte{}
			for index := range bitmaps[0] {
				bitmaps[0][index] = 255
				if index%4 >= 2 {
					bitmaps[1][index] = 255
				}
			}
			labels := make([]platform.TextLabel, 32)
			for index := range labels {
				labels[index] = platform.TextLabel{
					X: float32(index%16) * 60, Y: 350 + float32(index/16)*16, Width: 16, Height: 8,
					BitmapWidth: 16, BitmapHeight: 8, BitmapStride: 16 * 4,
				}
			}
			b.ReportAllocs()
			frame := 0
			for b.Loop() {
				frame++
				for index := range rectangles {
					rectangles[index].Color.Green = float32(frame % 2)
				}
				for index := range labels {
					labels[index].Bitmap = bitmaps[frame%2][:]
					labels[index].BitmapID = uint64(frame)*uint64(len(labels)) + uint64(index)
				}
				if err := screen.Set(rectangles, labels); err != nil {
					b.Fatal(err)
				}
				if err := screen.renderer.draw(width, height, 1); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func checkPartialSceneUpload(t *testing.T, screen *Offscreen) {
	t.Helper()
	var rects []render.Rectangle
	for index, shade := range []scene.Color{{Red: 1, Alpha: 1}, {Green: 1, Alpha: 1}, {Blue: 1, Alpha: 1}} {
		rects = append(rects, render.Rectangle{Bounds: scene.Rect{X: float32(index * 12), Width: 10, Height: 8}, Color: shade})
	}
	// An odd width exercises the mapped row pitch when the driver pads it.
	const width, height = 7, 6
	bitmap := func(flip bool) []byte {
		pixels := make([]byte, width*height*4)
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				i := 4 * (y*width + x)
				pixels[i+3] = 255
				if (y < height/2) != flip {
					pixels[i+2] = 255
				} else {
					pixels[i] = 255
				}
			}
		}
		return pixels
	}
	labels := []platform.TextLabel{{X: 4, Y: 12, Width: width, Height: height, BitmapWidth: width, BitmapHeight: height, BitmapStride: width * 4, Bitmap: bitmap(false), BitmapID: 1}}
	first := renderScene(t, screen, rects, labels)
	red, blue := color.RGBA{R: 255, A: 255}, color.RGBA{B: 255, A: 255}
	if first.RGBAAt(7, 13) != red || first.RGBAAt(7, 16) != blue {
		t.Fatal("incorrect initial bitmap rows")
	}
	rects[1].Color = scene.Color{Red: 1, Green: 1, Alpha: 1}
	labels[0].Bitmap, labels[0].BitmapID = bitmap(true), 2
	err := screen.renderer.apply(platform.Frame{Update: render.Update{First: 1, Count: 1}, Rectangles: rects, TextLabels: labels})
	if err != nil {
		t.Fatal(err)
	}
	next, err := screen.Image()
	if err != nil {
		t.Fatal(err)
	}
	for _, sample := range []struct {
		x, y int
		want color.RGBA
	}{
		{4, 4, red}, {16, 4, color.RGBA{R: 255, G: 255, A: 255}}, {28, 4, blue},
		{7, 13, blue}, {7, 16, red},
	} {
		if got := next.RGBAAt(sample.x, sample.y); got != sample.want {
			t.Errorf("pixel (%d,%d) = %v, want %v", sample.x, sample.y, got, sample.want)
		}
	}
}
