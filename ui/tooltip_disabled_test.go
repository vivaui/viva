package ui_test

import (
	"testing"
	"time"

	"github.com/vivaui/viva/ui"
)

// A disabled control cannot be pressed, but it is the one the pointer rests on,
// so its Tooltip still says what it is: an icon alone does not, and the user
// cannot tell what the greyed control would do.
func TestTooltipShowsOnADisabledControl(t *testing.T) {
	clicks := 0
	d := openPage(t, func(c ui.C) {
		ui.Column(c).Pad(40).Gap(20).Children(func() {
			if ui.Button(c, "Export").Tooltip("Export recording").Disabled(true).Clicked() {
				clicks++
			}
			ui.Button(c, "Save").Tooltip("Save output")
		})
	})
	d.rest("Export", 2*time.Second)
	if got := textTooltip(d); got != "Export recording" {
		t.Fatalf("tooltip over the disabled control = %q", got)
	}
	d.click("Export")
	if clicks != 0 {
		t.Fatalf("a disabled control took %d clicks", clicks)
	}
	d.rest("Save", 2*time.Second)
	if got := textTooltip(d); got != "Save output" {
		t.Fatalf("tooltip over the enabled control = %q", got)
	}
}
