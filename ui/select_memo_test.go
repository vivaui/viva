package ui_test

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// A Select in a Memo takes its keys as one declared in every paint does: the
// Memo declares its part again while the trigger or an option has the focus,
// and the page's route gives the keys to the Select.
func TestMemoSelectTakesItsKeys(t *testing.T) {
	size := ""
	d := openPage(t, func() {
		ui.Column().Pad(16).Children(func() {
			ui.Memo(func() {
				ui.Select(&size, []string{"S", "M", "L"}, nil).Placeholder("Size")
			})
		})
	})
	d.key(gfx.KeyTab)
	if got := d.Focused(); got != "Size" {
		t.Fatalf("Tab focused %q, want the select's trigger", got)
	}
	d.key(gfx.KeyEnter)
	if got := d.Focused(); got != "S" {
		t.Fatalf("Enter opened the list on %q, want the first option", got)
	}
	d.key(gfx.KeyDown)
	d.key(gfx.KeyEnter)
	if size != "M" || d.has("S") {
		t.Fatalf("a select in a Memo chose %q and left its list %v", size, d.has("S"))
	}
	if got := d.Focused(); got != "Size" {
		t.Fatalf("the focus went to %q, want the trigger", got)
	}
}
