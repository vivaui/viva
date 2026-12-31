package framebuild

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

func fillMemoryFrame(canvas *gfx.Canvas, count int) {
	canvas.Reset()
	for i := range count {
		x := float32(i)
		canvas.FillQuad(gfx.Quad{Points: [4]gfx.Point{{X: x}, {X: x + 1}, {X: x, Y: 1}, {X: x + 1, Y: 1}}, Tint: [4]gfx.Color{{Alpha: 1}, {Alpha: 1}, {Alpha: 1}, {Alpha: 1}}})
	}
}

func BenchmarkLargeFirstFrame(b *testing.B) {
	var canvas gfx.Canvas
	b.ReportAllocs()
	for b.Loop() {
		canvas.Reset()
		builder := New(&canvas)
		fillMemoryFrame(&canvas, 2500)
		if _, err := builder.Build(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkLargeSteadyFrame(b *testing.B) {
	var canvas gfx.Canvas
	builder := New(&canvas)
	fillMemoryFrame(&canvas, 2500)
	if _, err := builder.Build(); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := builder.Build(); err != nil {
			b.Fatal(err)
		}
		builder.Trim()
	}
}

// Grow an existing page, then scroll a few more rows into view. Include
// the initial frames so moving an allocation earlier cannot hide its cost.
func BenchmarkGrowingFrame(b *testing.B) {
	var canvas gfx.Canvas
	fillMemoryFrame(&canvas, 2350)
	b.ReportAllocs()
	for b.Loop() {
		canvas.Reset()
		builder := New(&canvas)
		for _, count := range []int{390, 2250, 2350} {
			fillMemoryFrame(&canvas, count)
			if _, err := builder.Build(); err != nil {
				b.Fatal(err)
			}
		}
	}
}

func TestGrowingFrameKeepsSpaceForVisibleTriangles(t *testing.T) {
	var canvas gfx.Canvas
	builder := New(&canvas)
	build := func(visible int) {
		t.Helper()
		fillMemoryFrame(&canvas, visible+4096)
		for i := range canvas.Triangles() {
			face := &canvas.Triangles()[i]
			face.EdgeMask = 0
			face.HasClip = true
			face.ClipOf = gfx.Rect{Width: float32(visible), Height: 1}
		}
		if _, err := builder.Build(); err != nil {
			t.Fatal(err)
		}
		if got := len(builder.ClippedTriangles()); got != 2*visible {
			t.Fatalf("kept %d triangles, want %d", got, 2*visible)
		}
	}
	build(390)
	build(2250)
	page := builder.ClippedTriangles()
	if cap(page) >= len(canvas.Triangles()) {
		t.Fatal("reserved the clipped rows")
	}
	build(2350)
	if &page[0] != &builder.ClippedTriangles()[0] {
		t.Fatal("scrolling a few more rows copied the entire triangle buffer")
	}
}

func TestLargeFrameReleasesOldGeometryOnTrim(t *testing.T) {
	var canvas gfx.Canvas
	builder := New(&canvas)
	fillMemoryFrame(&canvas, 2500)
	large, err := builder.Build()
	if err != nil {
		t.Fatal(err)
	}
	builder.Trim()
	peak := builder.graph.Slots()
	fillMemoryFrame(&canvas, 2)
	small, err := builder.Build()
	if err != nil {
		t.Fatal(err)
	}
	builder.Trim()
	if builder.graph.Slots() >= peak || cap(builder.renderer.Rectangles()) >= len(large.Rectangles) {
		t.Fatal("large scene survived replacement")
	}
	if len(small.Rectangles) != 4 {
		t.Fatal("shrinking lost the replacement frame")
	}
	again, err := builder.Build()
	if err != nil || again.Update.Rebuild || again.Update.Count != 0 {
		t.Fatalf("steady frame was rebuilt after trim: %+v, %v", again.Update, err)
	}
}
