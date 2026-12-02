package raster

import (
	"math/rand"
	"testing"

	"github.com/vivaui/viva/internal/render"
)

func covers(r *Region, x, y int) int {
	count := 0
	for _, box := range r.Rects() {
		if x >= box.Left && x < box.Right && y >= box.Top && y < box.Bottom {
			count++
		}
	}
	return count
}

// Two small changes far apart, a caret and a clock, repaint only their own pixels.
func TestRegionKeepsDistantChangesApart(t *testing.T) {
	caret := render.Scissor{Left: 300, Top: 500, Right: 302, Bottom: 518}
	clock := render.Scissor{Left: 1180, Top: 4, Right: 1270, Bottom: 22}
	var region Region
	region.Add(caret)
	region.Add(clock)
	region.Limit(render.Scissor{Right: 1280, Bottom: 800})
	if got, want := region.Area(), area(caret)+area(clock); got != want {
		t.Fatalf("region of a caret and a clock covers %d pixels (%+v), want %d", got, region.Rects(), want)
	}
}

// Whatever is added, every added pixel is covered exactly once and the region
// never holds more than RegionRects rectangles: a change beyond them merges
// instead of being dropped.
func TestRegionCoversEveryAddedPixelOnce(t *testing.T) {
	const width, height = 64, 48
	random := rand.New(rand.NewSource(3))
	for round := 0; round < 300; round++ {
		var region Region
		var added []render.Scissor
		for range 1 + random.Intn(12) {
			left, top := random.Intn(width), random.Intn(height)
			box := render.Scissor{Left: left, Top: top, Right: left + 1 + random.Intn(12), Bottom: top + 1 + random.Intn(12)}
			added = append(added, box)
			region.Add(box)
		}
		if len(region.Rects()) > RegionRects {
			t.Fatalf("round %d: %d rectangles, want at most %d", round, len(region.Rects()), RegionRects)
		}
		for y := 0; y < height+12; y++ {
			for x := 0; x < width+12; x++ {
				n := covers(&region, x, y)
				if n > 1 {
					t.Fatalf("round %d: pixel %d,%d is in %d rectangles of %+v", round, x, y, n, region.Rects())
				}
				for _, box := range added {
					if x >= box.Left && x < box.Right && y >= box.Top && y < box.Bottom && n == 0 {
						t.Fatalf("round %d: pixel %d,%d of %+v is not in %+v", round, x, y, box, region.Rects())
					}
				}
			}
		}
	}
}

// Damage that covers most of the canvas is drawn whole, as one rectangle; a
// small part stays as it is, clipped to the canvas.
func TestRegionLimitFallsBackToTheWholeCanvas(t *testing.T) {
	bounds := render.Scissor{Right: 100, Bottom: 100}
	var large Region
	large.Add(render.Scissor{Right: 100, Bottom: 40})
	large.Add(render.Scissor{Top: 70, Right: 100, Bottom: 100})
	large.Limit(bounds)
	if rects := large.Rects(); len(rects) != 1 || rects[0] != bounds {
		t.Fatalf("70%% of the canvas became %+v, want the whole canvas", rects)
	}
	var small Region
	small.Add(render.Scissor{Left: -10, Top: -10, Right: 10, Bottom: 10})
	small.Add(render.Scissor{Left: 90, Top: 90, Right: 120, Bottom: 120})
	small.Limit(bounds)
	if got := small.Area(); got != 200 {
		t.Fatalf("two corners clipped to the canvas cover %d pixels (%+v), want 200", got, small.Rects())
	}
}
