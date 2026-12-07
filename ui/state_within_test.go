package ui_test

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// A row's StateWithin takes in what the row holds: the pointer on a button in it,
// or on the row's own blank area, is on the row, and so is the keyboard on the
// button, where the row's State has only its own hover. A row beside it is not
// on.
func TestStateWithinTakesInWhatTheElementHolds(t *testing.T) {
	var own, within [2]gfx.State
	d := openPage(t, func(c ui.C) {
		ui.Column(c).Pad(16).Gap(8).Children(func() {
			for i := range 2 {
				row := ui.Row(c.KeyInt(i)).Width(300).Height(40).PadX(8).Items(ui.Center).
					HitWith(ui.ID(c), "", gfx.HitOptions{Presentational: true})
				row.Children(func() {
					ui.Spacer(c)
					ui.Button(c.KeyInt(i), []string{"Edit first", "Edit second"}[i])
				})
				own[i], within[i] = row.State(), row.StateWithin()
			}
		})
	})
	button := d.hit("Edit first").Bounds
	if err := d.driver.Move(center(button)); err != nil {
		t.Fatal(err)
	}
	d.repaint()
	if own[0].Hovered || !within[0].Hovered || within[1].Hovered {
		t.Errorf("pointer on the first row's button: own %+v, within %+v, second row within %+v", own[0], within[0], within[1])
	}
	if err := d.driver.Move(button.X-100, button.Y+button.Height/2); err != nil {
		t.Fatal(err)
	}
	d.repaint()
	if !own[0].Hovered || !within[0].Hovered || within[1].Hovered {
		t.Errorf("pointer on the first row's blank area: own %+v, within %+v, second row within %+v", own[0], within[0], within[1])
	}
	if err := d.driver.Move(400, 400); err != nil {
		t.Fatal(err)
	}
	d.key(gfx.KeyTab)
	d.repaint()
	if d.Focused() != "Edit first" {
		t.Fatalf("Tab focused %q", d.Focused())
	}
	if own[0].Focused || within[0].Hovered || !within[0].Focused || within[1].Focused {
		t.Errorf("keyboard on the first row's button: own %+v, within %+v, second row within %+v", own[0], within[0], within[1])
	}
}

// A popup declared inside a row, such as a popover left open while the pointer
// moves on, does not end the row:
// the pointer on a button declared after it is still on the row.
func TestStateWithinTakesInWhatFollowsAPopupDeclaredInside(t *testing.T) {
	var within gfx.State
	open := true
	d := openPage(t, func(c ui.C) {
		ui.Column(c).Pad(16).Children(func() {
			row := ui.Row(c).Width(400).Height(40).Gap(8).Items(ui.Center)
			row.Children(func() {
				anchor := ui.Button(c, "Open")
				ui.Popover(c, anchor, &open, ui.PopoverSpec{NoDismiss: true}, func() {
					ui.Text(c, "Inside the popover")
				})
				ui.Button(c, "After")
			})
			within = row.StateWithin()
		})
	})
	if err := d.driver.Move(center(d.hit("After").Bounds)); err != nil {
		t.Fatal(err)
	}
	d.repaint()
	if !within.Hovered {
		t.Errorf("pointer on the button declared after the popover: row within %+v", within)
	}
}
