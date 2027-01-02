package softscene

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/raster"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

type rowRasterizer struct {
	noText
	calls int
}

func (r *rowRasterizer) Rasterize(l platform.TextLabel, _ float32, _, w, h int, _ bool, p []byte) ([]byte, bool, error) {
	r.calls++
	if len(p) != 4*w*h {
		panic("bad raster target")
	}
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
	for _, change := range []func(){
		func() { l.ShapesBefore = 1 },
		func() { l.ImageFade = .5 },
		func() { l.ImageRadius = 2 },
		func() { l.HasImageTint, l.ImageTint = true, gfx.Color{Red: 1, Green: 0, Blue: 0, Alpha: 0.5} },
	} {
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

func (r *failingRasterizer) Rasterize(l platform.TextLabel, scale float32, skip, w, h int, lcd bool, dst []byte) ([]byte, bool, error) {
	if r.fail {
		return nil, false, fmt.Errorf("raster failed")
	}
	return r.rowRasterizer.Rasterize(l, scale, skip, w, h, lcd, dst)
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

// Compare the retained pixels to a clean composition in both directions.
// An intervening event can invalidate a proposed copy before Paint.
func TestScrollCompositionMatchesFreshFrames(t *testing.T) {
	for _, mode := range []string{"plain", "cursor", "clipped", "queued", "overlay", "resize", "repeated", "layer"} {
		t.Run(mode, func(t *testing.T) {
			background := render.Rectangle{Kind: scene.KindRectangle, Bounds: scene.Rect{Width: 200, Height: 200}, Color: scene.Color{Green: .8, Alpha: 1}}
			rects := []render.Rectangle{background}
			if mode == "cursor" {
				rects = append(rects, render.Rectangle{Kind: scene.KindRectangle, Bounds: scene.Rect{X: 30, Y: 52, Width: 3, Height: 13}, Color: scene.Color{Green: 1, Alpha: 1}, Layer: 3})
			}
			rows := func(first int) []platform.TextLabel {
				labels := scrollingLabels(first, 8)
				for i := range labels {
					l := &labels[i]
					l.X = 6
					l.Width -= float32((first + i) % 3 * 8)
					l.Layer = 1
					if mode == "clipped" {
						l.Clipped = true
						l.Clip = gfx.Rect{X: 12, Y: 9, Width: 100, Height: 105}
					}
				}
				if mode == "layer" && first%2 == 1 {
					labels[3].Layer = 0
				}
				if mode == "repeated" {
					labels[5] = labels[3]
					labels[5].Y = 80
				}
				return labels
			}
			s, err := New(new(rowRasterizer), 145, 140, 1, scene.Color{}, rects, rows(0))
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			s.Paint()
			for _, first := range []int{2, 4, 2, 0, 1, 3, 5, 2} {
				if mode == "queued" {
					if _, err := s.Apply(platform.Frame{TextLabels: rows(first + 1)}); err != nil {
						t.Fatal(err)
					}
				}
				labels := rows(first)
				if _, err := s.Apply(platform.Frame{TextLabels: labels}); err != nil {
					t.Fatal(err)
				}
				if mode == "resize" {
					if err := s.Resize(145, 132+first); err != nil {
						t.Fatal(err)
					}
				}
				fresh, err := New(new(rowRasterizer), s.Canvas.Width, s.Canvas.Height, 1, scene.Color{}, rects, labels)
				if err != nil {
					t.Fatal(err)
				}
				if mode == "overlay" {
					overlay := raster.Label{X: 12, Y: 34, Width: 1, Height: 1, Stride: 4, Pix: []byte{0, 255, 0, 255}, Layer: 4}
					s.SetOverlay(overlay, first%2 == 0)
					fresh.SetOverlay(overlay, first%2 == 0)
				}
				damage := s.Paint()
				fresh.Paint()
				if len(damage) == 0 || !bytes.Equal(s.Canvas.Pix, fresh.Canvas.Pix) {
					t.Fatalf("scroll to %d differs from a fresh frame", first)
				}
				fresh.Close()
				if len(s.Paint()) != 0 {
					t.Fatal("scroll scheduled another paint")
				}
			}
		})
	}
}

func TestScrollRecyclesRetiredRows(t *testing.T) {
	rows := [2][]platform.TextLabel{scrollingLabels(1, 20), scrollingLabels(4, 20)}
	s, err := New(new(rowRasterizer), 128, 320, 1, scene.Color{}, nil, rows[0])
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.Paint()
	cycle := func() {
		for _, i := range []int{1, 0} {
			if _, err := s.Apply(platform.Frame{TextLabels: rows[i]}); err != nil {
				t.Fatal(err)
			}
			s.Paint()
		}
	}
	cycle()
	if n := testing.AllocsPerRun(30, cycle); n != 0 {
		t.Fatalf("steady scroll reallocated retired rows: %v allocations", n)
	}
}

func TestScrollReusesOnlyEquivalentQuadPictures(t *testing.T) {
	white := platform.Color{Red: 1, Green: 1, Blue: 1, Alpha: 1}
	red := platform.Color{Red: 1, Alpha: 1}
	green := platform.Color{Green: 1, Alpha: 1}
	tests := []struct {
		name       string
		changeQuad func(*platform.TextLabel)
		wantReuse  bool
	}{
		{name: "whole-pixel translation", wantReuse: true},
		{name: "tint changed", changeQuad: func(label *platform.TextLabel) {
			label.Tint = [4]platform.Color{green, green, green, green}
		}},
		{name: "shape changed within the same bounds", changeQuad: func(label *platform.TextLabel) {
			label.Quad[0].Y += 4
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			row := platform.TextLabel{
				Identity: gfx.TextIdentity{Owner: 1, Item: 1},
				Value:    "row", X: 10, Y: 18, Width: 106, Height: 42, FontSize: 14, Color: white,
			}
			outside := platform.TextLabel{Value: "other", Y: 140, Width: 10, Height: 10, FontSize: 8, Color: white}
			warped := platform.TextLabel{
				Value: "quad", Width: 28, Height: 20, FontSize: 14, Color: white, Layer: 1, HasQuad: true,
				Quad: [4]gfx.Point{{X: 20, Y: 26}, {X: 98, Y: 22}, {X: 30, Y: 55}, {X: 104, Y: 51}},
				Tint: [4]platform.Color{red, red, red, red},
			}
			const width, height, scale, shift = 160, 120, 1.25, 8
			clearColor := scene.Color{Alpha: 1}
			incremental, err := New(&trackingText{}, width, height, scale, clearColor, nil, []platform.TextLabel{row, outside, warped})
			if err != nil {
				t.Fatal(err)
			}
			defer incremental.Close()
			incremental.Paint()

			row.Y += shift
			for i := range warped.Quad {
				warped.Quad[i].Y += shift
			}
			if test.changeQuad != nil {
				test.changeQuad(&warped)
			}
			// A moved, identified row seeds the scroll. The quad has no
			// identity and stays in the same slot, but overlaps the copy.
			labels := []platform.TextLabel{outside, row, warped}
			if _, err := incremental.Apply(platform.Frame{TextLabels: labels}); err != nil {
				t.Fatal(err)
			}
			if incremental.shift == nil || incremental.shift.move.dy != shift*scale {
				t.Fatal("expected scroll candidate from the moved row")
			}
			if reuse := incremental.shift.move.valid(incremental); reuse != test.wantReuse {
				t.Errorf("using copied pixels = %t, want %t", reuse, test.wantReuse)
			}
			incremental.Paint()

			fresh, err := New(&trackingText{}, width, height, scale, clearColor, nil, labels)
			if err != nil {
				t.Fatal(err)
			}
			defer fresh.Close()
			fresh.Paint()
			if !bytes.Equal(incremental.Canvas.Pix, fresh.Canvas.Pix) {
				t.Fatal("scrolled quad differs from a fresh paint")
			}
		})
	}
}

func TestScrollRepaintsDamageWhenLocalPixelsWereDiscarded(t *testing.T) {
	const width, height = 320, 260
	background := render.Rectangle{
		Kind:   scene.KindRectangle,
		Bounds: scene.Rect{Width: width, Height: height},
		Color:  scene.Color{Green: .7, Alpha: 1},
	}
	rects := []render.Rectangle{background}
	s, err := New(new(rowRasterizer), width, height, 1, scene.Color{}, rects, scrollingLabels(0, 8))
	if err != nil {
		t.Fatal(err)
	}
	s.Paint()
	shown := bytes.Clone(s.Canvas.Pix)
	clear(s.Canvas.Pix)
	s.DiscardPixels()
	for step, first := range []int{2, 3, 1} {
		labels := scrollingLabels(first, 8)
		if _, err := s.Apply(platform.Frame{TextLabels: labels}); err != nil {
			t.Fatal(err)
		}
		if s.shift == nil || s.shift.move.dy == 0 || !s.shift.move.valid(s) {
			t.Fatal("expected a safe translation")
		}
		if s.canCopy(s.shift.move) != (step != 0) {
			t.Fatalf("unexpected scroll source validity at step %d", step)
		}
		boxes := s.Paint()
		if len(boxes) == 1 && boxes[0] == s.Canvas.Bounds() {
			t.Fatal("recovering a dirty region repainted the whole canvas")
		}
		for _, box := range boxes {
			for row := box.Top; row < box.Bottom; row++ {
				start := row*s.Canvas.Stride + box.Left*4
				end := row*s.Canvas.Stride + box.Right*4
				copy(shown[start:end], s.Canvas.Pix[start:end])
			}
		}
		fresh, err := New(new(rowRasterizer), width, height, 1, scene.Color{}, rects, labels)
		if err != nil {
			t.Fatal(err)
		}
		fresh.Paint()
		if !bytes.Equal(shown, fresh.Canvas.Pix) {
			t.Fatalf("scroll to %d after reclaim differs from a fresh frame", first)
		}
	}
}

func TestScrollAfterPaintingOnlyForeground(t *testing.T) {
	rows := func(first int) []platform.TextLabel {
		ls := scrollingLabels(first, 8)
		for i := range ls {
			ls[i].ShapesBefore = 1
			ls[i].X = 31
			ls[i].Y += 18
		}
		return ls
	}
	bg := render.Rectangle{Kind: scene.KindRectangle, Bounds: scene.Rect{Width: 400, Height: 300}, Color: scene.Color{Blue: 1, Alpha: 1}}
	s, err := NewDeferred(new(rowRasterizer), 400, 300, 1, scene.Color{}, []render.Rectangle{bg}, rows(0))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.Canvas.Pix != nil {
		t.Fatal("allocated a temporary canvas")
	}
	s.Canvas.Resize(400, 300)
	_, fg, ok := s.SolidSurround()
	if !ok {
		t.Fatal("expected a solid surround")
	}
	s.DiscardPixels()
	s.Damage.Set(fg)
	s.Paint()
	if s.missing.Empty() {
		t.Fatal("exterior pixels are absent")
	}
	if _, err = s.Apply(platform.Frame{TextLabels: rows(1)}); err != nil {
		t.Fatal(err)
	}
	if s.shift == nil || s.shift.move.dy == 0 || !s.shift.move.valid(s) || !s.canCopy(s.shift.move) {
		t.Fatal("the painted foreground should supply the scroll")
	}
	s.Paint()
	s.DamageAll()
	s.Paint()
	if !s.missing.Empty() {
		t.Fatal("full repaint left missing pixels")
	}
}

func TestChangingTextReusesOnlyRetiredStorage(t *testing.T) {
	rows := scrollingLabels(1, 2)
	rows[0].Identity = gfx.TextIdentity{}
	s, err := New(new(rowRasterizer), 128, 64, 1, scene.Color{}, nil, rows)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.Paint()
	initial := &s.labels[0].image.pixels[0]
	change := func(value string) {
		rows[0].Value = value
		if _, err := s.Apply(platform.Frame{TextLabels: rows}); err != nil {
			t.Fatal(err)
		}
		s.Paint()
	}
	change("B")
	if &s.labels[0].image.pixels[0] == initial {
		t.Fatal("overwrote the last presented picture")
	}
	change("C")
	if &s.labels[0].image.pixels[0] != initial {
		t.Fatal("did not reuse the retired picture")
	}
	if n := testing.AllocsPerRun(30, func() { change("D"); change("C") }); n != 0 {
		t.Fatalf("steady changes allocated %v times", n)
	}
	// Move an identified picture to a hidden slot while changing its previous
	// position. The next update must not draw into that borrowed picture.
	hidden := rows[1]
	hidden.Y = 128
	rows[1] = scrollingLabels(9, 1)[0]
	rows = append(rows, hidden, hidden)
	change("E")
	for _, p := range s.shift.spare {
		if len(p) > 0 && &p[0] == &s.labels[2].image.pixels[0] {
			t.Fatal("recycled a hidden picture")
		}
	}
	change("F")
	for _, i := range []int{2, 3} {
		if s.labels[i].image.pixels[0] != '2' {
			t.Fatal("changed a hidden or shared picture")
		}
	}
	s.Trim()
	for _, p := range s.shift.spare {
		if p != nil {
			t.Fatal("idle retained a spare")
		}
	}
}

func BenchmarkChangingText(b *testing.B) {
	rows := scrollingLabels(1, 1)
	rows[0].Identity = gfx.TextIdentity{}
	s, err := New(new(rowRasterizer), 128, 64, 1, scene.Color{}, nil, rows)
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	s.Paint()
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		rows[0].Value = []string{"Counter 001", "Counter 002"}[i%2]
		if _, err := s.Apply(platform.Frame{TextLabels: rows}); err != nil {
			b.Fatal(err)
		}
		s.Paint()
	}
}
