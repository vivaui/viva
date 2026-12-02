package ui_test

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// A switch named with a Key keeps its name when the value it is bound to moves to
// another address: rows that copy their state into the same scratch storage in a
// new order keep the keyboard on the switch it was on, and Space flips that one.
// Unnamed, a switch follows its value's address, as before.
func TestKeyedSwitchKeepsItsNameWhenItsValueMoves(t *testing.T) {
	for _, named := range []bool{true, false} {
		enabled := map[string]bool{"Alpha": false, "Beta": false}
		var scratch [2]bool
		swapped := false
		d := openPage(t, func(c ui.C) {
			ui.Column(c).Children(func() {
				for i, name := range []string{"Alpha", "Beta"} {
					slot := i
					if swapped {
						slot = 1 - i
					}
					scratch[slot] = enabled[name]
					in := c
					if named {
						in = c.Key(name)
					}
					if ui.SwitchBase(in, &scratch[slot], name).Size(32, 19).Changed() {
						enabled[name] = scratch[slot]
					}
				}
			})
		})
		d.click("Alpha")
		if !enabled["Alpha"] || d.Focused() != "Alpha" {
			t.Fatalf("named=%v: a click on Alpha left %v with %q focused", named, enabled, d.Focused())
		}
		before := d.hit("Alpha").ID
		swapped = true
		d.repaint()
		if !named {
			if d.Focused() != "Beta" {
				t.Errorf("unnamed: the focus is on %q, want it to follow the value to Beta", d.Focused())
			}
			continue
		}
		if after := d.hit("Alpha").ID; after != before || d.Focused() != "Alpha" {
			t.Fatalf("keyed: Alpha went from %v to %v and %q has the focus", before, after, d.Focused())
		}
		d.key(gfx.KeySpace)
		if enabled["Alpha"] || enabled["Beta"] {
			t.Errorf("keyed: Space on Alpha left %v", enabled)
		}
	}
}

// A keyed control that moves to a place no control held in the last paint, as a
// prompt that moves from one layout to another, keeps the name its value had and
// the keyboard with it.
func TestKeyedSwitchThatMovesToANewPlaceKeepsItsFocus(t *testing.T) {
	on := false
	wide := false
	d := openPage(t, func(c ui.C) {
		layout := "narrow"
		if wide {
			layout = "wide"
		}
		ui.Column(c.Key(layout)).Children(func() {
			ui.SwitchBase(c.Key("prompt"), &on, "Prompt").Size(32, 19)
		})
	})
	d.click("Prompt")
	if !on || d.Focused() != "Prompt" {
		t.Fatalf("a click on Prompt left on=%v with %q focused", on, d.Focused())
	}
	before := d.hit("Prompt").ID
	wide = true
	d.repaint()
	if after := d.hit("Prompt").ID; after != before || d.Focused() != "Prompt" {
		t.Fatalf("Prompt went from %v to %v and %q has the focus", before, after, d.Focused())
	}
	d.key(gfx.KeySpace)
	if on {
		t.Error("Space after the move did not reach Prompt")
	}
}
