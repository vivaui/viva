package gfx

import "testing"

func TestDrawIconBitmapPaintsAspectFittedAndFaded(t *testing.T) {
	pix := make([]byte, 4*2*4)
	for i := 0; i < len(pix); i += 4 {
		pix[i] = 0x31
		pix[i+1] = 0x86
		pix[i+2] = 0xff
		pix[i+3] = 0xff
	}
	bmp := Bitmap{
		Width:  4,
		Height: 2,
		Stride: 4 * 4,
		Pix:    pix,
	}
	icon := Icon{
		ViewBox:    4,
		ViewHeight: 2,
		Bitmap:     &bmp,
	}

	var canvas Canvas
	canvas.DrawIcon(icon, Rect{X: 10, Y: 20, Width: 20, Height: 20}, Color{Red: 1, Green: 1, Blue: 1, Alpha: 0.75})

	images := canvas.Images()
	if len(images) != 1 {
		t.Fatalf("expected 1 image draw, got %d", len(images))
	}
	img := images[0]
	if img.Source != (Rect{Width: 4, Height: 2}) {
		t.Fatalf("unexpected source rect: %+v", img.Source)
	}
	if img.Bounds.Width != 20 || img.Bounds.Height != 10 {
		t.Fatalf("expected aspect-fitted 20x10 bounds, got %+v", img.Bounds)
	}
	if img.Fade != 0.25 {
		t.Fatalf("expected fade 0.25 from alpha 0.75, got %v", img.Fade)
	}

	// Zero alpha paints nothing.
	var empty Canvas
	empty.DrawIcon(icon, Rect{Width: 20, Height: 20}, Color{Alpha: 0})
	if len(empty.Images()) != 0 {
		t.Fatalf("expected 0 image draws for transparent tint, got %d", len(empty.Images()))
	}
}

func TestDrawIconTransformedBitmapAppliesScaleAndOffset(t *testing.T) {
	bmp := Bitmap{
		Width:  2,
		Height: 2,
		Stride: 8,
		Pix:    make([]byte, 16),
	}
	icon := Icon{ViewBox: 2, Bitmap: &bmp}

	var canvas Canvas
	canvas.DrawIconTransformed(icon, Rect{X: 0, Y: 0, Width: 16, Height: 16}, Color{Alpha: 1}, IconTransform{
		Scale:  0.5,
		Offset: Point{X: 2, Y: 3},
	})
	images := canvas.Images()
	if len(images) != 1 {
		t.Fatalf("expected 1 image draw, got %d", len(images))
	}
	got := images[0].Bounds
	want := Rect{X: 6, Y: 7, Width: 8, Height: 8}
	if got != want {
		t.Fatalf("got bounds %+v, want %+v", got, want)
	}
}
