package ui_test

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestRadioGroupChoosesByClickAndArrows(t *testing.T) {
	choice := "a"
	d := openPage(t, func() {
		ui.RadioGroup().Children(func() {
			for _, name := range []string{"a", "b", "c"} {
				ui.Key(name)
				ui.Radio(&choice, name, name)
			}
		})
	})
	d.click("b")
	if choice != "b" {
		t.Fatalf("a click chose %q", choice)
	}
	d.key(gfx.KeyDown)
	if choice != "c" || d.Focused() != "c" {
		t.Fatalf("Down chose %q with the focus on %q", choice, d.Focused())
	}
	d.key(gfx.KeyDown)
	if choice != "a" {
		t.Fatalf("Down from the last chose %q, want it to wrap to a", choice)
	}
}

func TestRadioWithIDKeepsTheApplicationsIdentity(t *testing.T) {
	id := gfx.Item(41)
	ungroup := false
	d := openPage(t, func() {
		ui.RadioGroup().Children(func() {
			ui.Radio(&ungroup, false, "Keep", ui.WithID(gfx.Item(40)))
			ui.Radio(&ungroup, true, "Ungroup", ui.WithID(id))
		})
	})
	d.click("Ungroup")
	if !ungroup {
		t.Fatal("a click on the identified option did not choose it")
	}
	d.key(gfx.KeyUp)
	if ungroup || d.Focused() != "Keep" {
		t.Fatalf("Up chose ungroup=%v with the focus on %q", ungroup, d.Focused())
	}
}

// A setting may reject an edit or defer it until a confirmation dialog
// closes. A paint with focus still on the attempted choice is not a retry.
func TestRadioGroupActivatesOnlyOnInput(t *testing.T) {
	choice := "second"
	changes := 0
	d := openPage(t, func() {
		ui.Column().Children(func() {
			ui.Button("before")
			ui.RadioGroup().Children(func() {
				for _, name := range []string{"first", "second", "third"} {
					ui.Key(name)
					if ui.Radio(&choice, name, name).Changed() {
						changes++
					}
				}
			})
		})
	})
	d.click("before")
	d.key(gfx.KeyTab)
	if d.Focused() != "second" || choice != "second" || changes != 0 {
		t.Fatalf("Tab: focused %q, choice %q, %d changes", d.Focused(), choice, changes)
	}
	d.key(gfx.KeyDown)
	if choice != "third" || changes != 1 {
		t.Fatalf("Down: choice %q, %d changes", choice, changes)
	}
	choice = "second"
	d.repaint()
	if choice != "second" || changes != 1 {
		t.Fatalf("repaint repeated rejected choice %q, %d changes", choice, changes)
	}
}
