//go:build vivahead && darwin

package headless

import (
	"image"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
)

// TestLabelQuadMatchesBetweenMetalAndCPU renders a rotated, per-corner tinted
// LabelQuad through both the macOS Metal renderer and the CPU rasterizer and
// checks that ink stays inside the warped quad (not the axis-aligned source
// bounds) with matching per-corner colors.
func TestLabelQuadMatchesBetweenMetalAndCPU(t *testing.T) {
	render := func(software bool) *image.NRGBA {
		if software {
			t.Setenv("VIVA_SOFTWARE_RENDERING", "1")
		} else {
			t.Setenv("VIVA_SOFTWARE_RENDERING", "")
		}
		quad := gfx.Quad{
			Points: [4]gfx.Point{
				{X: 70, Y: 20},  // TL: red
				{X: 110, Y: 60}, // TR: green
				{X: 30, Y: 60},  // BL: blue
				{X: 70, Y: 100}, // BR: yellow
			},
			Tint: [4]gfx.Color{
				{Red: 1, Alpha: 1},
				{Green: 1, Alpha: 1},
				{Blue: 1, Alpha: 1},
				{Red: 1, Green: 1, Alpha: 1},
			},
		}
		session, err := Open(app.Config{Title: "quad", Width: 140, Height: 140, Paint: func(canvas *gfx.Canvas, size gfx.Size) {
			canvas.Fill(gfx.Rect{Width: size.Width, Height: size.Height}, gfx.Color{Alpha: 1})
			// Solid white blocks ensure every corner of the warped quad carries ink
			// while keeping the source bounds (0,0)-(40,20) far away from the quad.
			canvas.LabelQuad("████████", gfx.Rect{X: 0, Y: 0, Width: 40, Height: 20}, quad, gfx.TextStyle{
				Size: 18, Weight: gfx.WeightBold, Color: gfx.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1},
			})
		}}, nil, Options{Scale: 1})
		if err != nil {
			t.Fatal(err)
		}
		defer session.Close()
		img, err := session.Image()
		if err != nil {
			t.Fatal(err)
		}
		out := image.NewNRGBA(img.Bounds())
		for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
			for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
				r, g, b, a := img.At(x, y).RGBA()
				off := out.PixOffset(x, y)
				out.Pix[off] = byte(r >> 8)
				out.Pix[off+1] = byte(g >> 8)
				out.Pix[off+2] = byte(b >> 8)
				out.Pix[off+3] = byte(a >> 8)
			}
		}
		return out
	}

	metal := render(false)
	cpu := render(true)

	type stats struct {
		minX, minY, maxX, maxY int
		ink                    int
		redCornerR, redCornerG int
		grnCornerR, grnCornerG int
		bluCornerB, bluCornerR int
	}
	measure := func(img *image.NRGBA) stats {
		s := stats{minX: 1000, minY: 1000}
		b := img.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				off := img.PixOffset(x, y)
				r, g, bl := img.Pix[off], img.Pix[off+1], img.Pix[off+2]
				if int(r)+int(g)+int(bl) > 40 {
					s.ink++
					s.minX = min(s.minX, x)
					s.minY = min(s.minY, y)
					s.maxX = max(s.maxX, x)
					s.maxY = max(s.maxY, y)
				}
			}
		}
		// Check unwarped source area is empty.
		for y := 2; y < 16; y++ {
			for x := 2; x < 30; x++ {
				off := img.PixOffset(x, y)
				if img.Pix[off] != 0 || img.Pix[off+1] != 0 || img.Pix[off+2] != 0 {
					t.Fatalf("unwarped source area (%d,%d) painted RGB=(%d,%d,%d)", x, y, img.Pix[off], img.Pix[off+1], img.Pix[off+2])
				}
			}
		}
		// Sample brightest pixel in TL (red) and TR (green) and BL (blue) quadrants of the quad.
		for y := 20; y < 60; y++ {
			for x := 55; x < 85; x++ {
				off := img.PixOffset(x, y)
				if int(img.Pix[off]) > s.redCornerR {
					s.redCornerR, s.redCornerG = int(img.Pix[off]), int(img.Pix[off+1])
				}
			}
		}
		for y := 45; y < 75; y++ {
			for x := 85; x < 112; x++ {
				off := img.PixOffset(x, y)
				if int(img.Pix[off+1]) > s.grnCornerG {
					s.grnCornerR, s.grnCornerG = int(img.Pix[off]), int(img.Pix[off+1])
				}
			}
		}
		for y := 45; y < 75; y++ {
			for x := 28; x < 55; x++ {
				off := img.PixOffset(x, y)
				if int(img.Pix[off+2]) > s.bluCornerB {
					s.bluCornerR, s.bluCornerB = int(img.Pix[off]), int(img.Pix[off+2])
				}
			}
		}
		return s
	}

	ms := measure(metal)
	cs := measure(cpu)
	t.Logf("metal=%+v", ms)
	t.Logf("cpu=%+v", cs)
	if ms.ink == 0 || cs.ink == 0 {
		t.Fatalf("missing ink: metal=%d cpu=%d", ms.ink, cs.ink)
	}
	absDiff := func(a, b int) int {
		if a > b {
			return a - b
		}
		return b - a
	}
	if absDiff(ms.minX, cs.minX) > 2 || absDiff(ms.minY, cs.minY) > 2 ||
		absDiff(ms.maxX, cs.maxX) > 2 || absDiff(ms.maxY, cs.maxY) > 2 {
		t.Fatalf("warped ink bounds diverge between Metal (%d,%d..%d,%d) and CPU (%d,%d..%d,%d)",
			ms.minX, ms.minY, ms.maxX, ms.maxY, cs.minX, cs.minY, cs.maxX, cs.maxY)
	}
	if ms.redCornerR < 150 || cs.redCornerR < 150 || ms.redCornerG > 120 || cs.redCornerG > 120 {
		t.Fatalf("TL red corner mismatch: metal=(%d,%d) cpu=(%d,%d)", ms.redCornerR, ms.redCornerG, cs.redCornerR, cs.redCornerG)
	}
	if ms.grnCornerG < 150 || cs.grnCornerG < 150 || ms.grnCornerR > 120 || cs.grnCornerR > 120 {
		t.Fatalf("TR green corner mismatch: metal=(%d,%d) cpu=(%d,%d)", ms.grnCornerR, ms.grnCornerG, cs.grnCornerR, cs.grnCornerG)
	}
	if ms.bluCornerB < 150 || cs.bluCornerB < 150 || ms.bluCornerR > 120 || cs.bluCornerR > 120 {
		t.Fatalf("BL blue corner mismatch: metal=(%d,%d) cpu=(%d,%d)", ms.bluCornerR, ms.bluCornerB, cs.bluCornerR, cs.bluCornerB)
	}
}
