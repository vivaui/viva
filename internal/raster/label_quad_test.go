package raster

import (
	"testing"

	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

func whitePremul(w, h int) []byte {
	pix := make([]byte, w*h*4)
	for i := 0; i < len(pix); i += 4 {
		pix[i], pix[i+1], pix[i+2], pix[i+3] = 255, 255, 255, 255
	}
	return pix
}

func pxAt(c *Canvas, x, y int) [4]byte {
	off := y*c.Stride + x*4
	return [4]byte{c.Pix[off], c.Pix[off+1], c.Pix[off+2], c.Pix[off+3]}
}

func TestLabelQuadConcaveAndDiagonalRule(t *testing.T) {
	c := NewCanvas(120, 120)
	var r Rasterizer
	// Concave dart matching darwin/quad_render_test.go: diagonal must flip to (0,1,3)/(0,3,2).
	points := [4]scene.Point{{}, {X: 100}, {Y: 100}, {X: 20, Y: 20}}
	halfWhite := []byte{128, 128, 128, 128}
	white := scene.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}
	label := Label{
		Pix: halfWhite, Stride: 4, Width: 1, Height: 1,
		HasQuad: true, Quad: points,
		Tint: [4]scene.Color{white, white, white, white},
	}
	r.Draw(c, Params{Scale: 1, Clear: scene.Color{Alpha: 1}}, nil, []Label{label})
	for _, outside := range [][2]int{{40, 40}, {80, 80}} {
		got := pxAt(c, outside[0], outside[1])
		if got[0] != 0 || got[1] != 0 || got[2] != 0 {
			t.Fatalf("outside point %v painted BGR=%v, want 0,0,0", outside, got[:3])
		}
	}
	inside := pxAt(c, 10, 10)
	if inside[2] < 120 || inside[2] > 136 {
		t.Fatalf("interior pixel=%v, want ~128 gray", inside)
	}
}

func TestLabelQuadRotationCornerTintAndClip(t *testing.T) {
	c := NewCanvas(140, 140)
	var r Rasterizer
	// Rotated quad far from the axis-aligned (0,0)-(40,20) source box.
	quad := [4]scene.Point{
		{X: 60, Y: 20},  // TL: red
		{X: 100, Y: 60}, // TR: green
		{X: 20, Y: 60},  // BL: blue
		{X: 60, Y: 100}, // BR: white
	}
	tint := [4]scene.Color{
		{Red: 1, Alpha: 1},
		{Green: 1, Alpha: 1},
		{Blue: 1, Alpha: 1},
		{Red: 1, Green: 1, Blue: 1, Alpha: 1},
	}
	label := Label{
		Pix: whitePremul(8, 8), Stride: 8 * 4, Width: 8, Height: 8,
		X: 0, Y: 0,
		HasQuad: true, Quad: quad, Tint: tint,
	}
	r.Draw(c, Params{Scale: 1, Clear: scene.Color{Alpha: 1}}, nil, []Label{label})

	// Unwarped source box corner must remain untouched.
	if got := pxAt(c, 5, 5); got[0] != 0 || got[1] != 0 || got[2] != 0 {
		t.Fatalf("unwarped source box painted %v, want clear black", got)
	}
	// Check colors near each corner of the rotated quad (BGRA byte order).
	tl := pxAt(c, 60, 26)
	if tl[2] < 180 || tl[1] > 80 || tl[0] > 80 {
		t.Fatalf("TL corner = BGRA %v, want predominantly red", tl)
	}
	tr := pxAt(c, 94, 60)
	if tr[1] < 180 || tr[2] > 80 || tr[0] > 80 {
		t.Fatalf("TR corner = BGRA %v, want predominantly green", tr)
	}
	bl := pxAt(c, 26, 60)
	if bl[0] < 180 || bl[2] > 80 || bl[1] > 80 {
		t.Fatalf("BL corner = BGRA %v, want predominantly blue", bl)
	}
	br := pxAt(c, 60, 94)
	if br[0] < 180 || br[1] < 180 || br[2] < 180 {
		t.Fatalf("BR corner = BGRA %v, want near white", br)
	}

	// Verify clipping cuts the warped quad cleanly.
	label.Clipped = true
	label.Clip = render.Scissor{Left: 0, Top: 0, Right: 60, Bottom: 140}
	r.Draw(c, Params{Scale: 1, Clear: scene.Color{Alpha: 1}}, nil, []Label{label})
	if got := pxAt(c, 94, 60); got[0] != 0 || got[1] != 0 || got[2] != 0 {
		t.Fatalf("clipped right side painted %v, want black", got)
	}
	if got := pxAt(c, 26, 60); got[0] < 180 {
		t.Fatalf("unclipped left side = BGRA %v, want blue", got)
	}
}

func TestLabelQuadPremultipliedTintAlpha(t *testing.T) {
	c := NewCanvas(20, 20)
	var r Rasterizer
	quad := [4]scene.Point{{X: 2, Y: 2}, {X: 18, Y: 2}, {X: 2, Y: 18}, {X: 18, Y: 18}}
	// Straight red at 50% alpha must premultiply to (128, 0, 0, 128) over opaque black.
	halfRed := scene.Color{Red: 1, Alpha: 0.5}
	label := Label{
		Pix: whitePremul(2, 2), Stride: 8, Width: 2, Height: 2,
		HasQuad: true, Quad: quad,
		Tint: [4]scene.Color{halfRed, halfRed, halfRed, halfRed},
	}
	r.Draw(c, Params{Scale: 1, Clear: scene.Color{Alpha: 1}}, nil, []Label{label})
	got := pxAt(c, 10, 10)
	if got[2] < 124 || got[2] > 132 || got[1] != 0 || got[0] != 0 || got[3] != 255 {
		t.Fatalf("half-alpha red tint over black = BGRA %v, want ~[0,0,128,255]", got)
	}
}

func TestLabelQuadDrawAllocsZero(t *testing.T) {
	c := NewCanvas(64, 64)
	var r Rasterizer
	white := scene.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}
	labels := []Label{{
		Pix: whitePremul(8, 4), Stride: 32, Width: 8, Height: 4,
		HasQuad: true,
		Quad:    [4]scene.Point{{X: 10, Y: 10}, {X: 50, Y: 15}, {X: 5, Y: 40}, {X: 45, Y: 45}},
		Tint:    [4]scene.Color{white, white, white, white},
	}}
	params := Params{Scale: 1, Clear: scene.Color{Alpha: 1}}
	r.Draw(c, params, nil, labels)
	allocs := testing.AllocsPerRun(50, func() {
		r.Draw(c, params, nil, labels)
	})
	if allocs != 0 {
		t.Fatalf("warm Draw allocations = %.1f, want 0", allocs)
	}
}
