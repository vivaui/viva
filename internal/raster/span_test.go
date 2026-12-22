package raster

import (
	"bytes"
	"testing"

	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

// Drawing one column at a time forces the scalar paths. A full repaint
// must agree exactly, including at clipped straight edges and corners.
func TestUniformSpansMatchColumnRepaints(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, radius := range []float32{0, .25, 8, 31} {
			for _, spread := range []float32{-6, 0, 3} {
				for _, offset := range []float32{-10, 0, 4.5} {
					a, b := NewCanvas(201, 120), NewCanvas(201, 120)
					for i := range a.Pix {
						a.Pix[i] = byte(i*79 + i/11)
					}
					copy(b.Pix, a.Pix)
					rect := render.Rectangle{Kind: scene.KindShadow, Bounds: scene.Rect{X: 15.3, Y: 14.4, Width: 92.4, Height: 39.7}, Radius: radius, Shadow: scene.Shadow{OffsetX: offset, OffsetY: -offset, Spread: spread, Blur: 7.2}, Color: scene.Color{Red: .14, Blue: .8, Alpha: .67}}
					drawShadow(a, a.Bounds(), &rect, scale)
					for x := range b.Width {
						drawShadow(b, render.Scissor{Left: x, Right: x + 1, Bottom: b.Height}, &rect, scale)
					}
					if !bytes.Equal(a.Pix, b.Pix) {
						t.Fatalf("shadow scale=%g radius=%g spread=%g offset=%g", scale, radius, spread, offset)
					}
					a.fill(a.Bounds(), .04, .13, .29, .46)
					for x := range b.Width {
						b.fill(render.Scissor{Left: x, Right: x + 1, Bottom: b.Height}, .04, .13, .29, .46)
					}
					if !bytes.Equal(a.Pix, b.Pix) {
						t.Fatal("uniform blend differs")
					}
				}
			}
		}
	}
}
func TestRoundedInteriorMatchesIndividualRows(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, radius := range []float32{.25, 8, 31, 67} {
			for _, alpha := range []float32{.47, 1} {
				a, b := NewCanvas(230, 180), NewCanvas(230, 180)
				for i := range a.Pix {
					a.Pix[i] = byte(i*79 + i/11)
				}
				copy(b.Pix, a.Pix)
				rect := render.Rectangle{Kind: scene.KindRectangle, Bounds: scene.Rect{X: 5.3, Y: 4.4, Width: 135.4, Height: 86.7}, Radius: radius, Color: scene.Color{Red: .14, Blue: .8, Alpha: alpha}}
				drawRectangle(a, a.Bounds(), &rect, scale)
				for y := range b.Height {
					drawRectangle(b, render.Scissor{Top: y, Bottom: y + 1, Right: b.Width}, &rect, scale)
				}
				if !bytes.Equal(a.Pix, b.Pix) {
					t.Fatalf("scale=%g radius=%g alpha=%g", scale, radius, alpha)
				}
			}
		}
	}
}

func BenchmarkTranslucentOverlay(b *testing.B) {
	c := NewCanvas(2800, 1800)
	b.ReportAllocs()
	for b.Loop() {
		c.fill(c.Bounds(), 0, 0, 0, .4)
	}
}
