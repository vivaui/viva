package raster

import "github.com/vivaui/viva/internal/render"

// RegionRects is the most rectangles a Region keeps. Each rectangle costs a pass
// over the scene when it is drawn and a request when it is presented, so the
// set stays small; a fifth change joins the rectangle it grows least.
const RegionRects = 4

// regionWholePercent is how much of the canvas, in percent, a region may cover
// before it is drawn whole: beyond it the pixels left out save less than the
// passes and the presents of several rectangles cost.
const regionWholePercent = 60

// Region is a set of at most RegionRects disjoint rectangles of device pixels:
// the parts of a canvas that changed. Two small changes far apart, a caret and
// a clock, stay two small rectangles instead of the box around both. Adding a
// rectangle never loses pixels; the region may cover more than was added when
// it merges. The zero value is empty, and a Region allocates nothing.
type Region struct {
	rects [RegionRects]render.Scissor
	count int
}

// Empty reports whether the region covers no pixel.
func (r *Region) Empty() bool { return r.count == 0 }

// Rects are the region's rectangles, disjoint and not empty. The slice is the
// region's own: it is valid until the region next changes.
func (r *Region) Rects() []render.Scissor { return r.rects[:r.count] }

// Reset empties the region.
func (r *Region) Reset() { r.count = 0 }

// Set makes the region the one rectangle box.
func (r *Region) Set(box render.Scissor) {
	r.count = 0
	r.Add(box)
}

// Area is the number of pixels the region covers.
func (r *Region) Area() int {
	total := 0
	for _, box := range r.rects[:r.count] {
		total += area(box)
	}
	return total
}

// Bounds is the smallest rectangle around the region, empty for an empty one.
func (r *Region) Bounds() render.Scissor {
	if r.count == 0 {
		return render.Scissor{}
	}
	bounds := r.rects[0]
	for _, box := range r.rects[1:r.count] {
		bounds = unionBox(bounds, box)
	}
	return bounds
}

// Add adds the pixels of box. A rectangle it overlaps, or meets along a whole
// side, joins it, so the rectangles stay disjoint and no pixel is drawn twice;
// when the region is full, box joins the rectangle whose bounding box grows the
// least.
func (r *Region) Add(box render.Scissor) {
	if empty(box) {
		return
	}
	for {
		joined := false
		for index := 0; index < r.count; index++ {
			other := r.rects[index]
			if !empty(intersect(other, box)) || area(unionBox(other, box)) == area(other)+area(box) {
				box = unionBox(other, box)
				r.remove(index)
				joined = true
				break
			}
		}
		if !joined {
			break
		}
	}
	if r.count < RegionRects {
		r.rects[r.count] = box
		r.count++
		return
	}
	best, growth := 0, -1
	for index, other := range r.rects[:r.count] {
		if grown := area(unionBox(other, box)) - area(other) - area(box); growth < 0 || grown < growth {
			best, growth = index, grown
		}
	}
	box = unionBox(r.rects[best], box)
	r.remove(best)
	r.Add(box)
}

// AddRegion adds the pixels of another region.
func (r *Region) AddRegion(other *Region) {
	for _, box := range other.rects[:other.count] {
		r.Add(box)
	}
}

// Limit keeps the region inside bounds, and makes it all of bounds when it
// covers so much of them that drawing the rectangles one by one would cost more
// than drawing everything once.
func (r *Region) Limit(bounds render.Scissor) {
	kept := 0
	for _, box := range r.rects[:r.count] {
		if box = intersect(box, bounds); !empty(box) {
			r.rects[kept] = box
			kept++
		}
	}
	r.count = kept
	if kept > 0 && !empty(bounds) && r.Area()*100 >= area(bounds)*regionWholePercent {
		r.rects[0], r.count = bounds, 1
	}
}

func (r *Region) remove(index int) {
	copy(r.rects[index:r.count], r.rects[index+1:r.count])
	r.count--
}

func area(box render.Scissor) int {
	if empty(box) {
		return 0
	}
	return (box.Right - box.Left) * (box.Bottom - box.Top)
}

func unionBox(a, b render.Scissor) render.Scissor {
	return render.Scissor{Left: min(a.Left, b.Left), Top: min(a.Top, b.Top), Right: max(a.Right, b.Right), Bottom: max(a.Bottom, b.Bottom)}
}

// Subtract removes restored pixels from a region of missing pixels. Add
// may conservatively merge pieces when space runs out. This can require
// another repaint, but can never mark absent pixels as safe to read.
func (r *Region) Subtract(restored *Region) {
	for _, cut := range restored.Rects() {
		if r.Empty() {
			return
		}
		var left Region
		for _, box := range r.Rects() {
			b := intersect(box, cut)
			if empty(b) {
				left.Add(box)
				continue
			}
			left.Add(render.Scissor{Left: box.Left, Top: box.Top, Right: box.Right, Bottom: b.Top})
			left.Add(render.Scissor{Left: box.Left, Top: b.Bottom, Right: box.Right, Bottom: box.Bottom})
			left.Add(render.Scissor{Left: box.Left, Top: b.Top, Right: b.Left, Bottom: b.Bottom})
			left.Add(render.Scissor{Left: b.Right, Top: b.Top, Right: box.Right, Bottom: b.Bottom})
		}
		*r = left
	}
}
