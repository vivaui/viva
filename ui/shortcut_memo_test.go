package ui_test

import (
	"reflect"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

type memoShortcutModel struct {
	order   []int
	runs    [4]int
	handled []int
	// revision is the page's own read of the order: it changes with the slice, so
	// the page declares again for a reorder, which check mode would otherwise
	// report as a plain field its tracked values do not cover.
	revision ui.Var[int]
}

func (m *memoShortcutModel) page() {
	m.revision.Get()
	ui.Column().Fill().Children(func() {
		for _, id := range m.order {
			ui.KeyInt(id)
			ui.MemoOn(id, func() {
				m.runs[id]++
				ui.Text("Host")
				if ui.Shortcut(0, "f4") {
					m.handled = append(m.handled, id)
				}
			})
		}
	})
}

func TestMemoShortcutKeepsDeclarationOrderAndUnloadsTheWinner(t *testing.T) {
	m := &memoShortcutModel{order: []int{1, 2, 3}}
	d := openPage(t, m.page)
	before := m.runs
	d.repaint()
	d.repaint()
	if m.runs != before {
		t.Fatalf("unchanged shortcut scopes were declared again: %v -> %v", before, m.runs)
	}
	d.key(gfx.KeyF4)
	if !reflect.DeepEqual(m.handled, []int{1}) {
		t.Fatalf("the first declaration did not win once: %v", m.handled)
	}
	m.order = []int{3, 1, 2}
	d.repaint()
	d.key(gfx.KeyF4)
	if !reflect.DeepEqual(m.handled, []int{1, 3}) {
		t.Fatalf("the reordered first declaration did not win once: %v", m.handled)
	}
	m.order = []int{1, 2}
	d.repaint()
	d.key(gfx.KeyF4)
	if !reflect.DeepEqual(m.handled, []int{1, 3, 1}) {
		t.Fatalf("deleting the winner kept its registration or delivered twice: %v", m.handled)
	}
	m.order = nil
	d.repaint()
	d.key(gfx.KeyF4)
	if !reflect.DeepEqual(m.handled, []int{1, 3, 1}) {
		t.Fatalf("an unmounted shortcut still ran: %v", m.handled)
	}
}

func TestMemoWithOnlyAShortcutKeepsListeningWithoutHits(t *testing.T) {
	runs, handled := 0, 0
	d := openPage(t, func() {
		ui.Memo(func() {
			runs++
			if ui.Shortcut(0, "f4") {
				handled++
			}
		})
	})
	before := runs
	d.repaint()
	d.repaint()
	if runs != before {
		t.Fatalf("the shortcut-only scope was not skipped: %d -> %d", before, runs)
	}
	d.key(gfx.KeyF4)
	if handled != 1 {
		t.Fatalf("the shortcut without any hit regions ran %d times, want once", handled)
	}
}

func TestNestedMemoShortcutOrderIncludesParentDeclarations(t *testing.T) {
	before, after := false, true
	var handled []string
	d := openPage(t, func() {
		ui.Part("before")
		if before && ui.Shortcut(0, "f4") {
			handled = append(handled, "before")
		}
		ui.Part("parent")
		ui.Memo(func() {
			ui.Part("child")
			ui.Memo(func() {
				if ui.Shortcut(0, "f4") {
					handled = append(handled, "child")
				}
			})
		})
		ui.Part("after")
		if after && ui.Shortcut(0, "f4") {
			handled = append(handled, "after")
		}
	})
	d.repaint()
	d.key(gfx.KeyF4)
	before = true
	d.repaint()
	d.key(gfx.KeyF4)
	before, after = false, false
	d.repaint()
	d.key(gfx.KeyF4)
	want := []string{"child", "before", "child"}
	if !reflect.DeepEqual(handled, want) {
		t.Fatalf("nested declaration order = %v, want %v", handled, want)
	}
}

func TestMemoShortcutOnTheFocusedControlBeatsAPageShortcut(t *testing.T) {
	pageCalls, controlCalls := 0, 0
	d := openPage(t, func() {
		if ui.Shortcut(0, "f4") {
			pageCalls++
		}
		ui.Memo(func() {
			button := ui.Button("Host")
			if button.Shortcut(0, "f4") {
				controlCalls++
			}
		})
	})
	d.repaint()
	d.click("Host")
	d.key(gfx.KeyF4)
	if pageCalls != 0 || controlCalls != 1 {
		t.Fatalf("focused shortcut priority: page %d, control %d", pageCalls, controlCalls)
	}
}

func TestMemoShortcutChangesAndDisappearsWithinItsScope(t *testing.T) {
	chord, enabled := "f4", true
	calls := 0
	d := openPage(t, func() {
		ui.MemoOn(struct {
			chord   string
			enabled bool
		}{chord, enabled}, func() {
			ui.Text("Host")
			if enabled && ui.Shortcut(0, chord) {
				calls++
			}
		})
	})
	d.repaint()
	d.key(gfx.KeyF4)
	chord = "f3"
	d.repaint()
	d.key(gfx.KeyF4)
	d.key(gfx.KeyF3)
	if calls != 2 {
		t.Fatalf("changing the chord left a stale registration: %d calls, want 2", calls)
	}
	enabled = false
	d.repaint()
	d.key(gfx.KeyF3)
	if calls != 2 {
		t.Fatalf("the shortcut removed from a live scope still ran: %d calls", calls)
	}
}

func TestMemoCheckAlsoKeepsShortcutOrder(t *testing.T) {
	m := &memoShortcutModel{order: []int{1, 2, 3}}
	d := openPageWith(t, ui.PageConfig{View: m.page, MemoCheck: true}, app.Config{})
	d.repaint()
	d.key(gfx.KeyF4)
	m.order = []int{2, 3}
	m.revision.Set(1)
	d.repaint()
	d.key(gfx.KeyF4)
	if !reflect.DeepEqual(m.handled, []int{1, 2}) {
		t.Fatalf("check mode changed routing or duplicated delivery: %v", m.handled)
	}
}

func TestMemoShortcutKeepsASkippedChildAfterItsParentReruns(t *testing.T) {
	parentVersion, childVersion := 0, 0
	childRuns, handled := 0, 0
	var original *int
	d := openPage(t, func() {
		ui.Part("parent")
		ui.MemoOn(parentVersion, func() {
			ui.Part("child")
			ui.MemoOn(childVersion, func() {
				childRuns++
				value := ui.State[int]("value")
				if original == nil {
					original, *value = value, 17
				} else if value != original || *value != 17 {
					t.Fatal("the skipped child's private state was reclaimed")
				}
				ui.Text("Host")
				if ui.Shortcut(0, "f4") {
					handled++
				}
			})
		})
	})
	parentVersion++
	d.repaint()
	for range 4 {
		d.repaint()
	}
	parentVersion++
	d.repaint()
	if childRuns != 1 {
		t.Fatalf("the skipped child lost its memo identity: %d declarations, want 1", childRuns)
	}
	parentVersion++
	childVersion++
	d.repaint()
	if childRuns != 2 {
		t.Fatalf("the child's own change did not declare it: %d declarations, want 2", childRuns)
	}
	d.key(gfx.KeyF4)
	if handled != 1 {
		t.Fatalf("the child's retained shortcut ran %d times, want once", handled)
	}
}

func TestMemoChildResolvesItsSpanAfterAParentMoves(t *testing.T) {
	prefix, parentVersion, childRuns := false, 0, 0
	view := func() {
		ui.Column().Fill().Children(func() {
			if prefix {
				ui.Text("Before").Height(30)
			}
			ui.Part("parent")
			ui.MemoOn(parentVersion, func() {
				ui.Part("child")
				ui.Memo(func() {
					childRuns++
					ui.Text("Host")
				})
			})
		})
	}
	cached := newMemoPage()
	cached.draw(view)
	prefix = true
	cached.draw(view)
	parentVersion++
	cached.draw(view)
	if childRuns != 1 {
		t.Fatalf("moving and revisiting the parent redeclared its unchanged child %d times", childRuns)
	}
	fresh := newMemoPage()
	fresh.draw(view)
	if got, want := cached.output(), fresh.output(); !reflect.DeepEqual(got, want) {
		t.Fatal("resolving the child span translated the parent's movement twice")
	}
}
