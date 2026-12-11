package ui_test

import (
	"fmt"
	"runtime"
	"testing"

	"github.com/vivaui/viva/ui"
)

// A closure made in a declaration captures the row it declares. A steady paint
// must not allocate for it: the engine keeps the part's painted span, not the
// callbacks, so the closure stays on the stack.
func TestMemoInlineClosureKeepsASteadyPaintAllocationFree(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	m := newMemoModel(200)
	var tick ui.Var[int]
	tick.Set(1)
	views := 0
	view := func() {
		views++
		tick.Get()
		ui.Column().Fill().Children(func() {
			for i := range m.rows {
				i := i
				ui.MemoOn(m.rows[i].version, func() {
					m.calls++
					ui.Text(m.rows[i].Name)
				})
			}
		})
	}
	mp := newMemoPage()
	mp.draw(view)
	before := views
	n := 1
	allocs := testing.AllocsPerRun(50, func() {
		n++
		tick.Set(n)
		mp.draw(view)
	})
	if allocs != 0 {
		t.Fatalf("a steady paint with an inline Memo closure allocated %v times", allocs)
	}
	if views-before < 50 {
		t.Fatalf("the view declared %d times over 50 paints; the test did not measure the declaration", views-before)
	}
}

// The same for Each: its row function is called while declaring, and must not
// be kept past the paint.
func TestEachInlineClosureKeepsASteadyPaintAllocationFree(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	items := make([]string, 200)
	for i := range items {
		items[i] = fmt.Sprintf("row%d", i)
	}
	calls := 0
	var tick ui.Var[int]
	tick.Set(1)
	views := 0
	view := func() {
		views++
		tick.Get()
		ui.Column().Fill().Children(func() {
			ui.Each(items, func(s string) string { return s }, func(s string) {
				calls++
				ui.Text(s)
			})
		})
	}
	mp := newMemoPage()
	mp.draw(view)
	before := views
	n := 1
	allocs := testing.AllocsPerRun(50, func() {
		n++
		tick.Set(n)
		mp.draw(view)
	})
	if allocs != 0 {
		t.Fatalf("a steady paint with an inline Each row allocated %v times", allocs)
	}
	if views-before < 50 {
		t.Fatalf("the view declared %d times over 50 paints; the test did not measure the declaration", views-before)
	}
}

// Memo with no value is the form a part that reads only tracked values takes;
// its inline closure must stay on the stack as MemoOn's does.
func TestMemoOfTrackedValuesKeepsASteadyPaintAllocationFree(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	names := make([]ui.Var[string], 200)
	for i := range names {
		names[i].Set("row")
	}
	var tick ui.Var[int]
	tick.Set(1)
	views := 0
	view := func() {
		views++
		tick.Get()
		ui.Column().Fill().Children(func() {
			for i := range names {
				name := &names[i]
				ui.KeyInt(i)
				ui.Memo(func() { ui.Text(name.Get()) })
			}
		})
	}
	mp := newMemoPage()
	mp.draw(view)
	before := views
	n := 1
	allocs := testing.AllocsPerRun(50, func() {
		n++
		tick.Set(n)
		mp.draw(view)
	})
	if allocs != 0 {
		t.Fatalf("a steady paint with an inline Memo closure allocated %v times", allocs)
	}
	if views-before < 50 {
		t.Fatalf("the view declared %d times over 50 paints; the test did not measure the declaration", views-before)
	}
}
