package components

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

func overlaps(a, b gfx.Rect) bool {
	return a.X < b.Right() && b.X < a.Right() && a.Y < b.Bottom() && b.Y < a.Bottom()
}

// checkDock asserts the invariants of any dock result: everything lies inside
// the bounds, no two areas overlap, and a docked panel's divider touches it.
func checkDock(t *testing.T, bounds gfx.Rect, min gfx.Size, panels []DockPanel, out []DockPlacement, content gfx.Rect) {
	t.Helper()
	inside := func(r gfx.Rect) bool {
		return r.X >= bounds.X && r.Y >= bounds.Y && r.Right() <= bounds.Right()+0.001 && r.Bottom() <= bounds.Bottom()+0.001
	}
	rects := []gfx.Rect{content}
	for i, p := range out {
		if !p.Docked {
			if p.Panel != (gfx.Rect{}) {
				t.Fatalf("panel %d is not docked but has an area %+v", i, p.Panel)
			}
			continue
		}
		rects = append(rects, p.Panel, p.Divider)
		if !inside(p.Panel) || !inside(p.Divider) {
			t.Fatalf("panel %d leaves the bounds: %+v", i, p)
		}
	}
	for i := range rects {
		if rects[i].Width <= 0 || rects[i].Height <= 0 {
			continue
		}
		for j := i + 1; j < len(rects); j++ {
			if rects[j].Width > 0 && rects[j].Height > 0 && overlaps(rects[i], rects[j]) {
				t.Fatalf("areas %+v and %+v overlap", rects[i], rects[j])
			}
		}
	}
	if len(panels) > 0 && (content.Width < min.Width-0.001 || content.Height < min.Height-0.001) && bounds.Width >= min.Width && bounds.Height >= min.Height {
		t.Fatalf("content %+v is smaller than %+v", content, min)
	}
}

func TestDockPlacesPanelsFromTheirEdgesInward(t *testing.T) {
	bounds := gfx.Rect{X: 40, Y: 30, Width: 1000, Height: 600}
	panels := []DockPanel{
		{Edge: DockLeft, Extent: 200},
		{Edge: DockRight, Extent: 300},
		{Edge: DockRight, Extent: 100},
		{Edge: DockBottom, Extent: 150, Span: 100},
	}
	out := make([]DockPlacement, len(panels))
	content := Dock(bounds, gfx.Size{Width: 200, Height: 100}, 1, panels, out)
	checkDock(t, bounds, gfx.Size{Width: 200, Height: 100}, panels, out, content)
	if out[0].Panel.X != bounds.X || out[1].Panel.Right() != bounds.Right() {
		t.Fatalf("outermost panels are not at their edges: %+v %+v", out[0].Panel, out[1].Panel)
	}
	if out[2].Panel.Right() != out[1].Divider.X {
		t.Fatalf("second right panel does not abut the first's divider: %+v %+v", out[2].Panel, out[1].Divider)
	}
	bottom := out[3].Panel
	if bottom.X != content.X || bottom.Width != content.Width || bottom.Bottom() != bounds.Bottom() || content.Bottom() != out[3].Divider.Y {
		t.Fatalf("bottom band is not under the content column: band %+v content %+v", bottom, content)
	}
	if out[0].Panel.Height != bounds.Height {
		t.Fatalf("left panel is not full height: %+v", out[0].Panel)
	}
}

func TestDockShrinksThenDropsByRank(t *testing.T) {
	bounds := gfx.Rect{Width: 900, Height: 500}
	min := gfx.Size{Width: 400, Height: 100}
	panels := []DockPanel{
		{Edge: DockRight, Extent: 300, Min: 150, Rank: 1},
		{Edge: DockLeft, Extent: 250, Rank: 0},
	}
	out := make([]DockPlacement, len(panels))
	content := Dock(bounds, min, 1, panels, out)
	checkDock(t, bounds, min, panels, out, content)
	if !out[1].Docked || out[1].Panel.Width != 250 {
		t.Fatalf("the lower rank is fitted first at its extent: %+v", out[1])
	}
	if !out[0].Docked || out[0].Panel.Width >= 300 || out[0].Panel.Width < 150 {
		t.Fatalf("the other shrinks between its minimum and its extent: %+v", out[0])
	}
	bounds.Width = 800
	content = Dock(bounds, min, 1, panels, out)
	checkDock(t, bounds, min, panels, out, content)
	if out[0].Docked || !out[1].Docked {
		t.Fatalf("in a narrower window the higher rank stays: %+v %+v", out[0], out[1])
	}
}

func TestDockKeepAsksForMoreContentThanTheMinimum(t *testing.T) {
	bounds := gfx.Rect{Width: 800, Height: 500}
	panels := []DockPanel{
		{Edge: DockRight, Extent: 300, Keep: 600},
		{Edge: DockLeft, Extent: 300, Rank: 1},
	}
	out := make([]DockPlacement, len(panels))
	content := Dock(bounds, gfx.Size{Width: 200, Height: 100}, 1, panels, out)
	checkDock(t, bounds, gfx.Size{Width: 200, Height: 100}, panels, out, content)
	if out[0].Docked {
		t.Fatalf("a panel that wants 600 kept does not dock in 800 with 300: %+v", out[0])
	}
	if !out[1].Docked {
		t.Fatalf("a panel with the ordinary minimum still docks: %+v", out[1])
	}
}

func TestDockBottomPanelsShareTheBandAndNeedTheirSpan(t *testing.T) {
	bounds := gfx.Rect{Width: 900, Height: 600}
	panels := []DockPanel{
		{Edge: DockBottom, Extent: 200, Span: 300},
		{Edge: DockBottom, Extent: 120, Span: 300},
		{Edge: DockBottom, Extent: 160, Span: 300, Rank: 1},
	}
	out := make([]DockPlacement, len(panels))
	content := Dock(bounds, gfx.Size{Width: 100, Height: 100}, 1, panels, out)
	checkDock(t, bounds, gfx.Size{Width: 100, Height: 100}, panels, out, content)
	if out[0].Panel.Height != 200 || out[1].Panel.Height != 200 {
		t.Fatalf("panels in the band take the tallest height: %+v %+v", out[0].Panel, out[1].Panel)
	}
	if out[2].Docked {
		t.Fatalf("a third panel needs 900 across with its gaps and does not fit 900 minus them: %+v", out[2])
	}
	if out[0].Panel.Right() >= out[1].Panel.X {
		t.Fatalf("neighbours in the band need the gap between them: %+v %+v", out[0].Panel, out[1].Panel)
	}
}

func TestDockNothingToDockLeavesAllBounds(t *testing.T) {
	bounds := gfx.Rect{X: 3, Y: 4, Width: 500, Height: 300}
	if got := Dock(bounds, gfx.Size{Width: 100, Height: 100}, 1, nil, nil); got != bounds {
		t.Fatalf("content = %+v, want %+v", got, bounds)
	}
}

func TestDockDropNearestEdge(t *testing.T) {
	bounds := gfx.Rect{X: 100, Y: 50, Width: 800, Height: 600}
	for _, test := range []struct {
		at   gfx.Point
		edge DockEdge
		ok   bool
	}{
		{gfx.Point{X: 110, Y: 300}, DockLeft, true},
		{gfx.Point{X: 890, Y: 300}, DockRight, true},
		{gfx.Point{X: 500, Y: 640}, DockBottom, true},
		{gfx.Point{X: 500, Y: 300}, DockLeft, false},
		{gfx.Point{X: 110, Y: 645}, DockBottom, true}, // 10 from the left, 5 from the bottom
		{gfx.Point{X: 50, Y: 300}, DockLeft, false},
	} {
		edge, ok := DockDropAt(bounds, test.at, 40)
		if ok != test.ok || (ok && edge != test.edge) {
			t.Fatalf("DockDropAt(%+v) = %v, %v", test.at, edge, ok)
		}
	}
	if edge, _ := DockDropAt(bounds, gfx.Point{X: 110, Y: 645}, 40); edge != DockBottom {
		t.Fatalf("a corner takes the nearer edge, got %v", edge)
	}
}

func TestDockPreviewMatchesTheDockedPanel(t *testing.T) {
	bounds := gfx.Rect{X: 10, Y: 20, Width: 800, Height: 500}
	for _, edge := range []DockEdge{DockLeft, DockRight, DockBottom} {
		panels := []DockPanel{{Edge: edge, Extent: 180, Span: 100}}
		out := make([]DockPlacement, 1)
		Dock(bounds, gfx.Size{Width: 100, Height: 100}, 0, panels, out)
		if preview := DockPreview(bounds, edge, 180); preview != out[0].Panel {
			t.Fatalf("edge %d: preview %+v, docked %+v", edge, preview, out[0].Panel)
		}
	}
}

func TestDockAllocatesNothing(t *testing.T) {
	bounds := gfx.Rect{Width: 1200, Height: 800}
	panels := []DockPanel{{Edge: DockLeft, Extent: 200}, {Edge: DockRight, Extent: 300, Rank: 1}, {Edge: DockBottom, Extent: 150, Span: 200, Rank: 2}}
	out := make([]DockPlacement, len(panels))
	if allocs := testing.AllocsPerRun(100, func() { Dock(bounds, gfx.Size{Width: 300, Height: 200}, 1, panels, out) }); allocs != 0 {
		t.Fatalf("Dock allocates %v times", allocs)
	}
}

func BenchmarkDock(b *testing.B) {
	bounds := gfx.Rect{Width: 1200, Height: 800}
	panels := []DockPanel{
		{Edge: DockLeft, Extent: 240}, {Edge: DockRight, Extent: 360, Rank: 1}, {Edge: DockRight, Extent: 300, Rank: 2},
		{Edge: DockBottom, Extent: 200, Span: 240, Rank: 3}, {Edge: DockBottom, Extent: 180, Span: 240, Rank: 4},
	}
	out := make([]DockPlacement, len(panels))
	b.ReportAllocs()
	for b.Loop() {
		Dock(bounds, gfx.Size{Width: 300, Height: 200}, 1, panels, out)
	}
}
