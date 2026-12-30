package ui_test

import (
	"testing"

	"github.com/vivaui/viva/ui"
)

// The visible row changes a later item during declaration. A whole-list
// comparison before calling the first row would miss that change.
func TestEachSettledGapsSeeEarlierWrites(t *testing.T) {
	type item struct{ key, size int }
	items := make([]item, 512)
	for i := range items {
		items[i] = item{i, 24}
	}
	var scroll *ui.ScrollState
	var version ui.Var[int]
	runs := make([]int, len(items))
	var mutate bool
	mp := newMemoPage()
	view := func() {
		keys := 0
		a := ui.Scroll().Size(280, 192)
		scroll = a.ScrollState()
		a.Children(func() {
			ui.Each(items, func(e item) int { keys++; return e.key }, func(e item) {
				runs[e.key]++
				size := e.size
				if e.key == 0 && mutate {
					size = 24 // keep the visible geometry stable while invalidating the row
					items[385].size = 51
					version.Set(4)
				}
				if e.key == 300 {
					size += version.Get()
				}
				ui.Text("item").Height(float32(size))
			})
		})
		if keys != len(items) {
			t.Fatalf("expected %d key calls per declaration, got %d", len(items), keys)
		}
	}
	paint := func() {
		mp.draw(view)
	}
	for range 6 {
		paint()
	}
	before := scroll.Content
	last, sub := runs[385], runs[300]
	mutate = true
	items[0].size++
	paint()
	if runs[385] != last+1 || runs[300] != sub+1 || scroll.Content != before+31 {
		t.Fatalf("missed later change: runs %d, %d, delta %g", runs[385]-last, runs[300]-sub, scroll.Content-before)
	}
	mutate = false
	for _, i := range []int{127, 128, 191, 192, 383, 384, 511} {
		n := runs[i]
		items[i].size += 2
		paint()
		if runs[i] != n+1 {
			t.Fatalf("row %d did not wake", i)
		}
		paint()
	}
	items[0], items[385] = items[385], items[0]
	paint()
	items = items[:130]
	paint()
	items = items[:512]
	for range 5 {
		paint()
	}
	n := runs[511]
	items[511].size++
	paint()
	if runs[511] != n+1 {
		t.Fatal("missed change after regrowing the list")
	}
}
