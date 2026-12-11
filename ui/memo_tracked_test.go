package ui_test

import (
	"runtime"
	"testing"

	"github.com/vivaui/viva/ui"
)

// A Memo's inputs are the tracked values its function read: it is declared
// again when one changes, and kept when none does.
func TestMemoDeclaresAgainOnlyWhenAReadChanges(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var name ui.Var[string]
	name.Set("a")
	runs := 0
	view := func() {
		ui.Column().Children(func() {
			ui.Memo(func() {
				runs++
				ui.Text(name.Get())
			})
		})
	}
	mp := newMemoPage()
	mp.draw(view)
	if runs != 1 {
		t.Fatalf("the first paint declared the region %d times", runs)
	}
	mp.draw(view)
	if runs != 1 {
		t.Fatalf("an unchanged paint declared the region again: %d runs", runs)
	}
	name.Set("b")
	mp.draw(view)
	if runs != 2 {
		t.Fatalf("a tracked read changed and the region ran %d times, want 2", runs)
	}
	mp.draw(view)
	if runs != 2 {
		t.Fatalf("the region was declared again with nothing changed: %d runs", runs)
	}
}

// A Memo may be named like any element; the name keeps its identity across
// paints and the part is kept by its reads.
func TestKeyedMemoKeepsItsIdentity(t *testing.T) {
	runs := 0
	view := func() {
		ui.Column().Children(func() {
			ui.Key("part")
			ui.Memo(func() {
				runs++
				ui.Text("row")
			})
		})
	}
	mp := newMemoPage()
	mp.draw(view)
	first := mp.Surface.Hits()
	mp.draw(view)
	if runs != 1 {
		t.Fatalf("a keyed region with no tracked reads ran %d times", runs)
	}
	second := mp.Surface.Hits()
	if len(first) != len(second) {
		t.Fatalf("the region's hits changed: %d then %d", len(first), len(second))
	}
}

// MemoCheck declares a reused Memo again and panics when it reads a plain
// field: the Memo cannot know the field changed, and the check shows it.
func TestMemoCheckFindsAnUntrackedRead(t *testing.T) {
	plain := "a"
	view := func() {
		ui.Column().Children(func() {
			ui.Memo(func() { ui.Text(plain) })
		})
	}
	mp := newMemoPageWith(ui.PageConfig{MemoCheck: true})
	mp.draw(view)
	plain = "b"
	defer func() {
		if recover() == nil {
			t.Fatal("a Memo that read a plain field was reused without the check reporting it")
		}
	}()
	mp.draw(view)
}
