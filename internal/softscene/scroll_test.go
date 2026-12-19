package softscene

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

type rowRasterizer struct {
	noText
	calls int
}

func (r *rowRasterizer) Rasterize(l platform.TextLabel, _ float32, _, w, h int, _ bool) ([]byte, bool, error) {
	r.calls++
	p := make([]byte, 4*w*h)
	for i := 0; i < len(p); i += 4 {
		p[i], p[i+2], p[i+3] = l.Value[len(l.Value)-1], byte(l.FontGeneration), 255
	}
	return p, false, nil
}

func scrollingLabels(first, count int) []platform.TextLabel {
	labels := make([]platform.TextLabel, count)
	for i := range labels {
		id := first + i
		labels[i] = platform.TextLabel{Identity: gfx.TextIdentity{Owner: 1, Item: uint64(id)}, Value: fmt.Sprintf("row %d", id), FontSize: 12, Width: 128, Height: 16, Y: float32(i * 16)}
	}
	return labels
}

func TestScrollReusesOnlyIdenticalPictures(t *testing.T) {
	r := new(rowRasterizer)
	s, err := New(r, 128, 128, 1, scene.Color{Alpha: 1}, nil, scrollingLabels(0, 8))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.Paint()
	check := func(labels []platform.TextLabel, want int) {
		t.Helper()
		r.calls = 0
		if err := s.setLabels(labels); err != nil {
			t.Fatal(err)
		}
		s.Paint()
		if r.calls != want {
			t.Errorf("rasterized %d rows, want %d", r.calls, want)
		}
		fresh, err := New(new(rowRasterizer), 128, 128, 1, s.Clear, nil, labels)
		if err != nil {
			t.Fatal(err)
		}
		defer fresh.Close()
		fresh.Paint()
		if !bytes.Equal(fresh.Canvas.Pix, s.Canvas.Pix) {
			t.Fatal("scrolled scene differs from a fresh paint")
		}
	}
	check(scrollingLabels(2, 6), 0)
	check(scrollingLabels(1, 7), 1)
	next := scrollingLabels(0, 8)
	next[3].Value = "edited"
	next[4].FontGeneration = 50
	next[5].Runs = []gfx.TextRun{{Bytes: 5, Cells: 5}}
	next[6].Identity.Owner = 2
	check(next, 5)
	check(next, 0)
	check(scrollingLabels(80, 8), 8)
}

func TestRetainedBitmapChangesComposition(t *testing.T) {
	l := platform.TextLabel{Width: 4, Height: 4, Bitmap: []byte{0, 0, 255, 255}, BitmapWidth: 1, BitmapHeight: 1, BitmapStride: 4}
	rects := []render.Rectangle{{Bounds: scene.Rect{Width: 4, Height: 4}, Color: scene.Color{Blue: 1, Alpha: 1}}}
	s, err := New(noText{}, 4, 4, 1, scene.Color{Alpha: 1}, rects, []platform.TextLabel{l})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.Paint()
	for _, change := range []func(){func() { l.ShapesBefore = 1 }, func() { l.ImageFade = .5 }, func() { l.ImageRadius = 2 }} {
		change()
		if err := s.setLabels([]platform.TextLabel{l}); err != nil {
			t.Fatal(err)
		}
		if len(s.Paint()) == 0 {
			t.Error("changed composition caused no damage")
		}
		fresh, err := New(noText{}, 4, 4, 1, s.Clear, rects, []platform.TextLabel{l})
		if err != nil {
			t.Fatal(err)
		}
		fresh.Paint()
		if !bytes.Equal(s.Canvas.Pix, fresh.Canvas.Pix) {
			t.Error("old compositing parameters left on screen")
		}
		fresh.Close()
	}
}

func BenchmarkScrollIdentifiedRows(b *testing.B) {
	rows := [2][]platform.TextLabel{scrollingLabels(0, 64), scrollingLabels(3, 64)}
	r := new(rowRasterizer)
	s, err := New(r, 128, 1024, 1, scene.Color{Alpha: 1}, nil, rows[0])
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	r.calls = 0
	b.ReportAllocs()
	for i := 1; b.Loop(); i++ {
		if err := s.setLabels(rows[i%2]); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(r.calls)/float64(b.N), "rasters/frame")
}

type failingRasterizer struct {
	rowRasterizer
	fail bool
}

func (r *failingRasterizer) Rasterize(l platform.TextLabel, scale float32, skip, w, h int, lcd bool) ([]byte, bool, error) {
	if r.fail {
		return nil, false, fmt.Errorf("raster failed")
	}
	return r.rowRasterizer.Rasterize(l, scale, skip, w, h, lcd)
}

func TestRetryAfterRasterError(t *testing.T) {
	r := new(failingRasterizer)
	s, err := New(r, 128, 16, 1, scene.Color{Alpha: 1}, nil, scrollingLabels(0, 1))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.Paint()
	next := scrollingLabels(1, 1)
	r.fail = true
	if err := s.setLabels(next); err == nil {
		t.Fatal("expected raster error")
	}
	r.fail = false
	if err := s.setLabels(next); err != nil {
		t.Fatal(err)
	}
	if len(s.Paint()) == 0 || r.calls != 2 || s.labels[0].image.pixels[0] != '1' {
		t.Fatal("retry kept the old picture under the new identity")
	}
}

func TestShrinkAfterLargeScroll(t *testing.T) {
	r := new(rowRasterizer)
	labels := scrollingLabels(1, 1024)
	for i := range labels {
		labels[i].Y = 0
		labels[i].Width = 1
		labels[i].Height = 1
	}
	s, err := New(r, 8, 8, 1, scene.Color{Alpha: 1}, nil, labels)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for range 3 {
		if err := s.setLabels(labels); err != nil {
			t.Fatal(err)
		}
		s.Paint()
		r.calls = 0
		if err := s.setLabels(labels[len(labels)-3:]); err != nil {
			t.Fatal(err)
		}
		s.Paint()
		if r.calls != 0 {
			t.Fatalf("rasterized %d rows from retained tail", r.calls)
		}
		if cap(s.labels) > 256 || cap(s.drawn) > 256 || s.shift != nil {
			t.Fatalf("retained peak label buffers: %d, %d, shift=%t", cap(s.labels), cap(s.drawn), s.shift != nil)
		}
	}
}

// A shape inserted ahead of a label and its background shifts both slots.
// Keeping the old count instead moves the label behind that background.
func TestShapeInsertionAndLabelOrder(t *testing.T) {
	for _, mode := range []string{"shift", "cross", "retained"} {
		t.Run(mode, func(t *testing.T) {
			bg := render.Rectangle{ID: 1, Bounds: scene.Rect{Width: 4, Height: 4}, Color: scene.Color{Blue: 1, Alpha: 1}}
			caret := render.Rectangle{ID: 2, Bounds: scene.Rect{X: 12, Width: 1, Height: 1}, Color: scene.Color{Alpha: 1}}
			l := platform.TextLabel{Width: 4, Height: 4, Bitmap: []byte{0, 0, 255, 255}, BitmapWidth: 1, BitmapHeight: 1, BitmapStride: 4, ShapesBefore: 1}
			s, err := New(noText{}, 16, 4, 1, scene.Color{Alpha: 1}, []render.Rectangle{bg}, []platform.TextLabel{l})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			s.Paint()
			f := platform.Frame{Update: render.Update{Count: 2}, Rectangles: []render.Rectangle{caret, bg}}
			if mode == "shift" {
				l.ShapesBefore = 2
			}
			if mode != "retained" {
				f.TextLabels = []platform.TextLabel{l}
			}
			if _, err := s.Apply(f); err != nil {
				t.Fatal(err)
			}
			if mode == "shift" && s.Damage.Area() != 1 {
				t.Errorf("unrelated insertion damaged %d pixels", s.Damage.Area())
			}
			s.Paint()
			if red := overlayPixel(t, s, 0, 0)[2] == 255; red != (mode == "shift") {
				t.Errorf("label above background: %v", red)
			}
		})
	}
}

func TestShapeOrderAcrossGaps(t *testing.T) {
	var order shapeOrder
	order.reset(2)
	pairs := [][2]int{{0, 2}, {1, 3}, {4, 4}, {5, 6}, {6, 7}, {7, 8}}
	for _, p := range pairs {
		order.match(p[0], p[1])
	}
	for a := 0; a <= 12; a++ {
		for b := 0; b <= 12; b++ {
			want := min(a, 2) != min(b, 2)
			for _, p := range pairs {
				want = want || (p[0]+2 < a) != (p[1]+2 < b)
			}
			if order.crossed(uint32(a), uint32(b)) != want {
				t.Fatalf("order %d -> %d should cross: %t", a, b, want)
			}
		}
	}
}
