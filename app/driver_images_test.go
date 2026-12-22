//go:build darwin || linux || windows

package app

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestSnapshotHoldsThePicturesTheFrameDrew(t *testing.T) {
	bitmap := gfx.Bitmap{Pix: make([]byte, 4*2*2), Width: 2, Height: 2, Stride: 2 * 4, ID: 7}
	for i := range bitmap.Pix {
		bitmap.Pix[i] = 0xff
	}
	show := true
	config := Config{Title: "pictures", Width: 200, Height: 120}
	config.Paint = func(canvas *gfx.Canvas, _ gfx.Size) {
		if show {
			canvas.DrawBitmap(bitmap, gfx.Rect{X: 10, Y: 20, Width: 64, Height: 48})
		}
	}
	driver, err := NewDriver(config, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	images := driver.Snapshot().Images
	if len(images) != 1 {
		t.Fatalf("the frame drew one picture; the snapshot holds %d", len(images))
	}
	if got := images[0].Bounds; got != (gfx.Rect{X: 10, Y: 20, Width: 64, Height: 48}) {
		t.Fatalf("the picture is at %+v", got)
	}
	if images[0].Bitmap.ID != bitmap.ID {
		t.Fatalf("the picture is not the bitmap painted: id %d", images[0].Bitmap.ID)
	}
	// A snapshot is independent of what the driver paints next.
	show = false
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if len(images) != 1 || len(driver.Snapshot().Images) != 0 {
		t.Fatal("the snapshot's pictures followed a later frame")
	}
}
