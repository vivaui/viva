package components

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

func hierarchySightFixture() (HierarchyMenuState, HierarchyMenuOptions, *bool) {
	var tree gfx.Tree
	f := tree.Feature("hierarchy-sight")
	open := true
	o := HierarchyMenuOptions{
		OptionIDs: tree.Sub(f, tree.Name("rows")), ScrollID: tree.ID(f, "scroll"),
		Scope: tree.ID(f, "scope"), Layer: 4, Label: "Groups",
		Viewport: gfx.Rect{X: 0, Y: 60, Width: 480, Height: 420}, Overlay: true,
		DismissID: tree.ID(f, "dismiss"), Open: &open,
	}
	values := []string{"Work", "Work/Alpha", "Home"}
	var m HierarchyMenuState
	m.Build("/", "", nil, len(values), func(i int) HierarchyMenuItem { return HierarchyMenuItem{Value: values[i]} })
	return m, o, &open
}

// A hierarchy menu hangs off its anchor: it follows the anchor while any of it
// is in view, and closes through the caller's Open state once the anchor is
// scrolled wholly out of sight. A nil Open leaves the menu painted as before.
func TestHierarchyMenuFollowsItsAnchorAndClosesOutOfSight(t *testing.T) {
	m, o, open := hierarchySightFixture()
	paint := func(anchor gfx.Rect) (gfx.Rect, []gfx.Hit) {
		var canvas gfx.Canvas
		popup := PaintHierarchyMenu(&canvas, gfx.LightTheme(), anchor, &m, o)
		return popup, canvas.Hits()
	}
	rows := func(hits []gfx.Hit) (count int, backdrop bool) {
		for _, hit := range hits {
			switch {
			case hit.Backdrop:
				backdrop = true
			case hit.Role == gfx.RoleOption && !hit.IsLabel:
				count++
			}
		}
		return count, backdrop
	}
	anchor := gfx.Rect{X: 20, Y: 120, Width: 160, Height: 26}
	popup, hits := paint(anchor)
	if count, backdrop := rows(hits); count == 0 || !backdrop || popup.Height <= 0 || !*open {
		t.Fatalf("an anchor in view: open=%v rows=%d backdrop=%v popup=%v", *open, count, backdrop, popup)
	}
	// Half above the viewport's top edge: still in sight, so the menu stays open.
	anchor = gfx.Rect{X: 20, Y: 50, Width: 160, Height: 26}
	if _, hits := paint(anchor); !*open {
		t.Fatal("an anchor half in view closed the menu")
	} else if count, _ := rows(hits); count == 0 {
		t.Fatal("an anchor half in view painted no rows")
	}
	// Whole anchor above the viewport: the menu closes and paints none of it.
	anchor = gfx.Rect{X: 20, Y: 20, Width: 160, Height: 26}
	popup, hits = paint(anchor)
	if *open {
		t.Fatal("an anchor out of sight left the menu open")
	}
	if count, backdrop := rows(hits); count != 0 || backdrop || popup != (gfx.Rect{}) {
		t.Fatalf("an anchor out of sight painted open=%v rows=%d backdrop=%v popup=%v", *open, count, backdrop, popup)
	}

	// A nil Open is the caller's own business: the painter does not close it.
	m2, o2, _ := hierarchySightFixture()
	o2.Open = nil
	var canvas gfx.Canvas
	if popup := PaintHierarchyMenu(&canvas, gfx.LightTheme(), anchor, &m2, o2); popup.Height <= 0 {
		t.Fatal("a menu with nil Open did not paint its anchor out of sight")
	}
}

func BenchmarkHierarchyMenuPaintOutOfSight(b *testing.B) {
	m, o, open := hierarchySightFixture()
	var canvas gfx.Canvas
	canvas.SetMeasurer(func(value string, size, weight float32) float32 { return float32(len(value)) * size / 2 })
	anchor := gfx.Rect{X: 20, Y: 20, Width: 160, Height: 26}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		*open = true
		PaintHierarchyMenu(&canvas, gfx.LightTheme(), anchor, &m, o)
	}
}
