package ui_test

import (
	"testing"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// HitExact gives a Checkbox or Switch the slot it was declared in as its
// pointer target, instead of the enlarged desktop target around its painted
// square or track.
func TestHitExactUsesTheSlot(t *testing.T) {
	var checked bool
	var checkbox, switchBox ui.Box
	d := openPage(t, func() {
		ui.Row().Gap(8).Children(func() {
			checkbox = ui.Checkbox(&checked, "Select").HitExact().Size(22, 24)
			switchBox = ui.Switch(&checked, "Enabled").HitExact().Size(52, 32)
		})
	})
	if got, want := d.hit("Select").Bounds, checkbox.Rect(); got != want {
		t.Fatalf("checkbox hit %v, slot %v", got, want)
	}
	if got, want := d.hit("Enabled").Bounds, switchBox.Rect(); got != want {
		t.Fatalf("switch hit %v, slot %v", got, want)
	}
}

// HitWith gives a styled Switch the pointer cursor it asks for while its track
// remains the target.
func TestSwitchHitWithSetsItsCursor(t *testing.T) {
	var checked bool
	width, height := components.SwitchExtent(pageTheme, false)
	d := openPage(t, func() {
		ui.Row().Gap(8).Children(func() {
			ui.Switch(&checked, "").Label("Enabled").Size(width, height).
				HitWith(gfx.Item(2), "Enabled", gfx.HitOptions{Role: gfx.RoleSwitch, Cursor: gfx.PointerCursorHand}).
				HitExact()
		})
	})
	switchHit := d.hit("Enabled")
	if switchHit.Cursor != gfx.PointerCursorHand {
		t.Fatalf("switch cursor = %v, want the hand pointer", switchHit.Cursor)
	}
	if switchHit.Bounds.Width != width || switchHit.Bounds.Height != height {
		t.Fatalf("switch hit is %vx%v, want the track's %vx%v", switchHit.Bounds.Width, switchHit.Bounds.Height, width, height)
	}
}
