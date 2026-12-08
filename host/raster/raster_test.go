package raster_test

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"math"
	"reflect"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/host"
	"github.com/vivaui/viva/host/raster"
	"github.com/vivaui/viva/host/render"
	"github.com/vivaui/viva/host/scene"
)

func newRasterOffscreen(t *testing.T, config host.OffscreenConfig, rasterize raster.LabelRasterizer) host.Offscreen {
	t.Helper()
	target, err := raster.New(config, rasterize)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(target.Close)
	return target
}

func rasterImage(t *testing.T, target host.Offscreen) *image.RGBA {
	t.Helper()
	picture, err := target.Image()
	if err != nil {
		t.Fatal(err)
	}
	return picture
}

func checkRasterPixel(t *testing.T, picture *image.RGBA, x, y int, want color.RGBA) {
	t.Helper()
	if got := picture.RGBAAt(x, y); got != want {
		t.Errorf("pixel (%d, %d) = %v, want %v", x, y, got, want)
	}
}

func TestRasterOffscreenValidatesDimensions(t *testing.T) {
	for _, config := range []host.OffscreenConfig{
		{Width: 0, Height: 1, Scale: 1},
		{Width: 1, Height: -1, Scale: 1},
		{Width: 16385, Height: 1, Scale: 1},
		{Width: 1, Height: 16385, Scale: 1},
		{Width: 1, Height: 1, Scale: 0},
		{Width: 1, Height: 1, Scale: 0.99},
		{Width: 1, Height: 1, Scale: 64.01},
		{Width: 1, Height: 1, Scale: math.NaN()},
		{Width: 1, Height: 1, Scale: math.Inf(1)},
		{Width: 1, Height: 1, Scale: math.Inf(-1)},
		{Width: 8193, Height: 1, Scale: 2},
		{Width: 1, Height: 8193, Scale: 2},
	} {
		target, err := raster.New(config, nil)
		if target != nil {
			target.Close()
		}
		if err == nil || target != nil {
			t.Errorf("raster.New(%+v) = %v, %v; want nil and error", config, target, err)
		}
	}
	for _, config := range []host.OffscreenConfig{
		{Width: 1, Height: 1, Scale: 64},
		{Width: 16384, Height: 1, Scale: 1},
		{Width: 1, Height: 8192, Scale: 2},
	} {
		target := newRasterOffscreen(t, config, nil)
		want := image.Rect(0, 0, int(float64(config.Width)*config.Scale), int(float64(config.Height)*config.Scale))
		if got := rasterImage(t, target).Bounds(); got != want {
			t.Errorf("bounds = %v, want %v", got, want)
		}
	}
}

func TestRasterOffscreenRectanglesAndLifecycle(t *testing.T) {
	target := newRasterOffscreen(t, host.OffscreenConfig{
		Width: 4, Height: 3, Scale: 1.5, ClearColor: host.Color{Blue: 1, Alpha: 1},
	}, nil)
	frame := host.Frame{Rectangles: []render.Rectangle{{
		Bounds: scene.Rect{Width: 2, Height: 2}, Color: scene.Color{Red: 1, Alpha: 1},
	}}}
	if err := target.Set(frame); err != nil {
		t.Fatal(err)
	}
	frame.Rectangles[0].Color = scene.Color{Green: 1, Alpha: 1}
	picture := rasterImage(t, target)
	if picture.Bounds() != image.Rect(0, 0, 6, 5) {
		t.Fatalf("fractional-scale bounds = %v", picture.Bounds())
	}
	checkRasterPixel(t, picture, 1, 1, color.RGBA{R: 255, A: 255})
	checkRasterPixel(t, picture, 4, 4, color.RGBA{B: 255, A: 255})
	picture.SetRGBA(1, 1, color.RGBA{})
	checkRasterPixel(t, rasterImage(t, target), 1, 1, color.RGBA{R: 255, A: 255})
	if err := target.Set(host.Frame{}); err != nil {
		t.Fatal(err)
	}
	checkRasterPixel(t, rasterImage(t, target), 1, 1, color.RGBA{B: 255, A: 255})
	target.Close()
	target.Close()
	if err := target.Set(frame); err == nil {
		t.Error("Set succeeded after Close")
	}
	if picture, err := target.Image(); picture != nil || err == nil {
		t.Errorf("Image after Close = %v, %v", picture, err)
	}
}

func TestRasterOffscreenTextPlacementClippingAndLayers(t *testing.T) {
	calls := 0
	label := host.TextLabel{
		Value: "text", X: 0.8, Y: 1, OriginX: 0.2, OriginY: 0.3, Width: 2.2, Height: 1.1,
		FontSize: 12, Weight: 600, Layer: 1, Color: host.Color{Green: 1, Alpha: 1},
		Clipped: true, Clip: gfx.Rect{X: 1.8, Y: 1, Width: 1, Height: 2},
	}
	target := newRasterOffscreen(t, host.OffscreenConfig{Width: 6, Height: 4, Scale: 1.5},
		func(got host.TextLabel, scale float32, width, height int) ([]byte, error) {
			calls++
			if !reflect.DeepEqual(got, label) || scale != 1.5 || width != 4 || height != 2 {
				t.Fatalf("rasterize(%+v, %g, %d, %d)", got, scale, width, height)
			}
			return bytes.Repeat([]byte{0, 255, 0, 255}, width*height), nil
		})
	if err := target.Set(host.Frame{
		Rectangles: []render.Rectangle{{Bounds: scene.Rect{X: 1, Y: 1, Width: 1, Height: 1}, Color: scene.Color{Blue: 1, Alpha: 1}, Layer: 2}},
		TextLabels: []host.TextLabel{label, {Width: 1, Height: 1}, {Value: "empty bounds"}},
	}); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("rasterize called %d times", calls)
	}
	picture := rasterImage(t, target)
	checkRasterPixel(t, picture, 2, 2, color.RGBA{B: 255, A: 255})
	checkRasterPixel(t, picture, 3, 2, color.RGBA{G: 255, A: 255})
	checkRasterPixel(t, picture, 4, 3, color.RGBA{G: 255, A: 255})
	checkRasterPixel(t, picture, 5, 2, color.RGBA{})
	checkRasterPixel(t, picture, 1, 3, color.RGBA{})
}

func TestRasterOffscreenBitmapPackingAndResampling(t *testing.T) {
	bitmap := []byte{
		0, 0, 255, 255, 0, 255, 0, 255, 99, 99, 99, 99,
		255, 0, 0, 255, 255, 255, 255, 255,
	}
	target := newRasterOffscreen(t, host.OffscreenConfig{Width: 5, Height: 4, Scale: 1},
		func(host.TextLabel, float32, int, int) ([]byte, error) {
			t.Fatal("bitmap invoked the text rasterizer")
			return nil, nil
		})
	if err := target.Set(host.Frame{TextLabels: []host.TextLabel{{
		Value: "bitmap takes precedence", X: 1, Y: 1, OriginX: 2, OriginY: 2, Width: 2, Height: 2,
		Bitmap: bitmap, BitmapWidth: 2, BitmapHeight: 2, BitmapStride: 12,
	}}}); err != nil {
		t.Fatal(err)
	}
	clear(bitmap)
	picture := rasterImage(t, target)
	checkRasterPixel(t, picture, 1, 1, color.RGBA{R: 255, A: 255})
	checkRasterPixel(t, picture, 2, 1, color.RGBA{G: 255, A: 255})
	checkRasterPixel(t, picture, 1, 2, color.RGBA{B: 255, A: 255})
	checkRasterPixel(t, picture, 2, 2, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	checkRasterPixel(t, picture, 3, 3, color.RGBA{})

	// At this fractional position both edges round to a one-pixel span,
	// whereas ceil(logical width * scale) would incorrectly give two pixels.
	target = newRasterOffscreen(t, host.OffscreenConfig{Width: 4, Height: 4, Scale: 1.5}, nil)
	if err := target.Set(host.Frame{TextLabels: []host.TextLabel{{
		X: 0.4, Y: 0.4, Width: 1, Height: 1, BitmapWidth: 4, BitmapHeight: 2, BitmapStride: 16,
		Bitmap: bytes.Repeat([]byte{0, 0, 255, 255, 0, 255, 0, 255, 255, 0, 0, 255, 255, 255, 255, 255}, 2),
	}}}); err != nil {
		t.Fatal(err)
	}
	picture = rasterImage(t, target)
	checkRasterPixel(t, picture, 1, 1, color.RGBA{R: 128, G: 128, B: 128, A: 255})
	checkRasterPixel(t, picture, 2, 1, color.RGBA{})
}

func TestRasterOffscreenPreservesPremultipliedAlpha(t *testing.T) {
	target := newRasterOffscreen(t, host.OffscreenConfig{Width: 3, Height: 1, Scale: 1}, nil)
	if err := target.Set(host.Frame{
		Rectangles: []render.Rectangle{{Bounds: scene.Rect{Width: 1, Height: 1}, Color: scene.Color{Red: 1, Alpha: 0.5}}},
		TextLabels: []host.TextLabel{{X: 1, Width: 1, Height: 1, Bitmap: []byte{32, 64, 96, 128}, BitmapWidth: 1, BitmapHeight: 1, BitmapStride: 4}},
	}); err != nil {
		t.Fatal(err)
	}
	picture := rasterImage(t, target)
	checkRasterPixel(t, picture, 0, 0, color.RGBA{R: 128, A: 128})
	checkRasterPixel(t, picture, 1, 0, color.RGBA{R: 96, G: 64, B: 32, A: 128})
	checkRasterPixel(t, picture, 2, 0, color.RGBA{})
}

func TestRasterOffscreenActiveTextInput(t *testing.T) {
	for _, test := range []struct {
		name   string
		secure bool
		mono   gfx.MonoFace
		term   bool
		value  string
	}{
		{name: "plain", value: "a界🙂"},
		{name: "secure", secure: true, value: "•••"},
		{name: "mono", mono: gfx.MonoClassic, value: "a界🙂"},
		{name: "terminal", term: true, value: "a界🙂"},
	} {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			input := host.TextInput{
				X: 1, Y: 1, Width: 2, Height: 1, FontSize: 12, Layer: 3,
				Secure: test.secure, MonoFace: test.mono, Terminal: test.term,
				Color: host.Color{Red: 1, Alpha: 1}, State: host.TextState{Value: "a界🙂"},
			}
			target := newRasterOffscreen(t, host.OffscreenConfig{Width: 5, Height: 3, Scale: 2},
				func(label host.TextLabel, scale float32, width, height int) ([]byte, error) {
					calls++
					want := host.TextLabel{
						Value: test.value, X: 1, Y: 1, Width: 2, Height: 1, FontSize: 12, Weight: 400, Layer: 3, ShapesBefore: math.MaxUint32,
						Mono: test.mono != 0 || test.term, MonoFace: test.mono, Color: input.Color,
						Clipped: true, Clip: gfx.Rect{X: 1, Y: 1, Width: 2, Height: 1},
					}
					if !reflect.DeepEqual(label, want) || scale != 2 || width != 4 || height != 2 {
						t.Fatalf("editor label = %+v at %gx, %dx%d; want %+v", label, scale, width, height, want)
					}
					return bytes.Repeat([]byte{0, 0, 255, 255}, width*height), nil
				})
			if err := target.Set(host.Frame{TextInput: host.TextInputUpdate{Changed: true, Input: &input}}); err != nil {
				t.Fatal(err)
			}
			checkRasterPixel(t, rasterImage(t, target), 2, 2, color.RGBA{R: 255, A: 255})
			// Unchanged input retains its prepared pixels, independent of the borrowed frame.
			input.State.Value = "changed by caller"
			if err := target.Set(host.Frame{}); err != nil {
				t.Fatal(err)
			}
			checkRasterPixel(t, rasterImage(t, target), 2, 2, color.RGBA{R: 255, A: 255})
			if calls != 1 {
				t.Errorf("unchanged editor rasterized %d times", calls)
			}
			if err := target.Set(host.Frame{TextInput: host.TextInputUpdate{Changed: true}}); err != nil {
				t.Fatal(err)
			}
			checkRasterPixel(t, rasterImage(t, target), 2, 2, color.RGBA{})
		})
	}
}

func TestRasterOffscreenSkipsHiddenOrEmptyTextInput(t *testing.T) {
	target := newRasterOffscreen(t, host.OffscreenConfig{Width: 2, Height: 2, Scale: 1},
		func(host.TextLabel, float32, int, int) ([]byte, error) {
			t.Fatal("invisible editor invoked the rasterizer")
			return nil, nil
		})
	for _, input := range []*host.TextInput{
		nil,
		{Width: 1, Height: 1},
		{Width: 1, Height: 1, State: host.TextState{Value: "hidden"}, HideNativeOverlays: true},
		{Height: 1, State: host.TextState{Value: "zero width"}},
		{Width: 1, State: host.TextState{Value: "zero height"}},
	} {
		if err := target.Set(host.Frame{TextInput: host.TextInputUpdate{Changed: true, Input: input}}); err != nil {
			t.Fatal(err)
		}
		checkRasterPixel(t, rasterImage(t, target), 0, 0, color.RGBA{})
	}
	// Without a text callback, text and editor content are simply omitted.
	target = newRasterOffscreen(t, host.OffscreenConfig{Width: 2, Height: 2, Scale: 1}, nil)
	if err := target.Set(host.Frame{
		TextLabels: []host.TextLabel{{Value: "label", Width: 1, Height: 1}},
		TextInput: host.TextInputUpdate{Changed: true, Input: &host.TextInput{
			Width: 1, Height: 1, State: host.TextState{Value: "input"},
		}},
	}); err != nil {
		t.Fatal(err)
	}
	checkRasterPixel(t, rasterImage(t, target), 0, 0, color.RGBA{})
}

func TestRasterOffscreenNativeViewHoles(t *testing.T) {
	for _, alpha := range []float64{0, 1} {
		target := newRasterOffscreen(t, host.OffscreenConfig{Width: 4, Height: 4, Scale: 1.5, ClearColor: host.Color{Alpha: alpha}}, nil)
		frame := host.Frame{
			Rectangles: []render.Rectangle{
				{Bounds: scene.Rect{Width: 4, Height: 4}, Color: scene.Color{Red: 1, Alpha: 1}, Layer: 1},
				{Bounds: scene.Rect{X: 2, Y: 2, Width: 1, Height: 1}, Color: scene.Color{Blue: 1, Alpha: 1}, Layer: 3},
			},
			NativeViews: []host.NativeView{
				{Bounds: gfx.Rect{X: 0.8, Y: 0.8, Width: 2.2, Height: 2.2}, Layer: 1},
				{Bounds: gfx.Rect{Width: -1, Height: 4}, Layer: 4},
				{Bounds: gfx.Rect{Width: 4}, Layer: 4},
				{Bounds: gfx.Rect{X: 10, Y: 10, Width: 1, Height: 1}, Layer: 4},
			},
		}
		if err := target.Set(frame); err != nil {
			t.Fatal(err)
		}
		picture := rasterImage(t, target)
		checkRasterPixel(t, picture, 0, 0, color.RGBA{R: 255, A: 255})
		checkRasterPixel(t, picture, 1, 1, color.RGBA{A: byte(alpha * 255)})
		checkRasterPixel(t, picture, 4, 1, color.RGBA{A: byte(alpha * 255)})
		checkRasterPixel(t, picture, 5, 1, color.RGBA{R: 255, A: 255})
		checkRasterPixel(t, picture, 3, 3, color.RGBA{B: 255, A: 255})
		frame.NativeViews = nil // nil preserves the previously supplied holes.
		if err := target.Set(frame); err != nil {
			t.Fatal(err)
		}
		checkRasterPixel(t, rasterImage(t, target), 1, 1, color.RGBA{A: byte(alpha * 255)})
		frame.NativeViews = []host.NativeView{}
		if err := target.Set(frame); err != nil {
			t.Fatal(err)
		}
		checkRasterPixel(t, rasterImage(t, target), 1, 1, color.RGBA{R: 255, A: 255})
	}
}

func TestRasterOffscreenLabelErrors(t *testing.T) {
	want := errors.New("rasterization failed")
	target := newRasterOffscreen(t, host.OffscreenConfig{Width: 2, Height: 2, Scale: 1},
		func(host.TextLabel, float32, int, int) ([]byte, error) { return nil, want })
	for _, frame := range []host.Frame{
		{TextLabels: []host.TextLabel{{Value: "label", Width: 1, Height: 1}}},
		{TextInput: host.TextInputUpdate{Changed: true, Input: &host.TextInput{Width: 1, Height: 1, State: host.TextState{Value: "input"}}}},
	} {
		if err := target.Set(frame); !errors.Is(err, want) {
			t.Errorf("Set error = %v, want %v", err, want)
		}
	}
	if err := target.Set(host.Frame{TextLabels: []host.TextLabel{{
		Width: 1, Height: 1, Bitmap: []byte{0, 0, 0, 255}, BitmapWidth: 2, BitmapHeight: 2, BitmapStride: 8,
	}}}); err == nil {
		t.Error("malformed bitmap was accepted")
	}
}
