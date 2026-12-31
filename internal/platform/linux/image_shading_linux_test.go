package linux

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

func imageShadedLabel(radius, fade float32) []platform.TextLabel {
	pixels := make([]byte, 16*16*4)
	for index := range pixels {
		pixels[index] = 255
	}
	return []platform.TextLabel{{
		X: 2, Y: 2, Width: 16, Height: 16,
		Bitmap: pixels, BitmapWidth: 16, BitmapHeight: 16, BitmapStride: 16 * 4, BitmapID: 1, BitmapUpload: true,
		ImageRadius: radius, ImageFade: fade,
	}}
}

// A rounded image leaves its corners to what is behind it, and a faded one is
// dimmer than an opaque one: the Vulkan text shader cuts and fades the picture.
func TestOffscreenRoundsAndFadesAnImage(t *testing.T) {
	square := renderScene(t, newTestOffscreen(t, 20, 20), nil, imageShadedLabel(0, 0))
	round := renderScene(t, newTestOffscreen(t, 20, 20), nil, imageShadedLabel(8, 0))
	faded := renderScene(t, newTestOffscreen(t, 20, 20), nil, imageShadedLabel(0, 0.5))

	if !isPainted(square, 3, 3) {
		t.Error("a square image does not paint its corner")
	}
	if isPainted(round, 3, 3) {
		t.Error("the rounded corner still paints")
	}
	if !isPainted(round, 10, 10) {
		t.Error("the rounded image's center is not painted")
	}
	red, _, _, _ := rgbaAt(square, 10, 10)
	fadedRed, _, _, _ := rgbaAt(faded, 10, 10)
	if fadedRed >= red || fadedRed == 0 {
		t.Errorf("faded image red = %d, want about half of %d", fadedRed, red)
	}
}

func TestOffscreenChangesImageTintAlongsideQuad(t *testing.T) {
	offscreen := newTestOffscreen(t, 44, 20)
	labels := imageShadedLabel(0, 0.5)
	labels[0].HasImageTint = true

	quad := labels[0]
	quad.BitmapID = 2
	quad.HasImageTint = false
	quad.HasQuad = true
	quad.X = 24
	quad.Width = 18
	quad.Quad = [4]gfx.Point{{X: 24, Y: 2}, {X: 40, Y: 2}, {X: 26, Y: 18}, {X: 42, Y: 18}}
	for i := range quad.Tint {
		quad.Tint[i] = platform.Color{Green: 1, Alpha: 0.5}
	}
	labels = append(labels, quad)

	for i, tint := range []gfx.Color{{Red: 1, Alpha: 0.5}, {Blue: 1, Alpha: 0.5}} {
		labels[0].ImageTint = tint
		pixels := renderScene(t, offscreen, nil, labels)
		sample := pixels.RGBAAt(10, 10)
		if i == 0 {
			if sample.R < 63 || sample.R > 65 || sample.G != 0 || sample.B != 0 {
				t.Errorf("red tint with fade = %v, want (64, 0, 0)", sample)
			}
		} else if sample.R != 0 || sample.G != 0 || sample.B < 63 || sample.B > 65 {
			t.Errorf("blue tint on the cached bitmap = %v, want (0, 0, 64)", sample)
		}
		sample = pixels.RGBAAt(33, 10)
		if sample.R != 0 || sample.G < 63 || sample.G > 65 || sample.B != 0 {
			t.Errorf("quad tint in frame %d = %v, want (0, 64, 0)", i, sample)
		}
		labels[0].BitmapUpload = false
		labels[1].BitmapUpload = false
	}
}
