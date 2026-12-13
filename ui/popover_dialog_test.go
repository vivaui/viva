package ui_test

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// A Popover opened from inside a Dialog takes the presses aimed at its panel: the
// panel lies outside the dialog's focus trap, so it traps the pointer and the keys
// itself while it is open. The dialog's own controls behind it must not take a
// press meant for the panel.
func TestAPopoverInsideADialogTakesItsOwnPresses(t *testing.T) {
	open, picker := true, false
	pressed := ""
	d := openPage(t, func() {
		if !open {
			return
		}
		dialog := ui.Dialog(ui.DialogSpec{Title: "Add", Scope: gfx.Item(900), DismissID: gfx.Item(901), CloseID: gfx.Item(902)})
		dialog.Body(func() {
			var anchor ui.Box
			ui.Row().Gap(16).Items(ui.Center).Children(func() {
				anchor = ui.Button("Anchor")
				if anchor.Clicked() {
					picker = !picker
				}
				// Beside the panel, not under it: a press here is outside the panel.
				if ui.Button("Behind").Clicked() {
					pressed = "behind"
				}
			})
			if picker {
				showing := true
				ui.Popover(anchor, &showing, ui.PopoverSpec{
					Scope: gfx.Item(910), DismissID: gfx.Item(911), ConsumeOutsidePress: true, KeepOpenOnAnchor: true,
				}, func() {
					if ui.Button("Inside").Clicked() {
						pressed = "inside"
					}
				})
				if !showing {
					picker = false
				}
			}
		})
		if dialog.Dismissed() {
			open = false
		}
	})
	d.click("Anchor")
	if !picker {
		t.Fatal("the panel did not open")
	}
	// The panel's own control takes its press...
	d.click("Inside")
	if pressed != "inside" {
		t.Fatalf("the panel's button reported %q", pressed)
	}
	pressed = ""
	// ...and the dialog's control under the panel does not: the press dismisses the
	// panel instead of reaching it.
	d.click("Behind")
	if pressed != "" || picker {
		t.Fatalf("a press aimed at the panel reached the dialog: pressed %q, open %v", pressed, picker)
	}
	d.click("Behind")
	if pressed != "behind" {
		t.Fatalf("the dialog's button does not work after the panel closed: %q", pressed)
	}
}
