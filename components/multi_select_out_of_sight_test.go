package components

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

// A multi-select's popup hangs off its field and closes when the field is
// scrolled out of sight, as a press outside closes it, rather than staying
// pinned over content that is not its field.
func TestMultiSelectPopupFollowsItsFieldAndClosesOutOfSight(t *testing.T) {
	var tree gfx.Tree
	f := tree.Feature("multi-select-sight")
	o := MultiSelectOptions{
		InputID: tree.ID(f, "input"), TriggerID: tree.ID(f, "trigger"), DismissID: tree.ID(f, "dismiss"), Scope: tree.ID(f, "scope"),
		OptionIDs: tree.Sub(f, tree.Name("option")), RemoveIDs: tree.Sub(f, tree.Name("remove")),
		Label: "Tags", Placeholder: "Select tags", Viewport: gfx.Rect{X: 0, Y: 60, Width: 480, Height: 420}, Layer: 4,
	}
	s := multiSelectFixture()
	s.SetValues([]string{"开发"})
	paint := func(clip, field gfx.Rect) (MultiSelectLayout, []gfx.Hit) {
		var canvas gfx.Canvas
		canvas.Clip(clip)
		layout := PaintMultiSelect(&canvas, gfx.LightTheme(), field, s, o)
		canvas.Unclip()
		return layout, canvas.Hits()
	}
	// optionHits counts the rows of the open list and whether its dismiss backdrop is painted.
	optionHits := func(hits []gfx.Hit) (rows int, backdrop bool) {
		for _, hit := range hits {
			switch {
			case hit.Backdrop:
				backdrop = true
			case hit.Role == gfx.RoleOption && !hit.IsLabel:
				rows++
			}
		}
		return rows, backdrop
	}

	field := gfx.Rect{X: 20, Y: 300, Width: 260, Height: 32}
	clip := gfx.Rect{X: 0, Y: 60, Width: 480, Height: 420}
	s.Open = true
	layout, hits := paint(clip, field)
	if rows, backdrop := optionHits(hits); rows != len(s.Choices()) || !backdrop || layout.Popup.Height <= 0 {
		t.Fatalf("an open field inside its clip shows %d rows (want %d) and backdrop %v, popup %v", rows, len(s.Choices()), backdrop, layout.Popup)
	}

	// Partly under the clip's top edge: the list stays open and moves with the field.
	s.Open = true
	layout, hits = paint(gfx.Rect{X: 0, Y: field.Y + field.Height - 4, Width: 480, Height: 420}, field)
	if rows, backdrop := optionHits(hits); !s.Open || rows != len(s.Choices()) || !backdrop {
		t.Fatalf("half hidden, open=%v rows=%d backdrop=%v, want the open list", s.Open, rows, backdrop)
	}
	if want := field.Y + field.Height + 6; layout.Popup.Y != want {
		t.Fatalf("half hidden, the list at Y=%v, want %v under its field", layout.Popup.Y, want)
	}

	// Whole field above the clip: the list closes and nothing of it is painted.
	s.Open = true
	layout, hits = paint(gfx.Rect{X: 0, Y: field.Y + field.Height + 1, Width: 480, Height: 420}, field)
	if rows, backdrop := optionHits(hits); rows != 0 || backdrop || s.Open || layout.Popup.Height != 0 || layout.Popup.Width != 0 {
		t.Fatalf("out of sight, open=%v rows=%d backdrop=%v popup=%v, want closed", s.Open, rows, backdrop, layout.Popup)
	}
	if got := s.Values(); len(got) != 1 || got[0] != "开发" {
		t.Fatalf("the list changed the values on its way out: %v", got)
	}

	// The viewport hides it as well, even when the clip still shows it.
	s.Open = true
	layout, hits = paint(gfx.Rect{X: 0, Y: 0, Width: 480, Height: 600}, gfx.Rect{X: 20, Y: 500, Width: 260, Height: 32})
	if rows, backdrop := optionHits(hits); rows != 0 || backdrop || s.Open || layout.Popup != (gfx.Rect{}) {
		t.Fatalf("below the viewport, open=%v rows=%d backdrop=%v popup=%v, want closed", s.Open, rows, backdrop, layout.Popup)
	}
}

func BenchmarkMultiSelectPaintOutOfSight(b *testing.B) {
	var tree gfx.Tree
	f := tree.Feature("multi-select-out-of-sight-bench")
	o := MultiSelectOptions{
		InputID: tree.ID(f, "input"), TriggerID: tree.ID(f, "trigger"), DismissID: tree.ID(f, "dismiss"), Scope: tree.ID(f, "scope"),
		OptionIDs: tree.Sub(f, tree.Name("option")), RemoveIDs: tree.Sub(f, tree.Name("remove")),
		Label: "Tags", Viewport: gfx.Rect{Width: 800, Height: 600}, Layer: 4,
	}
	clip := gfx.Rect{X: 10, Y: 10, Width: 500, Height: 100}
	field := gfx.Rect{X: 20, Y: 140, Width: 320, Height: 32}
	s := multiSelectFixture()
	s.Open = true
	var canvas gfx.Canvas
	paint := func() {
		s.Open = true
		canvas.Reset()
		canvas.Clip(clip)
		PaintMultiSelect(&canvas, gfx.LightTheme(), field, s, o)
		canvas.Unclip()
	}
	paint()
	b.ReportAllocs()
	for b.Loop() {
		paint()
	}
}
