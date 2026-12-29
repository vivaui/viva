package framebuild

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestBitmapTintSkipsReupload(t *testing.T) {
	pix := make([]byte, 4*4*4)
	for i := range pix {
		pix[i] = 255
	}
	bitmap := gfx.Bitmap{ID: 42, Version: 3, Width: 4, Height: 4, Stride: 16, Pix: pix}
	bounds := gfx.Rect{X: 0, Y: 0, Width: 16, Height: 16}

	var canvas gfx.Canvas
	builder := New(&canvas)

	// Frame 1: initial upload with red tint.
	red := gfx.Color{Red: 1, Green: 0, Blue: 0, Alpha: 0.5}
	canvas.BeginFrame()
	canvas.DrawBitmapTinted(bitmap, bounds, red)
	canvas.EndFrame()
	frame1, err := builder.Build()
	if err != nil {
		t.Fatalf("frame1 Build: %v", err)
	}
	if len(frame1.TextLabels) != 1 {
		t.Fatalf("frame1 labels = %d, want 1", len(frame1.TextLabels))
	}
	l1 := frame1.TextLabels[0]
	if !l1.BitmapUpload || !l1.HasImageTint || l1.ImageTint != red {
		t.Fatalf("frame1 label = %+v, want upload=true tinted=%+v", l1, red)
	}

	// Frame 2: only tint changes; bitmap ID, version, and upload flag must stay reused.
	green := gfx.Color{Red: 0, Green: 1, Blue: 0, Alpha: 0.75}
	canvas.Reset()
	canvas.BeginFrame()
	canvas.DrawBitmapTinted(bitmap, bounds, green)
	canvas.EndFrame()
	frame2, err := builder.Build()
	if err != nil {
		t.Fatalf("frame2 Build: %v", err)
	}
	if len(frame2.TextLabels) != 1 {
		t.Fatalf("frame2 labels = %d, want 1", len(frame2.TextLabels))
	}
	l2 := frame2.TextLabels[0]
	if l2.BitmapID != bitmap.ID || l2.BitmapVersion != bitmap.Version {
		t.Errorf("frame2 bitmap id/version = %d/%d, want %d/%d", l2.BitmapID, l2.BitmapVersion, bitmap.ID, bitmap.Version)
	}
	if l2.BitmapUpload {
		t.Errorf("frame2 BitmapUpload = true, want false when only tint changed")
	}
	if !l2.HasImageTint || l2.ImageTint != green {
		t.Errorf("frame2 tint = %v/%+v, want true/%+v", l2.HasImageTint, l2.ImageTint, green)
	}
}
