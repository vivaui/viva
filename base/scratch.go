package base

import "unsafe"

// scratch is the memory the layout borrows beyond the node tree, reused from frame to
// frame so a warm page allocates nothing.
type scratch struct {
	rowPlan      labelRowPlan
	options      []listOption
	optionPaints []optionPaint
	optionCount  int
	keepOptions  bool
	button       leafButtonStyle
	theme        Theme     // the theme of the element a recipe is applied to
	abs          []int32   // the absolute elements, in the order declared
	sticky       []int32   // the sticky elements
	stuck        []int32   // the sticky elements held away from their place in the flow
	rows         []float32 // the height of each row of the Grid being laid out
	rowAt        []float32 // the offset of each of its rows
	cells        []bool    // which cells of a Grid row-spanning elements have taken
}

func (s *scratch) reset() {
	s.rowPlan.used = false
	s.options = s.options[:0]
	s.optionCount, s.keepOptions = 0, false
	s.abs, s.sticky, s.stuck = s.abs[:0], s.sticky[:0], s.stuck[:0]
}

// frameTails is the length each pointer-holding slice of a Frame had when the
// last frame ended.
type frameTails struct {
	nodes, exts, images, lines, addons, states, stops, wraps, ellipses int
}

// releaseTail clears items[len(items):*end], what the last frame held past this
// one's length, and records this length for the next. Everything past it was
// cleared before, so the cost is what the slice shrank by, not its capacity.
func releaseTail[T any](items []T, end *int) {
	if *end > len(items) && *end <= cap(items) {
		clear(items[len(items):*end])
	}
	*end = len(items)
}

// trimFlexCapacity gives back a slice's backing array when it is far larger
// than its content. A page that once had a large table should not keep that
// capacity for the view's whole life. Large is counted in elements and in
// bytes: 4096 small ones, or 64 KiB of large ones such as an Extra.
//
// A trim must at least halve the capacity. The floor it trims to is counted in
// elements, so for an element large enough the floor is itself past minBytes:
// without that rule every frame of a small page would trim the same floor-sized
// array again and allocate it anew.
func trimFlexCapacity[T any](Items []T) []T {
	const minCapacity, minBytes = 4096, 64 << 10
	const ratio = 4
	var zero T
	large := cap(Items) > minCapacity || uintptr(cap(Items))*unsafe.Sizeof(zero) > minBytes
	if !large || len(Items)*ratio >= cap(Items) {
		return Items
	}
	size := max(len(Items)*2, minCapacity/64)
	if size*2 > cap(Items) {
		return Items
	}
	next := make([]T, len(Items), size)
	copy(next, Items)
	return next
}
