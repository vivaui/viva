package ui_test

import (
	"runtime"
	"strconv"
	"testing"

	"github.com/vivaui/viva/ui"
)

type lazyItem struct {
	ID    int
	Label string
}

func lazyItems(n int) []lazyItem {
	items := make([]lazyItem, n)
	for i := range items {
		items[i] = lazyItem{ID: i, Label: "Item " + strconv.Itoa(i)}
	}
	return items
}

func lazyKey(item lazyItem) int { return item.ID }

// An Each in a Lazy area declares the rows near the view, not the whole list,
// and gives the rest their room: the area scrolls the whole list.
func TestLazyEachDeclaresOnlyTheRowsNearTheView(t *testing.T) {
	items := lazyItems(10000)
	declared := map[int]bool{}
	var area ui.Box
	view := func() {
		ui.Column().Fill().Children(func() {
			area = ui.Scroll().Lazy().Size(300, 300).Children(func() {
				ui.Each(items, lazyKey, func(item lazyItem) {
					declared[item.ID] = true
					ui.Button(item.Label).Height(30)
				})
			})
		})
	}
	d := openPage(t, view)
	d.repaint()
	clear(declared)
	d.repaint()
	if !d.has("Item 0") || !d.has("Item 5") {
		t.Fatal("the rows at the top are not shown")
	}
	if len(declared) > 200 {
		t.Fatalf("a Lazy list of 10,000 rows declared %d of them", len(declared))
	}
	if state := area.ScrollState(); state.Content < 10000*30*0.9 {
		t.Fatalf("the content is %v high: the rows not declared were given no room", state.Content)
	}
	area.ScrollState().ScrollTo(area.ScrollState().Max())
	d.repaint()
	d.repaint()
	if !d.has("Item 9999") || !d.has("Item 9995") {
		t.Fatal("the rows at the end are not shown after scrolling there")
	}
	area.ScrollState().ScrollTo(5000 * 30)
	d.repaint()
	d.repaint()
	if !d.has("Item 5000") {
		t.Fatal("a row in the middle is not shown after scrolling to it")
	}
}

// A row's state lasts while it is not declared: the row keeps its identity, and
// its State is there again when it comes back into view.
func TestLazyEachKeepsRowStateWhileNotDeclared(t *testing.T) {
	items := lazyItems(2000)
	var area ui.Box
	declared := map[int]bool{}
	view := func() {
		ui.Column().Fill().Children(func() {
			area = ui.Scroll().Lazy().Size(300, 300).Children(func() {
				ui.Each(items, lazyKey, func(item lazyItem) {
					declared[item.ID] = true
					count := ui.State[int]("count")
					if ui.Button(item.Label + " " + strconv.Itoa(*count)).Height(30).Clicked() {
						*count++
					}
				})
			})
		})
	}
	d := openPage(t, view)
	d.click("Item 2 0")
	d.click("Item 4 0") // the focus leaves row 2, which a Lazy list then need not declare
	if !d.has("Item 2 1") {
		t.Fatal("the row did not show its state")
	}
	area.ScrollState().ScrollTo(area.ScrollState().Max())
	d.repaint()
	clear(declared)
	d.repaint()
	if declared[2] {
		t.Fatal("the test needs row 2 out of the declared rows")
	}
	area.ScrollState().ScrollTo(0)
	d.repaint()
	d.repaint()
	if !d.has("Item 2 1") {
		t.Fatal("a row's state was lost while it was not declared")
	}
}

// A steady paint of a Lazy list allocates nothing, with its row an inline
// closure.
func TestLazyEachSteadyPaintIsAllocationFree(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	items := lazyItems(5000)
	var tick ui.Var[int]
	tick.Set(1)
	view := func() {
		tick.Get()
		ui.Column().Fill().Children(func() {
			ui.Scroll().Lazy().Size(300, 300).Children(func() {
				ui.Each(items, lazyKey, func(item lazyItem) { ui.Text(item.Label).Height(30) })
			})
		})
	}
	mp := newMemoPage()
	for range 3 {
		mp.draw(view)
	}
	n := 1
	if allocs := testing.AllocsPerRun(30, func() { n++; tick.Set(n); mp.draw(view) }); allocs != 0 {
		t.Fatalf("a steady paint of a Lazy list allocated %v times", allocs)
	}
}
