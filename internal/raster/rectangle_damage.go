package raster

import (
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
)

// RectangleDamage tracks the device pixels two versions of a rectangle list may
// paint between them, matching a shifted suffix by scene ID so shapes that only
// moved to another slot do not damage their pixels. The zero value is ready to
// use, keeps its index map between calls and allocates nothing once warm.
type RectangleDamage struct {
	byID map[scene.ID]int
}

// AddChanged adds the pixels old and next may paint at one slot.
func (damage *RectangleDamage) AddChanged(region *Region, old, next *render.Rectangle, scale float32) {
	region.Add(Box(old, scale))
	region.Add(Box(next, scale))
}

// AddSuffix adds the pixels that differ between an old and a new rectangle
// suffix. Rectangles that draw nothing take no part. When a rectangle without
// an ID, a repeated ID, or a reordering of existing shapes cannot be matched
// across slots, the whole suffixes damage.
func (damage *RectangleDamage) AddSuffix(region *Region, old, next []render.Rectangle, scale float32) {
	damage.AddSuffixWithOrder(region, old, next, scale, nil)
}

// AddSuffixWithOrder also reports the old and new slots of unchanged shapes.
// The caller can compare their positions relative to interleaved text. If the
// suffix is repainted in full, any matches already reported are redundant.
func (damage *RectangleDamage) AddSuffixWithOrder(region *Region, old, next []render.Rectangle, scale float32, match func(int, int)) {
	addAll := func() {
		for index := range old {
			region.Add(Box(&old[index], scale))
		}
		for index := range next {
			region.Add(Box(&next[index], scale))
		}
	}
	empty := func(rectangle *render.Rectangle) bool {
		box := Box(rectangle, scale)
		return box.Right <= box.Left || box.Bottom <= box.Top
	}
	for index := range old {
		if !empty(&old[index]) && old[index].ID == 0 {
			addAll()
			return
		}
	}
	for index := range next {
		if !empty(&next[index]) && next[index].ID == 0 {
			addAll()
			return
		}
	}
	if damage.byID == nil {
		damage.byID = make(map[scene.ID]int, len(old))
	}
	clear(damage.byID)
	for index := range old {
		if empty(&old[index]) {
			continue
		}
		if _, duplicate := damage.byID[old[index].ID]; duplicate {
			addAll()
			return
		}
		damage.byID[old[index].ID] = index
	}
	previousAt, reordered := -1, false
	for index := range next {
		rectangle := next[index]
		if empty(&rectangle) {
			continue
		}
		at, found := damage.byID[rectangle.ID]
		if !found {
			region.Add(Box(&rectangle, scale))
			continue
		}
		if at < previousAt {
			reordered = true
		}
		previousAt = max(previousAt, at)
		if previous := old[at]; previous != rectangle {
			region.Add(Box(&previous, scale))
			region.Add(Box(&rectangle, scale))
		} else if match != nil && !reordered {
			match(at, index)
		}
		delete(damage.byID, rectangle.ID)
	}
	if reordered {
		// Existing shapes changed their painting order, which can composite
		// them differently wherever they overlap: repaint the suffix.
		addAll()
		return
	}
	for _, at := range damage.byID {
		region.Add(Box(&old[at], scale))
	}
}
