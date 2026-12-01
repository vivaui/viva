package windows

import (
	"image/color"
	"testing"

	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

func TestUploadsPreserveOtherInstancesAndBitmapRows(t *testing.T) {
	screen := newOffscreen(t, 48, 24, 1)
	var rects []render.Rectangle
	for index, shade := range []scene.Color{{Red: 1, Alpha: 1}, {Green: 1, Alpha: 1}, {Blue: 1, Alpha: 1}} {
		rects = append(rects, render.Rectangle{Bounds: scene.Rect{X: float32(index * 12), Width: 10, Height: 8}, Color: shade})
	}
	// An odd width exercises the mapped row pitch when the driver pads it.
	const width, height = 7, 6
	bitmap := func(flip bool) []byte {
		pixels := make([]byte, width*height*4)
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				i := 4 * (y*width + x)
				pixels[i+3] = 255
				if (y < height/2) != flip {
					pixels[i+2] = 255
				} else {
					pixels[i] = 255
				}
			}
		}
		return pixels
	}
	labels := []platform.TextLabel{{X: 4, Y: 12, Width: width, Height: height, BitmapWidth: width, BitmapHeight: height, BitmapStride: width * 4, Bitmap: bitmap(false), BitmapID: 1}}
	first := renderScene(t, screen, rects, labels)
	red, blue := color.RGBA{R: 255, A: 255}, color.RGBA{B: 255, A: 255}
	if first.RGBAAt(7, 13) != red || first.RGBAAt(7, 16) != blue {
		t.Fatal("incorrect initial bitmap rows")
	}
	rects[1].Color = scene.Color{Red: 1, Green: 1, Alpha: 1}
	labels[0].Bitmap, labels[0].BitmapID = bitmap(true), 2
	err := screen.renderer.apply(platform.Frame{Update: render.Update{First: 1, Count: 1}, Rectangles: rects, TextLabels: labels})
	if err != nil {
		t.Fatal(err)
	}
	next, err := screen.Image()
	if err != nil {
		t.Fatal(err)
	}
	for _, sample := range []struct {
		x, y int
		want color.RGBA
	}{
		{4, 4, red}, {16, 4, color.RGBA{R: 255, G: 255, A: 255}}, {28, 4, blue},
		{7, 13, blue}, {7, 16, red},
	} {
		if got := next.RGBAAt(sample.x, sample.y); got != sample.want {
			t.Errorf("pixel (%d,%d) = %v, want %v", sample.x, sample.y, got, sample.want)
		}
	}
}
