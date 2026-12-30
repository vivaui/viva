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

// Stable keys alone cannot validate a row. An item or a tracked read can
// change its height even while its entire subtree is outside the viewport.
func TestSettledEachChangesOffscreen(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	items := lazyItems(400)
	var size ui.Var[int]
	size.Set(30)
	var area ui.Box
	calls := make([]int, len(items))
	d := openPage(t, func() {
		ui.Column().Fill().Children(func() {
			area = ui.Scroll().Size(300, 200).Children(func() {
				ui.Each(items, lazyKey, func(it lazyItem) {
					calls[it.ID]++
					height := 30
					if it.ID == 398 {
						height = size.Get()
					}
					if it.Label == "taller" {
						height += 10
					}
					ui.Button(it.Label).Height(float32(height))
				})
			})
		})
	})
	for range 4 {
		d.repaint()
	}
	initial := area.ScrollState().Content
	clear(calls)
	items[399].Label = "taller"
	size.Set(45)
	d.repaint()
	if calls[399] == 0 || calls[398] == 0 || calls[397] != 0 {
		t.Fatalf("offscreen declarations %v", calls[397:])
	}
	d.repaint()
	if got := area.ScrollState().Content; got != initial+25 {
		t.Fatalf("content changed by %g, want 25", got-initial)
	}
	clear(calls)
	if err := d.driver.Resize(640, 520); err != nil {
		t.Fatal(err)
	}
	d.repaint()
	if calls[397] == 0 {
		t.Fatal("bounds change did not invalidate the offscreen measurement")
	}
	items[0], items[399] = items[399], items[0]
	d.repaint()
	if !d.has("taller") || d.has("Item 0") {
		t.Fatal("a settled row did not follow its key into view")
	}
}

// A leaf can become a tracked scope while still outside the viewport.
// A change to one row can also change a later item's value in the same pass.
func TestSettledEachAcquiresTrackedChildren(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	items := lazyItems(500)
	var text ui.Var[string]
	text.Set("old")
	var area ui.Box
	seen := ""
	d := openPage(t, func() {
		area = ui.Scroll().Size(300, 200).Children(func() {
			ui.Each(items, lazyKey, func(it lazyItem) {
				if it.Label == "activate" {
					items[499].Label = "tracked"
				}
				if it.Label == "tracked" {
					ui.Memo(func() {
						seen = text.Get()
						ui.Button(seen).Height(30)
					})
				} else {
					ui.Button(it.Label).Height(30)
				}
			})
		})
	})
	for range 5 {
		d.repaint()
	}
	items[240].Label = "activate"
	d.repaint()
	if seen != "old" {
		t.Fatalf("missed later item, saw %q", seen)
	}
	for range 4 {
		d.repaint()
	}
	text.Set("new")
	d.repaint()
	if seen != "new" {
		t.Fatalf("child lost subscription, saw %q", seen)
	}
	area.ScrollState().ScrollTo(area.ScrollState().Max())
	d.repaint()
	if !d.has("new") {
		t.Fatal("changed row missing after jump")
	}
}

func TestSettledEachTracksDirectReadsThroughReorder(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	items := lazyItems(500)
	values := make([]ui.Var[string], len(items))
	calls := make([]int, len(items))
	for i := range values {
		values[i].Set(items[i].Label)
	}
	d := openPage(t, func() {
		ui.Scroll().Size(300, 200).Children(func() {
			ui.Each(items, lazyKey, func(it lazyItem) {
				calls[it.ID]++
				if it.ID == 0 && it.Label == "write" {
					values[470].Set("written in row zero")
				}
				ui.Button(values[it.ID].Get()).Height(28)
			})
		})
	})
	for range 5 {
		d.repaint()
	}
	clear(calls)
	values[471].Set("first")
	values[471].Set("last")
	items[0].Label = "write"
	d.repaint()
	if calls[469] != 0 || calls[470] != 1 || calls[471] != 1 {
		t.Fatalf("offscreen calls %v", calls[469:472])
	}
	items[0].Label = "done"
	for range 4 {
		d.repaint()
	}
	clear(calls)
	values[470].Set("second wake")
	d.repaint()
	if calls[470] != 1 || calls[471] != 0 {
		t.Fatalf("second wake %v", calls[470:472])
	}
	items[1], items[470] = items[470], items[1]
	items[2], items[471] = items[471], items[2]
	d.repaint()
	if !d.has("second wake") || !d.has("last") {
		t.Fatal("stale values after reorder")
	}
	values[471].Set("visible")
	d.repaint()
	if !d.has("visible") || d.has("last") {
		t.Fatal("lost subscription on reorder")
	}
}
