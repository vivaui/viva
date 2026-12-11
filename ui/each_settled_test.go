package ui_test

import (
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// An Each in a scroll area gives the rows far from view room without elements
// once they are settled; the list is laid out as if every row were declared. A
// far row whose item changes size is declared again, and the rows after it
// move: at every offset the page shows what the same list shows where no row
// is ever settled (an Each in a Column, inside the area).
func TestASettledListShowsWhatAWhollyDeclaredOneShows(t *testing.T) {
	type item struct {
		ID    int
		Label string
	}
	items := make([]item, 300)
	for i := range items {
		items[i] = item{ID: i, Label: "Row " + strconv.Itoa(i)}
	}
	row := func(it item) {
		lines := 1 + it.ID%3 + len(it.Label)/20
		ui.Column().FillWidth().Children(func() {
			ui.Text(it.Label)
			ui.Slot().Height(float32(lines) * 10)
		})
	}
	key := func(it item) int { return it.ID }
	var areas [2]ui.Box
	views := [2]func(){
		func() {
			areas[0] = ui.Scroll().Size(320, 300).Children(func() { ui.Each(items, key, row) })
		},
		func() {
			areas[1] = ui.Scroll().Size(320, 300).Children(func() {
				ui.Column().FillWidth().Children(func() { ui.Each(items, key, row) })
			})
		},
	}
	pages := [2]*pageDriver{openPage(t, views[0]), openPage(t, views[1])}
	compare := func(step string) {
		t.Helper()
		for _, d := range pages {
			d.repaint()
			d.repaint()
		}
		a, b := pages[0].driver.Snapshot(), pages[1].driver.Snapshot()
		if areas[0].ScrollState().Max() != areas[1].ScrollState().Max() {
			t.Fatalf("%s: the settled list is %v high to scroll, the declared one %v", step, areas[0].ScrollState().Max(), areas[1].ScrollState().Max())
		}
		if !reflect.DeepEqual(a.Primitives, b.Primitives) || !reflect.DeepEqual(a.Labels, b.Labels) {
			t.Fatalf("%s: the settled list shows something else than the declared one", step)
		}
	}
	scroll := func(offset float32) {
		for _, area := range areas {
			area.ScrollState().ScrollTo(offset)
		}
	}
	compare("at the top")
	scroll(3000)
	compare("scrolled to the middle")
	scroll(0)
	compare("back at the top")
	items[200].Label = strings.Repeat("A far row made taller ", 4) // same key, more room
	compare("after a far row changed")
	items[220].ID += 1000 // a new row in the place of a far one
	compare("after a far row was replaced")
	scroll(5000)
	compare("scrolled past the changed row")
	scroll(areas[0].ScrollState().Max())
	compare("at the end")
}

// A row far from view that registers a shortcut is declared in every paint:
// its shortcut works wherever the list is scrolled.
func TestAFarRowKeepsItsShortcut(t *testing.T) {
	items := make([]int, 300)
	for i := range items {
		items[i] = i
	}
	pressed := 0
	d := openPage(t, func() {
		ui.Scroll().Size(320, 300).Children(func() {
			ui.Each(items, func(i int) int { return i }, func(i int) {
				ui.Text("Row " + strconv.Itoa(i)).Height(30)
				if i == 250 && ui.Shortcut(0, "f6") {
					pressed++
				}
			})
		})
	})
	for range 3 {
		d.repaint()
	}
	d.key(gfx.KeyF6)
	if pressed != 1 {
		t.Fatalf("the shortcut of a far row ran %d times, want 1", pressed)
	}
}
