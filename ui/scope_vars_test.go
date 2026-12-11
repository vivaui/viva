package ui_test

import (
	"fmt"
	"github.com/vivaui/viva/app"
	"runtime"
	"strings"
	"testing"

	"github.com/vivaui/viva/ui"
)

// A scope that read a tracked value is declared again when it changes; one that
// read none is not, and one that stopped reading it is not either.
func TestVarChangeDeclaresOnlyTheScopesThatReadIt(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var query, title ui.Var[string]
	show, rows, side := true, 0, 0
	view := func() {
		ui.Column().Children(func() {
			ui.Key("side")
			ui.Memo(func() {
				side++
				ui.Text(title.Get())
			})
			ui.Key("rows")
			ui.MemoOn(show, func() {
				rows++
				if show {
					ui.Text(query.Get())
				} else {
					ui.Text("hidden")
				}
			})
		})
	}
	mp := newMemoPage()
	mp.draw(view)
	mp.draw(view)
	if rows != 1 || side != 1 {
		t.Fatal("scopes that read no changed value were not retained")
	}
	query.Set("a")
	mp.draw(view)
	mp.draw(view)
	if rows != 2 || side != 1 {
		t.Fatal("a changed Var did not declare exactly the scope that read it")
	}
	show = false
	mp.draw(view)
	query.Set("b")
	mp.draw(view)
	mp.draw(view)
	if rows != 3 || side != 1 {
		t.Fatal("a scope that stopped reading a Var was declared for its change")
	}
	title.Set("T")
	mp.draw(view)
	if side != 2 || rows != 3 {
		t.Fatal("a second Var's change declared the wrong scope")
	}
}

// Each names its rows by key: reordering the list declares nothing, a changed
// item declares its row only, and a row that leaves the list takes its content
// with it.
func TestEachKeepsRowsByKeyAndDeclaresOnlyWhatChanged(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	type host struct {
		ID   int
		Name string
	}
	items := []host{{1, "a"}, {2, "b"}, {3, "c"}}
	runs := map[int]int{}
	view := func() {
		ui.Each(items, func(h host) int { return h.ID }, func(h host) {
			runs[h.ID]++
			ui.Text(h.Name)
		})
	}
	mp := newMemoPage()
	mp.draw(view)
	mp.draw(view)
	for id, n := range runs {
		if n != 1 {
			t.Fatalf("row %d was declared %d times while nothing changed", id, n)
		}
	}
	items = []host{{3, "c"}, {1, "a"}, {2, "B"}}
	mp.draw(view)
	mp.draw(view)
	if runs[1] != 1 || runs[3] != 1 || runs[2] != 2 {
		t.Fatalf("reordering and one change declared %v", runs)
	}
	items = []host{{3, "c"}, {1, "a"}}
	mp.draw(view)
	fresh := newMemoPage()
	fresh.draw(view)
	assertScrollPaint(t, mp, fresh)
	if runs[2] != 2 {
		t.Fatal("a row that left the list was declared again")
	}
}

func TestEachRejectsTwoItemsWithOneKey(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	mp := newMemoPage()
	defer func() {
		if r := recover(); r == nil || !strings.Contains(r.(string), "same key") {
			t.Fatalf("recover() = %v", r)
		}
	}()
	mp.draw(func() {
		ui.Each([]int{1, 1}, func(id int) int { return id }, func(int) { ui.Text("row") })
	})
}

// A derived value declares again only the scopes whose result changed.
func TestDerivedDeclaresOnlyTheScopesWhoseResultChanged(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var selected ui.Var[int]
	ids := []int{1, 2, 3}
	runs := map[int]int{}
	view := func() {
		ui.Each(ids, func(id int) int { return id }, func(id int) {
			runs[id]++
			sel := ui.Derived(func() bool { return selected.Get() == id })
			ui.Text(fmt.Sprint(sel.Get()))
		})
	}
	mp := newMemoPage()
	mp.draw(view)
	mp.draw(view)
	selected.Set(2)
	mp.draw(view)
	mp.draw(view)
	if runs[2] != 2 || runs[1] != 1 || runs[3] != 1 {
		t.Fatalf("selecting a row declared %v", runs)
	}
	selected.Set(3)
	mp.draw(view)
	if runs[2] != 3 || runs[3] != 2 || runs[1] != 1 {
		t.Fatalf("moving the selection declared %v", runs)
	}
}

// A tracked value is read and written on the thread that paints the page.
func TestVarRejectsAnotherThread(t *testing.T) {
	// The check compares kernel thread ids (app.ThreadID). A platform with no
	// portable one (js/wasm, which runs one thread) reports 0 for every thread
	// and does not check, as its ThreadID documents.
	if app.ThreadID() == 0 {
		t.Skip("this platform has no thread id: tracked values are not checked for the window thread")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var query ui.Var[string]
	mp := newMemoPage()
	mp.page.Attach(&ui.Host{ThreadID: app.ThreadID})
	mp.draw(func() {
		ui.Memo(func() { ui.Text(query.Get()) })
	})
	done := make(chan any, 1)
	go func() {
		defer func() { done <- recover() }()
		query.Set("x")
	}()
	if r := <-done; r == nil || !strings.Contains(r.(string), "window thread") {
		t.Fatalf("recover() = %v", r)
	}
}
