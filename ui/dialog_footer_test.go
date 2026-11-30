package ui_test

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestDialogFooterArrowsKeepIndividualTabStops(t *testing.T) {
	var presses int
	d := openPage(t, func(c ui.C) {
		dialog := ui.Dialog(c, ui.DialogSpec{Title: "Review", Scope: gfx.Item(900), NoClose: true})
		dialog.Body(func() { ui.Button(c, "Details") })
		dialog.Footer(func() {
			ui.Button(c, "Cancel")
			ui.Button(c, "Unavailable").Disabled(true)
			if ui.Button(c, "Accept").Clicked() {
				presses++
			}
		})
	})
	for _, step := range []struct {
		key  gfx.Key
		mods gfx.Modifiers
		want string
	}{
		{gfx.KeyRight, 0, "Details"},
		{gfx.KeyTab, 0, "Cancel"},
		{gfx.KeyTab, 0, "Accept"},
		{gfx.KeyTab, gfx.ModifierShift, "Cancel"},
		{gfx.KeyLeft, 0, "Accept"},
		{gfx.KeyRight, 0, "Cancel"},
		{gfx.KeyEnd, 0, "Accept"},
		{gfx.KeyHome, 0, "Cancel"},
		{gfx.KeyRight, gfx.ModifierControl, "Cancel"},
		{gfx.KeyRight, 0, "Accept"},
	} {
		if err := d.driver.Key(step.key, step.mods); err != nil {
			t.Fatal(err)
		}
		if got := d.Focused(); got != step.want {
			t.Fatalf("after key %v modifiers %v: focused %q, want %q", step.key, step.mods, got, step.want)
		}
	}
	if presses != 0 {
		t.Fatalf("moving focus activated Accept %d times", presses)
	}
	d.key(gfx.KeyEnter)
	if presses != 1 {
		t.Fatalf("Enter activated Accept %d times", presses)
	}
}
