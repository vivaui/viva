package ui_test

import (
	"reflect"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestMemoTableRetainsRoutesAndMovesCellGeometry(t *testing.T) {
	m := newChoosingTable(false)
	top, runs := float32(0), 0
	part := func() {
		runs++
		m.page()
	}
	view := func() {
		ui.Column().Children(func() {
			ui.Slot().Height(top)
			ui.Key("table")
			ui.Memo(part)
		})
	}
	mp := newMemoPage()
	for range 4 {
		mp.draw(view)
	}
	if runs != 1 {
		t.Fatal("an unchanged table was declared rather than retained")
	}
	cell, ok := m.state.CellRect(0, 0)
	if !ok {
		t.Fatal("the table did not expose its painted cell")
	}
	header, ok := m.state.HeaderRect(0)
	if !ok {
		t.Fatal("the table did not expose its header")
	}
	top = 40
	mp.draw(view)
	if runs != 1 {
		t.Fatal("moving a self-contained table redeclared it")
	}
	moved, _ := m.state.CellRect(0, 0)
	movedHeader, _ := m.state.HeaderRect(0)
	if moved != cell.Offset(0, top) || movedHeader != header.Offset(0, top) {
		t.Fatal("a cached table's public cell or header geometry did not move")
	}
	first := embeddedHitID(t, mp.Surface, "alpha")
	last := embeddedHitID(t, mp.Surface, "delta")
	if result := mp.page.Key(gfx.KeyEvent{Target: first, Key: gfx.KeyEnd}); !result.Handled || result.Focus != last {
		t.Fatal("a cached table lost End navigation")
	}
	mp.draw(view)
	mp.draw(view)
	before := runs
	if allocs := testing.AllocsPerRun(100, func() { mp.draw(view) }); allocs != 0 {
		t.Fatalf("retaining a table allocated %v times", allocs)
	}
	if runs != before {
		t.Fatal("a table with no pending selection change kept redeclaring")
	}
	mp.page.Close()
	if _, ok := m.state.CellRect(0, 0); ok {
		t.Fatal("closing a table retained its cell geometry")
	}
	if result := mp.page.Key(gfx.KeyEvent{Target: first, Key: gfx.KeyDown}); result.Handled {
		t.Fatal("closing a table retained its old keyboard route")
	}
}

func TestMemoTableWindowSelectionAndSortParity(t *testing.T) {
	for _, check := range []bool{false, true} {
		t.Run(map[bool]string{false: "Retained", true: "Check"}[check], func(t *testing.T) {
			m := newChoosingTable(true)
			d := openPageWith(t, ui.PageConfig{MemoCheck: check, View: func() {
				ui.Memo(func() { m.page() })
			}}, app.Config{})
			for range 4 {
				d.repaint()
			}
			d.click("beta")
			d.keyWith(gfx.KeyDown, gfx.ModifierShift)
			if !m.has(1, 2) || d.Focused() != "gamma" {
				t.Fatal("a retained table lost its Shift range selection")
			}
			d.click("Host")
			if column, descending, ok := m.state.Sort(); !ok || column != 0 || descending {
				t.Fatal("a cached table header did not sort")
			}
			d.key(gfx.KeySpace)
			if _, descending, ok := m.state.Sort(); !ok || !descending {
				t.Fatal("a cached table's sortable header lost keyboard activation")
			}
		})
	}
}

func TestMemoTableRerunParentAndUnmount(t *testing.T) {
	m := newChoosingTable(false)
	version, childRuns, show := 0, 0, true
	view := func() {
		ui.MemoOn(version, func() {
			if show {
				ui.Key("table")
				ui.Memo(func() {
					childRuns++
					m.page()
				})
			}
		})
	}
	mp := newMemoPage()
	for range 4 {
		mp.draw(view)
	}
	want := mp.output()
	version++
	mp.draw(view)
	mp.draw(view)
	if childRuns != 1 || !reflect.DeepEqual(mp.output(), want) {
		t.Fatal("a fresh parent lost or redeclared its unchanged table")
	}
	first := embeddedHitID(t, mp.Surface, "alpha")
	show, version = false, version+1
	mp.draw(view)
	if result := mp.page.Key(gfx.KeyEvent{Target: first, Key: gfx.KeyDown}); result.Handled {
		t.Fatal("an unmounted table still handled its previous row")
	}
}

func BenchmarkTableMemo(b *testing.B) {
	m := newChoosingTable(false)
	mp := newMemoPage()
	view := func() { ui.Memo(func() { m.page() }) }
	for range 3 {
		mp.draw(view)
	}
	b.ReportAllocs()
	for b.Loop() {
		mp.draw(view)
	}
}
