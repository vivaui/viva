package softscene

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/raster"
)

// A turned line is placed in the parallelogram of its quad, and what is in its
// picture is drawn there.
func TestTurnedLabelIsDrawnAlongItsQuad(t *testing.T) {
	// A line of 40 by 10 turned a quarter clockwise about (50, 50): it runs down.
	l := platform.TextLabel{Value: "x", X: 30, Y: 45, Width: 40, Height: 10, HasQuad: true,
		Quad: [4]gfx.Point{{X: 55, Y: 30}, {X: 55, Y: 70}, {X: 45, Y: 30}, {X: 45, Y: 70}}}
	if !l.Turned() {
		t.Fatal("the line is not turned")
	}
	pixels := make([]byte, 40*10*4)
	for x := range 10 { // the start of the line is white, the rest is empty
		for y := range 10 {
			for channel := range 4 {
				pixels[(y*40+x)*4+channel] = 255
			}
		}
	}
	label, ok := placeLabel(l, 1, labelImage{pixels: pixels, width: 40, height: 10}, 100, 100)
	if !ok || !label.Turned || label.X != 45 || label.Y != 30 || label.Width != 10 || label.Height != 40 {
		t.Fatalf("placed at %d,%d %dx%d, turned %v", label.X, label.Y, label.Width, label.Height, label.Turned)
	}
	canvas := &raster.Canvas{Pix: make([]byte, 100*100*4), Width: 100, Height: 100, Stride: 400}
	var r raster.Rasterizer
	r.Draw(canvas, raster.Params{Damage: nil, Scale: 1}, nil, []raster.Label{label})
	white := func(x, y int) bool { return canvas.Pix[y*400+x*4] > 200 }
	if !white(50, 35) || white(50, 60) || white(35, 50) {
		t.Errorf("at the start %v, at the end %v, beside %v", white(50, 35), white(50, 60), white(35, 50))
	}
}
