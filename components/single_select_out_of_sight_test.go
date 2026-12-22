package components

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

func singleSelectSightFixture(t *testing.T) (SingleSelectOptions, *SingleSelectState) {
	t.Helper()
	var tree gfx.Tree
	f := tree.Feature("single-select-sight")
	o := SingleSelectOptions{
		InputID: tree.ID(f, "input"), TriggerID: tree.ID(f, "trigger"), DismissID: tree.ID(f, "dismiss"), Scope: tree.ID(f, "scope"),
		OptionIDs: tree.Sub(f, tree.Name("option")), Label: "Group", Viewport: gfx.Rect{X: 0, Y: 60, Width: 480, Height: 420}, Layer: 4,
	}
	return o, singleSelectFixture()
}

// A single select's list hangs off its field and closes when the field is
// scrolled out of sight, as a press outside closes it. The text typed in the
// field belongs to the caller's field, as it does for a press outside, so it
// stays for a form that commits it on save.
func TestSingleSelectListFollowsItsFieldAndClosesOutOfSight(t *testing.T) {
	for _, fieldOnly := range []bool{false, true} {
		name := "with list"
		if fieldOnly {
			name = "field only"
		}
		t.Run(name, func(t *testing.T) {
			o, s := singleSelectSightFixture(t)
			s.SetValue("dev")
			s.Open = true
			s.Query.Insert("custom group")
			if rows := len(s.Choices()); rows != 1 {
				t.Fatalf("the typed query lists %d rows, want its one create row", rows)
			}
			paint := func(clip, field gfx.Rect) (gfx.Rect, []gfx.Hit) {
				var canvas gfx.Canvas
				canvas.Clip(clip)
				var popup gfx.Rect
				if fieldOnly {
					PaintSingleSelectField(&canvas, gfx.LightTheme(), field, s, o)
				} else {
					popup = PaintSingleSelect(&canvas, gfx.LightTheme(), field, s, o).Popup
				}
				canvas.Unclip()
				return popup, canvas.Hits()
			}
			options := func(hits []gfx.Hit) (rows int, backdrop bool) {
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
			popup, hits := paint(clip, field)
			rows, backdrop := options(hits)
			if !s.Open || !backdrop {
				t.Fatalf("an open field inside its clip: open=%v backdrop=%v", s.Open, backdrop)
			}
			if fieldOnly {
				if rows != 0 || popup != (gfx.Rect{}) {
					t.Fatalf("the field alone painted %d rows and popup %v", rows, popup)
				}
			} else {
				if rows != 1 || popup.Height <= 0 {
					t.Fatalf("an open field inside its clip painted %d rows and popup %v", rows, popup)
				}
				// Partly under the clip's top edge: the list stays open and moves with the field.
				s.Open = true
				popup, hits = paint(gfx.Rect{X: 0, Y: field.Y + field.Height - 4, Width: 480, Height: 420}, field)
				if rows, backdrop := options(hits); !s.Open || rows != 1 || !backdrop {
					t.Fatalf("half hidden, open=%v rows=%d backdrop=%v, want the open list", s.Open, rows, backdrop)
				}
				if want := field.Y + field.Height + 6; popup.Y != want {
					t.Fatalf("half hidden, the list at Y=%v, want %v under its field", popup.Y, want)
				}
			}

			// Whole field above the clip: the list closes and nothing of it is painted.
			s.Open = true
			popup, hits = paint(gfx.Rect{X: 0, Y: field.Y + field.Height + 1, Width: 480, Height: 420}, field)
			if rows, backdrop := options(hits); rows != 0 || backdrop || s.Open || popup != (gfx.Rect{}) {
				t.Fatalf("out of sight, open=%v rows=%d backdrop=%v popup=%v, want closed", s.Open, rows, backdrop, popup)
			}
			if s.Query.String() != "custom group" {
				t.Fatalf("closing the list out of sight dropped the field's text: %q", s.Query.String())
			}
			if s.Value() != "dev" {
				t.Fatalf("closing the list out of sight changed the value: %q", s.Value())
			}

			// The viewport hides it as well, even when the clip still shows it.
			s.Open = true
			popup, hits = paint(gfx.Rect{X: 0, Y: 0, Width: 480, Height: 600}, gfx.Rect{X: 20, Y: 500, Width: 260, Height: 32})
			if rows, backdrop := options(hits); rows != 0 || backdrop || s.Open || popup != (gfx.Rect{}) {
				t.Fatalf("below the viewport, open=%v rows=%d backdrop=%v popup=%v, want closed", s.Open, rows, backdrop, popup)
			}
		})
	}
}

func BenchmarkSingleSelectAnchorInSight(b *testing.B) {
	var tree gfx.Tree
	f := tree.Feature("single-select-sight-bench")
	o := SingleSelectOptions{
		InputID: tree.ID(f, "input"), TriggerID: tree.ID(f, "trigger"), DismissID: tree.ID(f, "dismiss"), Scope: tree.ID(f, "scope"),
		OptionIDs: tree.Sub(f, tree.Name("option")), Label: "Group", Viewport: gfx.Rect{Width: 800, Height: 600}, Layer: 4,
	}
	clip := gfx.Rect{X: 10, Y: 10, Width: 500, Height: 100}
	for _, position := range []struct {
		name      string
		field     gfx.Rect
		staysOpen bool
	}{
		{name: "open-visible", field: gfx.Rect{X: 20, Y: 40, Width: 320, Height: 32}, staysOpen: true},
		{name: "open-scrolled-out", field: gfx.Rect{X: 20, Y: 140, Width: 320, Height: 32}},
	} {
		b.Run(position.name, func(b *testing.B) {
			s := singleSelectFixture()
			s.Open = true
			var canvas gfx.Canvas
			paint := func() {
				if !position.staysOpen {
					s.Open = true
				}
				canvas.Reset()
				canvas.Clip(clip)
				PaintSingleSelect(&canvas, gfx.LightTheme(), position.field, s, o)
				canvas.Unclip()
			}
			paint()
			b.ReportAllocs()
			for b.Loop() {
				paint()
			}
		})
	}
}
