package ui_test

import (
	"runtime"
	"strings"
	"testing"

	"github.com/vivaui/viva/ui"
)

// A page whose root declares nothing that keeps state is replayed while nothing
// it shows can have changed, and declared again when a value a scope reads
// changes.
func TestPageReplaysItselfWhileNothingChanged(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var title ui.Var[string]
	runs, rows := 0, 0
	view := func() {
		runs++
		ui.Column().Children(func() {
			ui.Key("title")
			ui.Memo(func() {
				rows++
				ui.Text(title.Get())
			})
		})
	}
	mp := newMemoPage()
	mp.Surface.SetHoverOnly(true) // what the runtime says of a paint that reached no application code
	mp.draw(view)
	mp.draw(view)
	mp.draw(view)
	if runs != 1 || rows != 1 {
		t.Fatalf("an idle page was declared again: %d runs, %d rows", runs, rows)
	}
	title.Set("T")
	mp.draw(view)
	if runs != 2 || rows != 2 {
		t.Fatalf("a changed value did not declare the page: %d runs, %d rows", runs, rows)
	}
	mp.draw(view)
	if runs != 2 {
		t.Fatal("a page that settled was declared again")
	}
}

// A page with a scroll area at its root is replayed while nothing changed, and
// declared again when the scroll area's offset changes under it.
func TestPageWithStateAtItsRootIsDeclaredWhenThatStateChanges(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	runs := 0
	var state *ui.ScrollState
	view := func() {
		runs++
		area := ui.Scroll().Height(40)
		state = area.ScrollState()
		area.Children(func() {
			for range 10 {
				ui.Text("Row").Height(20)
			}
		})
	}
	mp := newMemoPage()
	mp.Surface.SetHoverOnly(true) // what the runtime says of a paint that reached no application code
	mp.draw(view)
	mp.draw(view)
	if runs != 1 {
		t.Fatalf("a page with a scroll area at its root was declared again: %d runs", runs)
	}
	state.ScrollTo(20)
	mp.draw(view)
	if runs != 2 {
		t.Fatalf("a scroll area that moved under a replayed page was not declared: %d runs", runs)
	}
}

// MemoCheck declares a page it would have replayed and compares it with what
// the replay would have painted: a plain field of the model that no tracked
// value covers is reported where the page reads it.
func TestMemoCheckSeesAPageThatReadsWhatNoTrackedValueCovers(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	plain := "a"
	var title ui.Var[string]
	view := func() {
		ui.Column().Children(func() {
			ui.Text(plain)
			ui.Key("title")
			ui.Memo(func() { ui.Text(title.Get()) })
		})
	}
	mp := newMemoPageWith(ui.PageConfig{MemoCheck: true})
	mp.Surface.SetHoverOnly(true) // what the runtime says of a paint that reached no application code
	mp.draw(view)
	defer func() {
		if r := recover(); r == nil || !strings.Contains(r.(string), "no tracked value") {
			t.Fatalf("recover() = %v", r)
		}
	}()
	plain = "b"
	mp.draw(view)
}

// A paint that delivers an event declares the scopes the event is for and
// copies the others: what a scope's handlers read is the event's target.
func TestEventDeclaresOnlyTheScopesItIsFor(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	first, second := 0, 0
	view := func() {
		ui.Column().Children(func() {
			ui.Key("first")
			ui.Memo(func() {
				first++
				ui.Button("First")
			})
			ui.Key("second")
			ui.Memo(func() {
				second++
				ui.Button("Second")
			})
		})
	}
	d := openPage(t, view)
	first, second = 0, 0
	d.click("First")
	if second != 0 {
		t.Fatalf("a click on the first scope declared the second %d times", second)
	}
	if first == 0 {
		t.Fatal("the scope the click was for was not declared")
	}
	d.click("Second")
	if second == 0 {
		t.Fatal("the scope the click was for was not declared")
	}
}
