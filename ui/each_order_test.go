package ui_test

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/ui"
)

// A list that kept its order takes its rows by place; one that changed it takes
// them by key. Either way a row keeps its State and an item that changed shows.
func TestEachKeepsRowsAcrossKeptAndChangedOrder(t *testing.T) {
	type item struct {
		ID    int
		Label string
	}
	items := []item{{1, "a"}, {2, "b"}, {3, "c"}}
	view := func() {
		ui.Column().Children(func() {
			ui.Each(items, func(it item) int { return it.ID }, func(it item) {
				count := ui.State[int]("count")
				if ui.Button(it.Label + strings.Repeat("+", *count)).Clicked() {
					*count++
				}
			})
		})
	}
	d := openPage(t, view)
	d.click("b")
	if !d.has("b+") {
		t.Fatal("the row did not show its state")
	}
	items[1].Label = "B" // same order, one item changed
	d.repaint()
	if !d.has("B+") {
		t.Fatal("an item that changed in a list that kept its order did not show")
	}
	items = []item{items[2], items[0], items[1]} // moved
	d.repaint()
	if !d.has("B+") || !d.has("a") || !d.has("c") {
		t.Fatal("a row lost its state when the list was reordered")
	}
	items = append(items, item{4, "d"})
	d.repaint()
	if !d.has("d") || !d.has("B+") {
		t.Fatal("a row added to the list did not show, or another lost its state")
	}
}

// Two items with one key are a mistake whether the list kept its order or not.
func TestEachRejectsADuplicateKeyAfterAKeptOrder(t *testing.T) {
	keys := []int{1, 2, 3}
	view := func() {
		ui.Column().Children(func() {
			ui.Each(keys, func(k int) int { return k }, func(k int) { ui.Text("row") })
		})
	}
	mp := newMemoPage()
	mp.draw(view)
	mp.draw(view)
	keys = []int{1, 2, 2}
	defer func() {
		if r := recover(); r == nil || !strings.Contains(r.(string), "same key") {
			t.Fatalf("recover() = %v", r)
		}
	}()
	mp.draw(view)
}
