package ui_test

import (
	"reflect"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestMemoTreeRetainsKeyboardRoutesAndRows(t *testing.T) {
	m := newTreeModel([]folder{{Name: "Folder", open: true, files: []string{"One", "Two"}}})
	version, runs, show := 0, 0, true
	tree := func() {
		runs++
		ui.Tree(&m.state, len(m.Visible), m.Label, nil).Width(300).Height(200)
	}
	part := func() {
		if show {
			ui.Key("tree")
			ui.Memo(tree)
		}
	}
	view := func() { ui.MemoOn(version, part) }
	mp := newMemoPage()
	for range 6 {
		mp.draw(view)
	}
	want := mp.output()
	before := runs
	version++
	mp.draw(view)
	for range 4 {
		mp.draw(view)
	}
	if runs != before || !reflect.DeepEqual(mp.output(), want) {
		t.Fatal("a fresh parent lost its unchanged child's tree rows or redeclared them")
	}
	first, last := m.state.RowID(0), m.state.RowID(2)
	if result := mp.page.Key(gfx.KeyEvent{Target: first, Key: gfx.KeyEnd}); !result.Handled || result.Focus != last {
		t.Fatal("a cached tree lost End navigation")
	}
	if result := mp.page.Key(gfx.KeyEvent{Target: first, Key: gfx.KeyLeft}); result.Activate != m.state.DisclosureID(0) {
		t.Fatal("a cached tree handed its collapse key to a plain list")
	}
	if allocs := testing.AllocsPerRun(100, func() { mp.draw(view) }); allocs != 0 {
		t.Fatalf("retaining a tree allocated %v times", allocs)
	}
	show, version = false, version+1
	mp.draw(view)
	if result := mp.page.Key(gfx.KeyEvent{Target: first, Key: gfx.KeyDown}); result.Handled {
		t.Fatal("an unmounted tree still handled its former row")
	}
	if !m.state.RowID(0).IsZero() || m.state.Scroll != nil {
		t.Fatal("an unmounted tree retained its row or scroll routing")
	}
	mp.page.Close()
}

func TestMemoTreeClickAndBranchParity(t *testing.T) {
	for _, check := range []bool{false, true} {
		t.Run(map[bool]string{false: "Retained", true: "Check"}[check], func(t *testing.T) {
			m := newTreeModel([]folder{{Name: "Folder", open: true, files: []string{"One", "Two"}}})
			d := openPageWith(t, ui.PageConfig{MemoCheck: check, View: func() {
				// The part fills the page, as the page it holds does.
				ui.MemoOn(m.folders[0].open, m.page).Fill()
			}}, app.Config{})
			for range 4 {
				d.repaint()
			}
			d.click("One")
			if m.opened != "One" {
				t.Fatal("a cached tree row did not deliver its click")
			}
			d.click("Folder")
			d.key(gfx.KeyLeft)
			if m.folders[0].open || len(m.Visible) != 1 {
				t.Fatal("a cached tree's Left key did not collapse its branch")
			}
			d.key(gfx.KeyRight)
			if !m.folders[0].open || len(m.Visible) != 3 {
				t.Fatal("a retained branch could not open again")
			}
		})
	}
}

func TestMemoTreeLoadingContinuesAndReturnsToIdle(t *testing.T) {
	loading := true
	var state ui.TreeState
	state.Key = func(i int) int { return i }
	state.Node = func(i int) ui.TreeNode { return ui.TreeNode{Branch: true, Loading: loading} }
	label := func(i int) string { return "Folder" }
	runs := 0
	view := func() {
		ui.Memo(func() {
			runs++
			ui.Tree(&state, 1, label, nil).Width(200).Height(100)
		})
	}
	mp := newMemoPage()
	for range 4 {
		mp.draw(view)
		if _, ok := mp.Surface.NextFrame(); !ok {
			t.Fatal("a retained loading branch stopped requesting its next frame")
		}
	}
	loading = false
	mp.draw(view)
	before := runs
	for range 4 {
		mp.draw(view)
	}
	if runs != before {
		t.Fatal("a completed loading branch kept redeclaring")
	}
	if _, ok := mp.Surface.NextFrame(); ok {
		t.Fatal("a completed loading branch left the page repainting")
	}
}
