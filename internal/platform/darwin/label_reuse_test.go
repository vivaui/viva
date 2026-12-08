//go:build darwin && vivahead && !ios

package darwin

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

// An unchanged frame must reuse every label texture, whatever the labels
// hold: a label that never matches its own previous self is redrawn on every
// frame of the window's life.
func TestUnchangedLabelsKeepTheirTextures(t *testing.T) {
	picture := make([]byte, 8*8*4+64) // the slice runs past the picture
	for index := range picture {
		picture[index] = byte(index)
	}
	for _, test := range []struct {
		name  string
		label TextLabel
	}{
		{"plain", TextLabel{Value: "hello", Width: 80, Height: 20, FontSize: 13, Color: Color{Alpha: 1}}},
		{"byte order mark", TextLabel{Value: "\ufeffhello", Width: 80, Height: 20, FontSize: 13, Color: Color{Alpha: 1}}},
		{"runs", TextLabel{
			Value: "ls -la", Width: 80, Height: 20, FontSize: 13, Mono: true, CellWidth: 7.8, Baseline: 13, Color: Color{Alpha: 1},
			Runs: []gfx.TextRun{{Column: 0, Bytes: 2, Cells: 2, Color: gfx.Color{Green: 1, Alpha: 1}}, {Column: 2, Bytes: 4, Cells: 4, Color: gfx.Color{Alpha: 1}}},
		}},
		{"long bitmap slice", TextLabel{
			Width: 8, Height: 8, Bitmap: picture, BitmapWidth: 8, BitmapHeight: 8, BitmapStride: 8 * 4, BitmapUpload: true,
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			offscreen, err := NewOffscreen(120, 40, 2, Color{Red: 1, Green: 1, Blue: 1, Alpha: 1})
			if err != nil {
				t.Skipf("no Metal device: %v", err)
			}
			defer offscreen.Close()
			labels := []TextLabel{test.label}
			if err := offscreen.Set(nil, labels, nil); err != nil {
				t.Fatal(err)
			}
			before := labelTextureRebuilds()
			if err := offscreen.Set(nil, labels, nil); err != nil {
				t.Fatal(err)
			}
			if drawn := labelTextureRebuilds() - before; drawn != 0 {
				t.Fatalf("an unchanged frame redrew %d label textures", drawn)
			}
		})
	}
}
