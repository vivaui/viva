package ui_test

import (
	"runtime"
	"strconv"
	"testing"

	"github.com/vivaui/viva/ui"
)

// A part far from view is not painted, and a part that comes into view without
// anything to copy is declared: a jump from the top of a long scrolled list to
// its end, and back, shows the rows where it lands, including a row whose value
// changed while it was out of view.
func TestPartsOutOfViewShowWhenScrolledIntoView(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	const rows = 400
	labels := make([]ui.Var[string], rows)
	for i := range labels {
		labels[i].Set("Row " + strconv.Itoa(i))
	}
	var area ui.Box
	view := func() {
		ui.Column().Fill().Children(func() {
			area = ui.Scroll().Size(300, 200).Children(func() {
				for i := range labels {
					label := &labels[i]
					ui.KeyInt(i)
					ui.Memo(func() { ui.Button(label.Get()).Height(30) })
				}
			})
		})
	}
	d := openPage(t, view)
	if !d.has("Row 0") || d.has("Row 399") {
		t.Fatal("the list does not start at its top")
	}
	labels[399].Set("Last, changed while out of view")
	d.repaint()
	area.ScrollState().ScrollTo(area.ScrollState().Max())
	d.repaint()
	if !d.has("Last, changed while out of view") {
		t.Fatal("a part brought into view by a jump did not show its value")
	}
	if !d.has("Row 395") {
		t.Fatal("the rows around the end did not show after the jump")
	}
	labels[0].Set("First, changed while out of view")
	d.repaint()
	area.ScrollState().ScrollTo(0)
	d.repaint()
	if !d.has("First, changed while out of view") || !d.has("Row 3") {
		t.Fatal("the rows at the top did not show after jumping back")
	}
}

// Each's rows follow the same rule.
func TestEachRowsOutOfViewShowWhenScrolledIntoView(t *testing.T) {
	type row struct {
		ID    int
		Label string
	}
	items := make([]row, 400)
	for i := range items {
		items[i] = row{ID: i, Label: "Item " + strconv.Itoa(i)}
	}
	var area ui.Box
	view := func() {
		ui.Column().Fill().Children(func() {
			area = ui.Scroll().Size(300, 200).Children(func() {
				ui.Each(items, func(r row) int { return r.ID }, func(r row) {
					ui.Button(r.Label).Height(30)
				})
			})
		})
	}
	d := openPage(t, view)
	items[399].Label = "Item 399, changed"
	d.repaint()
	area.ScrollState().ScrollTo(area.ScrollState().Max())
	d.repaint()
	if !d.has("Item 399, changed") || !d.has("Item 396") {
		t.Fatal("the rows brought into view by a jump did not show")
	}
	area.ScrollState().ScrollTo(0)
	d.repaint()
	if !d.has("Item 0") || !d.has("Item 4") {
		t.Fatal("the rows at the top did not show after jumping back")
	}
}
