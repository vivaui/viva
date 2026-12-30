package base

import (
	"math"
	"testing"

	"github.com/vivaui/viva/gfx"
)

func TestOptionReplayTracksProportionalFace(t *testing.T) {
	p, c := identityPage()
	defer p.Close()
	var state ListState
	for _, face := range []gfx.FontFace{0, 0, 1, 2, 0} {
		paintIdentities(p, c, func() {
			List(&state, 20, func(r ListRow) { Text("same width").FontFace(face).Height(27) }).Fill()
		})
		if len(c.Texts()) == 0 {
			t.Fatal("no visible rows")
		}
		for _, text := range c.Texts() {
			if text.Style.Face != face {
				t.Fatalf("row reused face %d, want %d", text.Style.Face, face)
			}
		}
	}
}

// Keep the old row-by-row visibility rule as the reference, including the
// extra row at an exact edge and the minimum overscan on a tiny viewport.
func TestVisibleEndMatchesMeasuredEdges(t *testing.T) {
	var s ListState
	for _, n := range []int{0, 1, 2, 4, 256, 7, 4097} {
		s.resize(n)
		for i := 0; i < n; i++ {
			if i%5 != 0 {
				s.measured(i, float32(1+i%37)*0.17)
			}
		}
		for _, first := range []int{0, n / 2, max(n-5, 0)} {
			for _, last := range []int{first, min(n, first+1), min(n, first+29), n} {
				y := s.top(last)
				for _, bottom := range []float32{math.Nextafter32(y, -1), y, math.Nextafter32(y, math.MaxFloat32), y + 100} {
					want := first
					for want < n {
						want++
						if s.top(want) >= bottom && want-first > listOverscan && want > s.rowAt(bottom)+listOverscan {
							break
						}
					}
					if got := s.visibleEnd(first, bottom); got != want {
						t.Fatalf("n=%d first=%d bottom=%g got %d want %d", n, first, bottom, got, want)
					}
				}
			}
		}
	}
}
