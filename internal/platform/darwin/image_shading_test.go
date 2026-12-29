//go:build darwin && vivahead

package darwin

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

func imageLabel(radius, fade float32) []platform.TextLabel {
	pixels := make([]byte, 16*16*4)
	for index := range pixels {
		pixels[index] = 255 // opaque white BGRA
	}
	return []platform.TextLabel{{
		X: 2, Y: 2, Width: 16, Height: 16,
		Bitmap: pixels, BitmapWidth: 16, BitmapHeight: 16, BitmapStride: 16 * 4, BitmapID: 1, BitmapUpload: true,
		ImageRadius: radius, ImageFade: fade,
	}}
}

func TestOffscreenRoundsAndFadesAnImage(t *testing.T) {
	offscreen, err := NewOffscreen(20, 20, 1, Color{Alpha: 0})
	if err != nil {
		t.Skipf("no Metal device: %v", err)
	}
	defer offscreen.Close()
	if err := offscreen.Set(nil, imageLabel(8, 0), nil); err != nil {
		t.Fatal(err)
	}
	pixels, width, _, err := offscreen.Render()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, alpha := pixelAt(pixels, width, 3, 3); alpha != 0 {
		t.Errorf("rounded corner alpha = %d, want 0", alpha)
	}
	if _, _, _, alpha := pixelAt(pixels, width, 10, 10); alpha < 250 {
		t.Errorf("rounded image center alpha = %d, want opaque", alpha)
	}

	if err := offscreen.Set(nil, imageLabel(0, 0.5), nil); err != nil {
		t.Fatal(err)
	}
	pixels, width, _, err = offscreen.Render()
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, alpha := pixelAt(pixels, width, 10, 10)
	if alpha < 120 || alpha > 136 {
		t.Errorf("half-faded image alpha = %d, want about 128", alpha)
	}
}

func TestOffscreenTintsAnImageOnGPU(t *testing.T) {
	offscreen, err := NewOffscreen(20, 20, 1, Color{Alpha: 0})
	if err != nil {
		t.Skipf("no Metal device: %v", err)
	}
	defer offscreen.Close()

	pixels := make([]byte, 16*16*4)
	for index := range pixels {
		pixels[index] = 255 // opaque white BGRA
	}
	near := func(got, want byte) bool {
		diff := int(got) - int(want)
		return diff >= -3 && diff <= 3
	}
	check := func(name string, label platform.TextLabel, wantR, wantG, wantB, wantA byte) {
		t.Helper()
		if err := offscreen.Set(nil, []platform.TextLabel{label}, nil); err != nil {
			t.Fatal(err)
		}
		rendered, width, _, err := offscreen.Render()
		if err != nil {
			t.Fatal(err)
		}
		b, g, r, a := pixelAt(rendered, width, 10, 10)
		if !near(r, wantR) || !near(g, wantG) || !near(b, wantB) || !near(a, wantA) {
			t.Errorf("%s: BGRA = (%d,%d,%d,%d), want about (%d,%d,%d,%d)", name, b, g, r, a, wantB, wantG, wantR, wantA)
		}
	}

	base := platform.TextLabel{
		X: 2, Y: 2, Width: 16, Height: 16,
		Bitmap: pixels, BitmapWidth: 16, BitmapHeight: 16, BitmapStride: 16 * 4,
		BitmapID: 99, BitmapVersion: 1, BitmapUpload: true,
	}
	// Initial untinted draw with half fade must be premultiplied gray (128,128,128,128).
	faded := base
	faded.ImageFade = 0.5
	check("untinted fade 0.5", faded, 128, 128, 128, 128)

	rebuildsBefore := labelTextureRebuilds()

	// Changing only ImageTint with BitmapUpload=false must reuse the GPU texture.
	tinted := base
	tinted.BitmapUpload = false
	tinted.HasImageTint = true
	tinted.ImageTint = gfx.Color{Red: 1, Green: 0, Blue: 0, Alpha: 0.5}
	check("tinted (1,0,0,0.5)", tinted, 128, 0, 0, 128)

	// Fade combines with tint alpha: effA = 0.5 * (1 - 0.5) = 0.25.
	tinted.ImageFade = 0.5
	check("tinted (1,0,0,0.5) fade 0.5", tinted, 64, 0, 0, 64)

	if got := labelTextureRebuilds(); got != rebuildsBefore {
		t.Errorf("texture rebuilds changed from %d to %d on tint-only update", rebuildsBefore, got)
	}
}
