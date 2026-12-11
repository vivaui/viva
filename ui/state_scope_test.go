package ui_test

import (
	"testing"

	"github.com/vivaui/viva/ui"
)

// A State written by a handler outside the part that holds it is a plain value,
// not a tracked one: the part is declared again after the event all the same, so
// what it shows follows the state.
func TestAPartHoldingStateFollowsAWriteFromAnotherPart(t *testing.T) {
	var open *bool
	runs := 0
	view := func() {
		ui.Column().Children(func() {
			ui.Key("holder")
			ui.Memo(func() {
				runs++
				open = ui.State[bool]("open")
				label := "closed"
				if *open {
					label = "open"
				}
				ui.Button(label)
			})
			if ui.Button("Toggle").Clicked() {
				*open = !*open
			}
		})
	}
	d := openPage(t, view)
	if !d.has("closed") {
		t.Fatal("the part did not show its state")
	}
	d.repaint()
	before := runs
	d.repaint()
	if runs != before {
		t.Fatalf("a part holding state was declared again with no event: %d -> %d", before, runs)
	}
	d.click("Toggle")
	if !d.has("open") {
		t.Fatal("the part kept the old state after a handler outside it wrote the state")
	}
}

// State is the address of the value: a control binds it, and the value lasts
// while its container is declared.
func TestStateIsAStableAddress(t *testing.T) {
	var first, second *int
	view := func() {
		ui.Column().Children(func() {
			p := ui.State[int]("count")
			if first == nil {
				first = p
			} else {
				second = p
			}
			*p++
		})
	}
	mp := newMemoPage()
	mp.draw(view)
	mp.draw(view)
	if first == nil || second != first {
		t.Fatal("State gave another address in the next paint")
	}
	if *first != 2 {
		t.Fatalf("the state was not kept: %d", *first)
	}
}
