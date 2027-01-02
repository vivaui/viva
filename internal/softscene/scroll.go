package softscene

import (
	"github.com/vivaui/viva/internal/raster"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

// A scroll is a candidate until the complete stacks at source and destination
// have been checked. Both boxes are in device pixels. Only Paint moves pixels.
type scroll struct {
	dst render.Scissor
	dy  int
}

func overlap(a, b render.Scissor) render.Scissor {
	c := render.Scissor{Left: max(a.Left, b.Left), Top: max(a.Top, b.Top), Right: min(a.Right, b.Right), Bottom: min(a.Bottom, b.Bottom)}
	if c.Left >= c.Right || c.Top >= c.Bottom {
		return render.Scissor{}
	}
	return c
}

func translated(b render.Scissor, dy int) render.Scissor {
	b.Top += dy
	b.Bottom += dy
	return b
}

// Identified pictures may be different widths, or separated by empty rows.
// Only the common translation matters. Mismatches are caught by valid below.
func (m *scroll) include(old, next raster.Label, bounds render.Scissor) {
	dy := next.Y - old.Y
	if dy == 0 || old.X != next.X || m.dy != 0 && dy != m.dy {
		return
	}
	b := overlap(overlap(labelBox(&next), bounds), translated(overlap(labelBox(&old), bounds), dy))
	if b == (render.Scissor{}) {
		return
	}
	if m.dy == 0 {
		m.dst, m.dy = b, dy
		return
	}
	m.dst = render.Scissor{Left: min(m.dst.Left, b.Left), Top: min(m.dst.Top, b.Top), Right: max(m.dst.Right, b.Right), Bottom: max(m.dst.Bottom, b.Bottom)}
}

func (s *Scene) canCopy(m scroll) bool {
	src := translated(m.dst, -m.dy)
	for _, box := range s.missing.Rects() {
		if overlap(src, box) != (render.Scissor{}) {
			return false
		}
	}
	return true
}

func (m scroll) band() render.Scissor {
	src := translated(m.dst, -m.dy)
	band := m.dst
	band.Top = min(src.Top, m.dst.Top)
	band.Bottom = max(src.Bottom, m.dst.Bottom)
	return band
}

// A fixed background can be copied with the text if its coverage is
// invariant along y. Reject decorations, selection and cursor intersections.
func (m scroll) valid(s *Scene) bool {
	src := translated(m.dst, -m.dy)
	band := m.band()
	for i := range s.Rects {
		r := &s.Rects[i]
		box := raster.Box(r, s.Scale)
		if r.Clipped {
			clip, ok := render.ScissorOf(r.Clip, s.Scale, s.Canvas.Width, s.Canvas.Height)
			if !ok {
				continue
			}
			box = overlap(box, clip)
		}
		if overlap(box, band) == (render.Scissor{}) {
			continue
		}
		if r.Kind != scene.KindRectangle || r.Radius != 0 || box.Top > band.Top || box.Bottom < band.Bottom {
			return false
		}
	}
	// Walk the previous and current paint lists in lockstep, skipping
	// everything outside the copy. Compare the actual immutable pictures,
	// z order and visible subrects, not just their identifiers.
	old := s.drawn
	for i := range s.labels {
		slot := &s.labels[i]
		if !slot.visible {
			continue
		}
		next := &slot.placed
		b := overlap(labelBox(next), m.dst)
		if b == (render.Scissor{}) {
			continue
		}
		for len(old) > 0 && overlap(labelBox(&old[0]), src) == (render.Scissor{}) {
			old = old[1:]
		}
		if len(old) == 0 {
			return false
		}
		prev := &old[0]
		if prev.Image || next.Image || prev.X != next.X || prev.Y+m.dy != next.Y ||
			prev.Layer != next.Layer || prev.ShapesBefore != next.ShapesBefore ||
			prev.Width != next.Width || prev.Height != next.Height || prev.Color != next.Color ||
			len(prev.Pix) == 0 || len(next.Pix) == 0 || &prev.Pix[0] != &next.Pix[0] ||
			translated(overlap(labelBox(prev), src), m.dy) != b {
			return false
		}
		if prev.HasQuad != next.HasQuad || next.HasQuad && !sameQuadAfterScroll(prev, next, s.Scale, m.dy) {
			return false
		}
		old = old[1:]
	}
	for i := range old {
		if overlap(labelBox(&old[i]), src) != (render.Scissor{}) {
			return false
		}
	}
	return true
}

// sameQuadAfterScroll compares the sampling and tint of the two pictures.
// A matching box and texture do not show whether its corners moved together.
func sameQuadAfterScroll(previous, next *raster.Label, scale float32, dy int) bool {
	if previous.Tint != next.Tint || previous.SourceWidth != next.SourceWidth ||
		previous.SourceHeight != next.SourceHeight || previous.Stride != next.Stride {
		return false
	}
	for i, point := range previous.Quad {
		corner := next.Quad[i]
		// The quad rasterizer converts logical coordinates to device pixels
		// in float64. Copy only when those positions differ by exactly dy.
		if point.X != corner.X || float64(point.Y)*float64(scale)+float64(dy) != float64(corner.Y)*float64(scale) {
			return false
		}
	}
	return true
}

// Move the common pixels before painting any newly exposed pixels. The
// presenter still needs the entire changed region, including the copy.
func (m scroll) move(c *raster.Canvas, damage []render.Scissor, rest []render.Scissor) []render.Scissor {
	d := m.dst
	y, end, step := d.Top, d.Bottom, 1
	if m.dy > 0 {
		y, end, step = d.Bottom-1, d.Top-1, -1
	}
	for ; y != end; y += step {
		dst := y*c.Stride + d.Left*4
		src := dst - m.dy*c.Stride
		copy(c.Pix[dst:], c.Pix[src:src+(d.Right-d.Left)*4])
	}
	for _, box := range damage {
		cut := overlap(box, d)
		if cut == (render.Scissor{}) {
			rest = append(rest, box)
			continue
		}
		if box.Top < cut.Top {
			rest = append(rest, render.Scissor{Left: box.Left, Right: box.Right, Top: box.Top, Bottom: cut.Top})
		}
		if cut.Bottom < box.Bottom {
			rest = append(rest, render.Scissor{Left: box.Left, Right: box.Right, Top: cut.Bottom, Bottom: box.Bottom})
		}
		if box.Left < cut.Left {
			rest = append(rest, render.Scissor{Left: box.Left, Right: cut.Left, Top: cut.Top, Bottom: cut.Bottom})
		}
		if cut.Right < box.Right {
			rest = append(rest, render.Scissor{Left: cut.Right, Right: box.Right, Top: cut.Top, Bottom: cut.Bottom})
		}
	}
	return rest
}

// Keep up to four retired rows (at most 512 KiB each) until the next
// repaint. Hidden slots and duplicated identities can still own pictures.
// A caller's bitmap must never be reused as a text rasterization target.
func (s *Scene) recycleRows() {
	sh := s.shift
	if sh.busy == nil {
		sh.busy = make(map[*byte]bool, len(s.labels)+len(sh.spare))
	}
	for i := range s.labels {
		if p := s.labels[i].image.pixels; len(p) > 0 {
			sh.busy[&p[0]] = true
		}
	}
	n := 0
	for i := range s.drawn {
		l := &s.drawn[i]
		if l.Image || len(l.Pix) == 0 || cap(l.Pix) > 512<<10 || sh.busy[&l.Pix[0]] {
			continue
		}
		sh.busy[&l.Pix[0]] = true
		sh.spare[n] = l.Pix
		n++
		if n == len(sh.spare) {
			break
		}
	}
	clear(sh.busy)
}

// Trim drops spare row storage without invalidating live pictures.
func (s *Scene) Trim() {
	if s.shift != nil {
		clear(s.shift.spare[:])
	}
}

func (sh *labelShift) buffer(size int) []byte {
	if sh != nil {
		for i, p := range sh.spare {
			if cap(p) >= size && cap(p) <= size*2 {
				sh.spare[i] = nil
				p = p[:size]
				clear(p)
				return p
			}
		}
	}
	return make([]byte, size)
}
