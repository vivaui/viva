//go:build darwin || windows || linux

package headless

import (
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"testing"
)

func querySession(t testing.TB) *Session {
	t.Helper()
	s, err := Open(app.Config{Title: "lookup", Width: 320, Height: 240, Paint: func(c *gfx.Canvas, size gfx.Size) {
		r := gfx.Rect{Width: 100, Height: 30}
		for range 10000 {
			c.Fill(r, gfx.Color{Alpha: 1})
		}
		c.Label("sample", r, gfx.TextStyle{Size: 12})
		c.HitWithLabel(gfx.Item(1), r, "Save")
	}}, nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func TestQueryDoesNotCopyGeometry(t *testing.T) {
	s := querySession(t)
	if n := testing.AllocsPerRun(10, func() {
		if hit, ok := s.Hit("Save"); !ok || hit.ID != gfx.Item(1) || !s.HasText("amp") {
			t.Fatal("query lost a control or text")
		}
	}); n != 0 {
		t.Fatalf("Hit and HasText allocated %v times", n)
	}
	texts := s.Texts()
	texts[0] = "changed"
	if !s.HasText("sample") {
		t.Fatal("Texts exposed the canvas backing array")
	}
}

func BenchmarkHitOnLargeFrame(b *testing.B) {
	s := querySession(b)
	b.ReportAllocs()
	for b.Loop() {
		if _, ok := s.Hit("Save"); !ok {
			b.Fatal("missing hit")
		}
	}
}
