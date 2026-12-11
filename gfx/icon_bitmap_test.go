package gfx

import (
	"math"
	"testing"
)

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

func TestDrawIconTransformedBitmapRotatesAndAnchors(t *testing.T) {
	pixels := make([]byte, 2*4*4)
	for y := range 4 {
		for x := range 2 {
			offset := (y*2 + x) * 4
			pixels[offset+2] = byte((y + 1) * 32)
			pixels[offset+3] = 0xff
		}
	}
	bitmap := Bitmap{Pix: pixels, Width: 2, Height: 4, Stride: 8}
	icon := Icon{ViewBox: 2, ViewHeight: 4, Bitmap: &bitmap}
	bounds := Rect{X: 10, Y: 20, Width: 2, Height: 4}

	var rotated Canvas
	rotated.SetPixelScale(1)
	rotated.DrawIconTransformed(icon, bounds, Color{Alpha: 1}, IconTransform{Rotate: float32(math.Pi / 2)})
	rotatedImage := rotated.Images()[0]
	if got, want := rotatedImage.Bounds, (Rect{X: 9, Y: 21, Width: 4, Height: 2}); got != want {
		t.Fatalf("rotated bounds = %+v, want %+v", got, want)
	}
	if got := [2]int{rotatedImage.Bitmap.Width, rotatedImage.Bitmap.Height}; got != [2]int{4, 2} {
		t.Fatalf("rotated bitmap size = %v, want [4 2]", got)
	}
	topLeft := rotatedImage.Bitmap.Pix[2]
	topRight := rotatedImage.Bitmap.Pix[(rotatedImage.Bitmap.Width-1)*4+2]
	if topLeft <= topRight {
		t.Fatalf("rotated bitmap lost its source orientation: top-left red %d, top-right red %d", topLeft, topRight)
	}

	anchor := Point{}
	var anchored Canvas
	anchored.SetPixelScale(1)
	anchored.DrawIconTransformed(icon, bounds, Color{Alpha: 1}, IconTransform{
		Rotate: float32(math.Pi / 2),
		Anchor: &anchor,
	})
	if got, want := anchored.Images()[0].Bounds, (Rect{X: 6, Y: 20, Width: 4, Height: 2}); got != want {
		t.Fatalf("anchored bounds = %+v, want %+v", got, want)
	}

	var scaledAnchor Canvas
	scaledAnchor.SetPixelScale(1)
	scaledAnchor.DrawIconTransformed(icon, bounds, Color{Alpha: 1}, IconTransform{
		Scale:  2,
		Anchor: &anchor,
	})
	if got, want := scaledAnchor.Images()[0].Bounds, (Rect{X: 10, Y: 20, Width: 4, Height: 8}); got != want {
		t.Fatalf("scaled anchored bounds = %+v, want %+v", got, want)
	}
}

func TestDrawIconTransformedBitmapAppliesIconClip(t *testing.T) {
	pixels := make([]byte, 4*4*4)
	for offset := 3; offset < len(pixels); offset += 4 {
		pixels[offset] = 0xff
	}
	bitmap := Bitmap{Pix: pixels, Width: 4, Height: 4, Stride: 16}
	icon := Icon{ViewBox: 4, Bitmap: &bitmap}
	clip := IconClip{Bounds: Rect{Width: 2, Height: 4}}

	var canvas Canvas
	canvas.SetPixelScale(1)
	canvas.DrawIconTransformed(icon, Rect{Width: 4, Height: 4}, Color{Alpha: 1}, IconTransform{Clip: &clip})
	image := canvas.Images()[0].Bitmap
	if image.Pix[(1*image.Width+1)*4+3] == 0 {
		t.Fatal("bitmap inside the icon clip is transparent")
	}
	if image.Pix[(1*image.Width+3)*4+3] != 0 {
		t.Fatal("bitmap outside the icon clip is opaque")
	}
}

func BenchmarkDrawIconTransformedBitmap(b *testing.B) {
	pixels := make([]byte, 24*24*4)
	for offset := 3; offset < len(pixels); offset += 4 {
		pixels[offset] = 0xff
	}
	bitmap := Bitmap{Pix: pixels, Width: 24, Height: 24, Stride: 24 * 4}
	icon := Icon{ViewBox: 24, Bitmap: &bitmap}
	transform := IconTransform{Rotate: float32(math.Pi / 4)}
	var canvas Canvas
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		canvas.Reset()
		canvas.DrawIconTransformed(icon, Rect{Width: 16, Height: 16}, Color{Alpha: 1}, transform)
	}
}
