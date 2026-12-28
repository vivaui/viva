package app

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/input"
)

// Include both the target and the disabled control used for hover hints.
func BenchmarkWindowHover10KMiss(b *testing.B) {
	var p painter
	regions := make([]input.Region, 10000)
	for i := range regions {
		regions[i] = input.Region{Target: gfx.Item(i + 1), Bounds: input.Rect{X: float32(i), Width: 1, Height: 1}}
	}
	p.focus.Router().SetRegions(regions)
	p.pointerAt.Y = 2
	b.ReportAllocs()
	for b.Loop() {
		p.updateHover(true, false)
	}
}
