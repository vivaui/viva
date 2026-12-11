package ui_test

import (
	"reflect"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestMemoAlertRetainsOpenStateAndIndependentSharedBindings(t *testing.T) {
	open, runs := false, 0
	view := func() {
		ui.Memo(func() {
			runs++
			ui.Key("first")
			ui.AlertDialog(&open, ui.AlertDialogSpec{Title: "First alert", ActionLabel: "First action", CancelLabel: "First cancel"})
			ui.Key("second")
			ui.AlertDialog(&open, ui.AlertDialogSpec{Title: "Second alert", ActionLabel: "Second action", CancelLabel: "Second cancel"})
		})
	}
	mp := newMemoPage()
	for range 3 {
		mp.draw(view)
	}
	open = true
	mp.draw(view)
	want := mp.output()
	first := embeddedHitID(t, mp.Surface, "First action")
	second := embeddedHitID(t, mp.Surface, "Second action")
	if first.IsZero() || second.IsZero() || first == second {
		t.Fatal("shared open state collapsed two named alert identities")
	}
	for range 4 {
		mp.draw(view)
		if !reflect.DeepEqual(mp.output(), want) {
			t.Fatal("a cached caller changed its independent alert declarations")
		}
	}
	if runs != 1 {
		t.Fatal("opening retained alerts redeclared their caller")
	}
	open = false
	mp.draw(view)
	if runs != 1 {
		t.Fatal("closing retained alerts redeclared their caller")
	}
	for _, hit := range mp.Surface.Hits() {
		if hit.ID == first || hit.ID == second {
			t.Fatal("closed retained alerts kept their action hits")
		}
	}
	mp.page.Close()
}

func TestMemoAlertConfirmCancelAndEscapeParity(t *testing.T) {
	for _, check := range []bool{false, true} {
		t.Run(map[bool]string{false: "Retained", true: "Check"}[check], func(t *testing.T) {
			open, confirmed := false, 0
			d := openPageWith(t, ui.PageConfig{MemoCheck: check, View: func() {
				ui.Memo(func() {
					if ui.Button("Launch").Clicked() {
						open = true
					}
					if ui.AlertDialog(&open, ui.AlertDialogSpec{
						Title: "Confirm", Description: "This cannot be undone.",
						ActionLabel: "Confirm action", CancelLabel: "Cancel",
					}) {
						confirmed++
					}
				})
			}}, app.Config{})
			d.click("Launch")
			if !open || d.Focused() != "Cancel" {
				t.Fatal("a retained alert did not initially focus cancellation")
			}
			if err := d.driver.Click(1, 1); err != nil {
				t.Fatal(err)
			}
			if !open {
				t.Fatal("pressing the scrim dismissed a retained alert")
			}
			d.click("Confirm action")
			if open || confirmed != 1 {
				t.Fatal("a retained alert did not confirm exactly once")
			}
			d.click("Launch")
			d.key(gfx.KeyEscape)
			if open || confirmed != 1 || d.Focused() != "Launch" {
				t.Fatal("Escape confirmed or failed to return focus from a retained alert")
			}
		})
	}
}
