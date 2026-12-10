package gfx

import "testing"

func TestDrawBitmapQuadResamplesAQuadAcrossTheFullBounds(t *testing.T) {
	pixels := make([]byte, 4*4*4)
	for offset := 0; offset < len(pixels); offset += 4 {
		pixels[offset], pixels[offset+1], pixels[offset+2], pixels[offset+3] = 0xff, 0xff, 0xff, 0xff
	}
	bitmap := Bitmap{Pix: pixels, Width: 4, Height: 4, Stride: 16}
	white := Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}
	quad := Quad{
		Points: [4]Point{{}, {X: 4}, {X: 1, Y: 4}, {X: 3, Y: 4}},
		Tint:   [4]Color{white, white, white, white},
	}

	var canvas Canvas
	canvas.DrawBitmapQuad(bitmap, Rect{Width: 4, Height: 4}, quad, 0)
	images := canvas.Images()
	if len(images) != 1 {
		t.Fatalf("image count = %d, want 1", len(images))
	}
	image := images[0]
	if got, want := image.Bounds, (Rect{Width: 4, Height: 4}); got != want {
		t.Fatalf("image bounds = %+v, want %+v", got, want)
	}
	alpha := func(x, y int) byte {
		return image.Bitmap.Pix[y*image.Bitmap.Stride+x*4+3]
	}
	if alpha(0, 0) <= alpha(0, 3) {
		t.Fatalf("the slanted edge was not resampled: top-left alpha %d, bottom-left alpha %d", alpha(0, 0), alpha(0, 3))
	}
}

func TestDrawBitmapQuadUsesCanvasDeviceScale(t *testing.T) {
	pixels := make([]byte, 4*4*4)
	for offset := 0; offset < len(pixels); offset += 4 {
		pixels[offset+3] = 0xff
	}
	bitmap := Bitmap{Pix: pixels, Width: 4, Height: 4, Stride: 16}
	white := Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}
	quad := Quad{Points: [4]Point{{}, {X: 4}, {Y: 4}, {X: 4, Y: 4}}, Tint: [4]Color{white, white, white, white}}

	var canvas Canvas
	canvas.SetPixelScale(2)
	canvas.DrawBitmapQuad(bitmap, Rect{Width: 4, Height: 4}, quad, 0)
	image := canvas.Images()[0].Bitmap
	if got := [2]int{image.Width, image.Height}; got != [2]int{8, 8} {
		t.Fatalf("device-scale bitmap size = %v, want [8 8]", got)
	}
}

func TestDrawBitmapQuadAppliesCornerTints(t *testing.T) {
	pixels := make([]byte, 4*4*4)
	for offset := 0; offset < len(pixels); offset += 4 {
		pixels[offset], pixels[offset+1], pixels[offset+2], pixels[offset+3] = 0xff, 0xff, 0xff, 0xff
	}
	bitmap := Bitmap{Pix: pixels, Width: 4, Height: 4, Stride: 16}
	quad := Quad{
		Points: [4]Point{{}, {X: 4}, {Y: 4}, {X: 4, Y: 4}},
		Tint: [4]Color{
			{Red: 1, Alpha: 1}, {Green: 1, Alpha: 1},
			{Blue: 1, Alpha: 1}, {Red: 1, Green: 1, Blue: 1, Alpha: 1},
		},
	}

	var canvas Canvas
	canvas.SetPixelScale(1)
	canvas.DrawBitmapQuad(bitmap, Rect{Width: 4, Height: 4}, quad, 0)
	image := canvas.Images()[0].Bitmap
	topLeft := image.Pix[:4]
	bottomRight := image.Pix[(3*image.Width+3)*4:]
	if topLeft[2] <= topLeft[1] {
		t.Fatalf("top-left tint is not red-dominant: %v", topLeft)
	}
	if bottomRight[1] <= topLeft[1] || bottomRight[0] <= topLeft[0] {
		t.Fatalf("corner gradient was not carried to the bottom-right: top-left %v, bottom-right %v", topLeft, bottomRight[:4])
	}
}
