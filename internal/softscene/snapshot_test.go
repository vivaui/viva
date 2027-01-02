package softscene

import (
	"runtime"
	"strings"
	"testing"
	"unsafe"
	"weak"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/framebuild"
	"github.com/vivaui/viva/internal/scene"
)

// The builder deliberately sends no labels for the second snapshot. A
// renderer that borrowed the first four bytes would retain the whole file.
func TestEqualLabelReleasesPreviousDocument(t *testing.T) {
	var c gfx.Canvas
	builder := framebuild.New(&c)
	r := new(rowRasterizer)
	s, err := New(r, 128, 32, 1, scene.Color{Alpha: 1}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.Paint()
	draw := func(value string, first bool) {
		t.Helper()
		c.Reset()
		c.Label(value[:4], gfx.Rect{Width: 80, Height: 16}, gfx.TextStyle{Size: 12, Color: gfx.RGB(1, 2, 3)})
		frame, err := builder.Build()
		if err != nil {
			t.Fatal(err)
		}
		if !first && frame.TextLabels != nil {
			t.Fatal("equal text published another label frame")
		}
		changed, err := s.Apply(frame)
		if err != nil {
			t.Fatal(err)
		}
		if changed != first || (len(s.Paint()) > 0) != first || r.calls != 1 {
			t.Fatalf("first=%v changed=%v rasters=%d", first, changed, r.calls)
		}
	}
	old := func() weak.Pointer[byte] {
		snapshot := strings.Repeat("a", 16<<20)
		draw(snapshot, true)
		return weak.Make(unsafe.StringData(snapshot))
	}()
	next := "aaaa" + strings.Repeat("b", (16<<20)-4)
	draw(next, false)
	for range 3 {
		runtime.GC()
	}
	if old.Value() != nil {
		t.Fatal("unchanged label kept the previous 16 MiB document alive")
	}
	runtime.KeepAlive(builder)
	if err := s.RefreshText(); err != nil {
		t.Fatal(err)
	}
	if len(s.Paint()) == 0 || r.calls != 2 || s.labels[0].label.Value != "aaaa" {
		t.Fatal("retained text unavailable after a font refresh")
	}
}

// Initial window contents come from Labels, not Apply. Changing a nearby
// label must not reattach an unchanged grid row to the new source either.
func TestRetainedGridTextWithChangedNeighbor(t *testing.T) {
	var c gfx.Canvas
	builder := framebuild.New(&c)
	draw := func(doc string) {
		c.Reset()
		style := gfx.TextStyle{Size: 12, Color: gfx.RGB(1, 2, 3)}
		c.Clip(gfx.Rect{Width: 128, Height: 32})
		c.LabelRuns(doc[:4], gfx.Rect{Width: 80, Height: 16}, style, 8, []gfx.TextRun{{Bytes: 4, Cells: 4, Color: style.Color}})
		c.Label(doc[4:], gfx.Rect{Y: 16, Width: 80, Height: 16}, style)
		c.Unclip()
	}
	first := strings.Clone("abcdold")
	draw(first)
	if _, err := builder.Build(); err != nil {
		t.Fatal(err)
	}
	r := new(rowRasterizer)
	s, err := New(r, 128, 32, 1, scene.Color{Alpha: 1}, nil, builder.Labels())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.Paint()
	owned := s.labels[0].label.Value
	if owned != "abcd" || unsafe.StringData(owned) == unsafe.StringData(first) || r.calls != 2 {
		t.Fatal("initial scene did not receive an independent grid label")
	}
	next := strings.Clone("abcdnew")
	draw(next)
	frame, err := builder.Build()
	if err != nil {
		t.Fatal(err)
	}
	if changed, err := s.Apply(frame); err != nil || !changed || len(s.Paint()) == 0 || r.calls != 3 {
		t.Fatalf("changed=%v rasters=%d err=%v, want only the neighbor redrawn", changed, r.calls, err)
	}
	if unsafe.StringData(s.labels[0].label.Value) != unsafe.StringData(owned) ||
		s.labels[1].label.Value != "new" || unsafe.StringData(s.labels[1].label.Value) == unsafe.StringData(next[4:]) {
		t.Fatal("partial update borrowed the new snapshot or replaced an unchanged row")
	}
}
