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
