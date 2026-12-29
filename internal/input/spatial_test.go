package input

import (
	"sync"
	"testing"

	"github.com/vivaui/viva/gfx"
)

func spatialGrid() []Region {
	regions := make([]Region, 10000)
	for i := range regions {
		regions[i] = Region{Target: gfx.Item(i + 1), Bounds: Rect{X: float32(i%100) * 10, Y: float32(i/100) * 10, Width: 8, Height: 8}}
	}
	return regions
}

func BenchmarkSpatialGrid(b *testing.B) {
	for _, kind := range []string{"Hit", "Gap", "RebuildAndHit", "Front"} {
		b.Run(kind, func(b *testing.B) {
			regions := spatialGrid()
			var r Router
			r.SetRegions(regions)
			b.ReportAllocs()
			for n := 0; b.Loop(); n++ {
				i := n % len(regions)
				x, y := regions[i].Bounds.X, regions[i].Bounds.Y
				switch kind {
				case "Gap":
					x += 9
				case "RebuildAndHit":
					r.SetRegions(regions)
				case "Front":
					x, y = 990, 990
				}
				if _, ok := r.HitTest(x, y); ok != (kind != "Gap") {
					b.Fatal(i)
				}
			}
		})
	}
}

func TestIndexedRegionsMatchLinearRouting(t *testing.T) {
	regions := spatialGrid()[:1027]
	scope := gfx.Item(80000)
	box := Rect{X: 2.75, Y: 1.25, Width: 10, Height: 6.5}
	regions[3] = Region{Target: gfx.Item(4), Bounds: box, Scope: scope}
	regions[512] = Region{Target: gfx.Item(513), Bounds: box, Scope: scope, Disabled: true, SecondaryWhenDisabled: true}
	regions[1001] = Region{Target: gfx.Item(1002), Bounds: box, Scope: scope, Label: true}
	regions[1026] = Region{Blocks: true, BlockSurface: true, Bounds: Rect{X: 3, Y: 4, Width: 2, Height: 2}}
	var indexed Router
	for pass := range 3 {
		indexed.SetRegions(regions)
		if pass == 1 {
			indexed.SetActiveScope(scope, gfx.ID{})
		}
		for range 8 {
			indexed.PointerAt(-1, -1, false)
		}
		if len(indexed.blocks) == 0 {
			t.Fatal("no index built")
		}
		for n := 0; n < 4000; n++ {
			x, y := float32(n%100)*0.25, float32(n/100)*0.25
			// A fresh router has no index, so each query is a full reverse scan.
			linear := Router{regions: regions, activeScope: indexed.activeScope}
			if got, want := indexed.PointerAt(x, y, n%2 == 0), linear.PointerAt(x, y, n%2 == 0); got != want {
				t.Fatalf("pointer at %g,%g: got %+v want %+v", x, y, got, want)
			}
			got, ok := indexed.HitTestRegion(x, y)
			want, found := linear.HitTestRegion(x, y)
			if got != want || ok != found {
				t.Fatalf("hit at %g,%g: got %+v want %+v", x, y, got, want)
			}
		}
		regions[1001].Bounds.X += 1000
	}
	indexed.SetRegions(nil)
	if _, ok := indexed.HitTest(3, 4); ok {
		t.Fatal("hit survived an empty layout")
	}
}

func TestConcurrentRegionIndexReaders(t *testing.T) {
	var r Router
	r.SetRegions(spatialGrid())
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Go(func() {
			for n := range 200 {
				x := float32((i+n)%100) * 10
				if hit := r.PointerAt(x, 0, false); hit.Target != gfx.Item((i+n)%100+1) {
					t.Errorf("wrong hit at %g", x)
					return
				}
			}
		})
	}
	wg.Wait()
}

func TestIndexedPressAcrossGroups(t *testing.T) {
	var r Router
	regions := make([]Region, 1025)
	b := Rect{X: 1, Y: 1, Width: 8, Height: 8}
	regions[2] = Region{Bounds: b, MovesWindow: true}
	regions[650] = Region{Bounds: b, Target: gfx.Item(1), Backdrop: true}
	r.SetRegions(regions)
	for range 10 {
		if got := r.PressAt(2, 2); got != PressMoveOnDrag {
			t.Fatalf("backdrop lost across groups: %v", got)
		}
	}
	regions[300] = Region{Bounds: b, Target: gfx.Item(2), TakesEdge: true}
	r.SetRegions(regions)
	for range 10 {
		if !r.TakesEdgeAt(2, 2) || r.PressAt(2, 2) != PressControl {
			t.Fatal("edge and press did not reach the same control")
		}
	}
}
