package gfx

import (
	"math"
	"testing"
)

// A fill that reaches into the corners of a rounded clip is cut to the rounded shape: it covers
// the area of the rounded rectangle, a little less than the square one by the four corners.
func TestClipRoundedCutsTheCornersOfAFill(t *testing.T) {
	const side, radius = 100, 20
	var canvas Canvas
	canvas.ClipRounded(Rect{X: 10, Y: 10, Width: side, Height: side}, radius)
	canvas.Fill(Rect{X: 0, Y: 0, Width: 200, Height: 200}, Color{Alpha: 1})
	canvas.Unclip()
	if len(canvas.Rectangles()) != 0 {
		t.Fatalf("a fill over the corners was kept as %d rectangles, want it cut into triangles", len(canvas.Rectangles()))
	}
	want := float64(side*side) - (4-math.Pi)*radius*radius
	got := triangleArea(canvas.Triangles())
	// The corners are chords of an arc, so the area is a hair under the circle's.
	if got > want+0.5 || got < want*0.99 {
		t.Fatalf("the cut fill covers %.1f, want about %.1f", got, want)
	}
	for _, triangle := range canvas.Triangles() {
		for _, p := range triangle.Points {
			if p.X < 10-1e-3 || p.X > 110+1e-3 || p.Y < 10-1e-3 || p.Y > 110+1e-3 {
				t.Fatalf("a corner %v lies outside the clip", p)
			}
		}
	}
}

// A fill that stays clear of the corners is recorded as it was, and so is any fill once the clip
// has closed.
func TestClipRoundedLeavesFillsClearOfTheCornersAlone(t *testing.T) {
	var canvas Canvas
	canvas.ClipRounded(Rect{Width: 100, Height: 100}, 20)
	canvas.Fill(Rect{X: 0, Y: 30, Width: 100, Height: 40}, Color{Alpha: 1}) // between the corners
	canvas.Unclip()
	canvas.Fill(Rect{Width: 100, Height: 100}, Color{Alpha: 1})
	if len(canvas.Rectangles()) != 2 || len(canvas.Triangles()) != 0 {
		t.Fatalf("%d rectangles and %d triangles, want 2 and 0", len(canvas.Rectangles()), len(canvas.Triangles()))
	}
}

// Of nested clips the innermost rounded one rounds, and a plain clip inside it does not undo it.
func TestClipRoundedSurvivesAPlainClipInsideIt(t *testing.T) {
	var canvas Canvas
	canvas.ClipRounded(Rect{Width: 100, Height: 100}, 20)
	canvas.Clip(Rect{Width: 100, Height: 100})
	canvas.Fill(Rect{Width: 100, Height: 100}, Color{Alpha: 1})
	if len(canvas.Rectangles()) != 0 || len(canvas.Triangles()) == 0 {
		t.Fatal("a plain clip inside a rounded one stopped the corners from being cut")
	}
}

func BenchmarkClipRoundedCornerFill(b *testing.B) {
	var canvas Canvas
	bounds := Rect{Width: 300, Height: 200}
	b.ReportAllocs()
	for range b.N {
		canvas.Reset()
		canvas.ClipRounded(bounds, 8)
		canvas.Fill(Rect{Width: 300, Height: 40}, Color{Alpha: 1})
		canvas.Unclip()
	}
}
