package ui_test

import (
	"reflect"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestMemoFocusGroupRetainsRoutesAndTabStops(t *testing.T) {
	runs := 0
	part := func() {
		runs++
		ui.Row().FocusGroup(ui.FocusHorizontal).Children(func() {
			ui.Button("Cut")
			ui.Button("Copy")
			ui.Button("Paste")
		})
	}
	view := func() { ui.Memo(part) }
	mp := newMemoPage()
	mp.draw(view)
	want := mp.output()
	for range 4 {
		mp.draw(view)
		if !reflect.DeepEqual(mp.output(), want) {
			t.Fatal("retaining a focus group changed its output or Tab stops")
		}
	}
	if runs != 1 {
		t.Fatalf("the cached group declared %d times", runs)
	}
	hits := mp.Surface.Hits()
	result := mp.page.Key(gfx.KeyEvent{Target: hits[0].ID, Key: gfx.KeyRight})
	if !result.Handled || result.Focus != hits[1].ID || !result.Activate.IsZero() {
		t.Fatal("the cached group's arrow did not move focus without activation")
	}
	if allocs := testing.AllocsPerRun(100, func() { mp.draw(view) }); allocs != 0 {
		t.Fatalf("retaining a focus group allocated %v times per paint", allocs)
	}
}

func TestMemoNestedFocusGroupSurvivesParentDeclarationAndRemoval(t *testing.T) {
	version, runs, show := 0, 0, true
	order := func(at int, key gfx.Key, count int) (int, bool) {
		if key == gfx.KeyDown {
			return count - 1, true
		}
		return 0, false
	}
	view := func() {
		ui.MemoOn(version, func() {
			if show {
				ui.Key("group")
				ui.Memo(func() {
					runs++
					ui.Row().FocusGroup(ui.FocusBoth).FocusOrder(order).Children(func() {
						ui.Button("First")
						ui.Button("Middle")
						ui.Button("Last")
					})
				})
			}
		})
	}
	mp := newMemoPage()
	for range 3 {
		mp.draw(view)
	}
	version++
	mp.draw(view)
	for range 3 {
		mp.draw(view)
	}
	if runs != 1 {
		t.Fatal("the unchanged child group redeclared with its parent")
	}
	hits := mp.Surface.Hits()
	first, last := hits[0].ID, hits[len(hits)-1].ID
	if result := mp.page.Key(gfx.KeyEvent{Target: first, Key: gfx.KeyDown}); result.Focus != last {
		t.Fatal("a fresh parent lost its retained child's custom FocusOrder")
	}
	show, version = false, version+1
	mp.draw(view)
	if result := mp.page.Key(gfx.KeyEvent{Target: first, Key: gfx.KeyDown}); result.Handled {
		t.Fatal("an unmounted group still handled its old members")
	}
	mp.page.Close()
}

func TestMemoFocusGroupNativeNavigationParity(t *testing.T) {
	for _, check := range []bool{false, true} {
		t.Run(map[bool]string{false: "Retained", true: "Check"}[check], func(t *testing.T) {
			m := &focusGroupModel{axis: ui.FocusHorizontal}
			d := openPageWith(t, ui.PageConfig{MemoCheck: check, View: func() {
				ui.Memo(func() { m.page() })
			}}, app.Config{})
			for range 3 {
				d.repaint()
			}
			d.click("copy")
			d.key(gfx.KeyRight)
			if d.Focused() != "paste" {
				t.Fatal("a cached group lost arrow navigation")
			}
			d.click("after")
			for range 3 {
				d.repaint()
			}
			if err := d.driver.Key(gfx.KeyTab, gfx.ModifierShift); err != nil {
				t.Fatal(err)
			}
			if d.Focused() != "Find" {
				t.Fatal("the text field lost its independent Tab stop")
			}
			if err := d.driver.Key(gfx.KeyTab, gfx.ModifierShift); err != nil {
				t.Fatal(err)
			}
			if d.Focused() != "paste" {
				t.Fatal("the retained group forgot its last Tab stop")
			}
		})
	}
}

func BenchmarkFocusGroupMemo(b *testing.B) {
	view := func() {
		ui.Memo(func() {
			ui.Row().FocusGroup(ui.FocusHorizontal).Children(func() {
				ui.Button("Cut")
				ui.Button("Copy")
				ui.Button("Paste")
			})
		})
	}
	mp := newMemoPage()
	for range 3 {
		mp.draw(view)
	}
	b.ReportAllocs()
	for b.Loop() {
		mp.draw(view)
	}
}
