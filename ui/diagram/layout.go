package diagram

import (
	"cmp"
	"slices"

	"github.com/vivaui/viva/gfx"
)

// Gaps are the distances Layout keeps: between boxes that lines join and the ones beside
// them, and around all of them.
type Gaps struct {
	Across, Down, Margin float32
	// Width is how wide the boxes without lines may be placed before they go on below.
	Width float32
}

// Layout places boxes of the given sizes so that the lines run from left to right as far
// as they can. Boxes that are joined stay together, each such group below the last, and
// the boxes without a line follow in rows. The edges are pairs of places in sizes.
func Layout(sizes []gfx.Size, edges [][2]int, gaps Gaps) []gfx.Point {
	next, before := make([][]int, len(sizes)), make([][]int, len(sizes))
	seen := map[[2]int]bool{}
	for _, edge := range edges {
		if edge[0] == edge[1] || seen[edge] {
			continue
		}
		seen[edge] = true
		next[edge[0]] = append(next[edge[0]], edge[1])
		before[edge[1]] = append(before[edge[1]], edge[0])
	}
	places := make([]gfx.Point, len(sizes))
	top := gaps.Margin
	var alone []int
	placed := make([]bool, len(sizes))
	var groups [][]int
	for i := range sizes {
		if placed[i] {
			continue
		}
		if len(next[i])+len(before[i]) == 0 {
			alone = append(alone, i)
			continue
		}
		group := []int{i}
		placed[i] = true
		for at := 0; at < len(group); at++ {
			for _, other := range slices.Concat(next[group[at]], before[group[at]]) {
				if !placed[other] {
					placed[other] = true
					group = append(group, other)
				}
			}
		}
		groups = append(groups, group)
	}
	slices.SortStableFunc(groups, func(a, b []int) int { return cmp.Compare(len(b), len(a)) })
	for _, group := range groups {
		top = layoutGroup(group, sizes, next, before, gaps, places, top) + gaps.Down
	}
	x, height := gaps.Margin, float32(0)
	for _, i := range alone {
		if x > gaps.Margin && x+sizes[i].Width > gaps.Margin+gaps.Width {
			x, top, height = gaps.Margin, top+height+gaps.Down, 0
		}
		places[i] = gfx.Point{X: x, Y: top}
		x, height = x+sizes[i].Width+gaps.Across, max(height, sizes[i].Height)
	}
	return places
}

// layoutGroup places boxes that are joined in columns and returns where they end.
func layoutGroup(group []int, sizes []gfx.Size, next, before [][]int, gaps Gaps, places []gfx.Point, top float32) float32 {
	// A box is in the column after the last of those with a line to it. A line that closes
	// a circle is left out of that, or there would be no last one.
	column := map[int]int{}
	const inWork = -1
	var find func(i int) int
	find = func(i int) int {
		if known, ok := column[i]; ok {
			return known
		}
		column[i] = inWork
		at := 0
		for _, other := range before[i] {
			if known := find(other); known != inWork {
				at = max(at, known+1)
			}
		}
		column[i] = at
		return at
	}
	var columns [][]int
	slices.Sort(group)
	for _, i := range group {
		for at := find(i); len(columns) <= at; {
			columns = append(columns, nil)
		}
		columns[column[i]] = append(columns[column[i]], i)
	}
	// Boxes go beside those they are joined with, which leaves fewer lines that cross.
	order := map[int]float32{}
	number := func(boxes []int) {
		for at, i := range boxes {
			order[i] = float32(at) - float32(len(boxes))/2
		}
	}
	for _, boxes := range columns {
		number(boxes)
	}
	for round := range 8 {
		for step := range columns {
			at, beside := step, before
			if round%2 == 1 {
				at, beside = len(columns)-1-step, next
			}
			mean := map[int]float32{}
			for _, i := range columns[at] {
				mean[i] = order[i]
				if len(beside[i]) > 0 {
					sum := float32(0)
					for _, other := range beside[i] {
						sum += order[other]
					}
					mean[i] = sum / float32(len(beside[i]))
				}
			}
			slices.SortStableFunc(columns[at], func(a, b int) int { return cmp.Compare(mean[a], mean[b]) })
			number(columns[at])
		}
	}
	tallest := float32(0)
	heights := make([]float32, len(columns))
	for at, boxes := range columns {
		for _, i := range boxes {
			heights[at] += sizes[i].Height + gaps.Down
		}
		heights[at] -= gaps.Down
		tallest = max(tallest, heights[at])
	}
	x := gaps.Margin
	for at, boxes := range columns {
		y, width := top+(tallest-heights[at])/2, float32(0)
		for _, i := range boxes {
			places[i] = gfx.Point{X: x, Y: y}
			y, width = y+sizes[i].Height+gaps.Down, max(width, sizes[i].Width)
		}
		x += width + gaps.Across
	}
	return top + tallest
}
