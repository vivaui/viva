package gfx

import "testing"

func TestDrawBitmapTintedRecordsTintAndAllocatesZero(t *testing.T) {
	pix := make([]byte, 4*4*4)
	bitmap := Bitmap{ID: 7, Version: 1, Width: 4, Height: 4, Stride: 16, Pix: pix}
	bounds := Rect{X: 10, Y: 20, Width: 32, Height: 32}
	source := Rect{X: 1, Y: 1, Width: 2, Height: 2}
	tint := Color{Red: 1, Green: 0.25, Blue: 0.5, Alpha: 0.5}

	var canvas Canvas
	canvas.BeginFrame()
	canvas.DrawBitmap(bitmap, bounds)
	canvas.DrawBitmapTinted(bitmap, bounds, tint)
	canvas.DrawBitmapShadedTinted(bitmap, source, bounds, 4, 0.25, tint)
	canvas.EndFrame()

	images := canvas.Images()
	if len(images) != 3 {
		t.Fatalf("len(Images) = %d, want 3", len(images))
	}
	if images[0].Tinted {
		t.Errorf("DrawBitmap set Tinted = true, want false")
	}
	got := images[1]
	if !got.Tinted || got.Tint != tint || got.Radius != 0 || got.Fade != 0 {
		t.Errorf("DrawBitmapTinted = %+v, want Tinted=true Tint=%+v", got, tint)
	}
	shaded := images[2]
	if !shaded.Tinted || shaded.Tint != tint || shaded.Radius != 4 || shaded.Fade != 0.25 || shaded.Source != source {
		t.Errorf("DrawBitmapShadedTinted = %+v, want Tinted=true Tint=%+v Radius=4 Fade=0.25 Source=%+v", shaded, tint, source)
	}

	// Warm paint must allocate zero bytes.
	allocs := testing.AllocsPerRun(100, func() {
		canvas.Reset()
		canvas.DrawBitmapTinted(bitmap, bounds, tint)
		canvas.DrawBitmapShadedTinted(bitmap, source, bounds, 4, 0.25, tint)
	})
	if allocs != 0 {
		t.Errorf("warm DrawBitmapTinted allocs = %v, want 0", allocs)
	}
}
