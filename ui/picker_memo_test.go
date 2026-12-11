package ui_test

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// A ColorPicker in a Memo opens, applies its color to the application and
// closes when it is told to from outside the Memo, without the Memo being
// declared for it.
func TestMemoColorPickerOpensAppliesAndCloses(t *testing.T) {
	var state ui.ColorPickerState
	color := gfx.RGB(10, 20, 30)
	runs, applied := 0, 0
	d := openPage(t, func() {
		ui.Memo(func() {
			runs++
			ui.ColorPicker(&state, &color, "Accent")
			if state.Applied() {
				applied++
			}
		})
	})
	d.click("Accent")
	if !state.Open() || !d.has("Hex color") {
		t.Fatalf("a picker in a Memo did not open: open %v, hex shown %v", state.Open(), d.has("Hex color"))
	}
	d.click("Hex color")
	state.SetHexText("#FF0000")
	d.click("OK")
	if state.Open() || applied != 1 || color.Red != 1 || color.Green != 0 || color.Blue != 0 {
		t.Fatalf("a picker in a Memo applied %+v, read %d times", color, applied)
	}
	// A panel closed from outside the Memo goes down although the Memo's value
	// is unchanged.
	d.click("Accent")
	state.ClosePanel()
	d.repaint()
	if state.Open() || d.has("Hex color") {
		t.Fatal("a panel closed from outside stayed up in a Memo that was not declared")
	}
	// A part whose control has the focus or the pointer is declared again; press
	// the empty page beside it, then the paints that follow say whether the Memo
	// settles.
	if err := d.driver.Click(400, 300); err != nil {
		t.Fatal(err)
	}
	before := runs
	d.repaint()
	d.repaint()
	if runs != before {
		t.Fatal("a closed picker kept its Memo declaring")
	}
}
