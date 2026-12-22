package ui_test

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
	"github.com/vivaui/viva/ui"
)

func newSelectingTree() (*treeModel, *ui.Selection) {
	m := newTreeModel([]folder{
		{Name: "etc", open: true, files: []string{"hosts", "passwd"}},
		{Name: "var", open: true, files: []string{"log"}},
	})
	var chosen ui.Selection
	m.state.Selection = &chosen
	m.state.Selectable = func(i int) bool { return m.Visible[i].file >= 0 }
	return m, &chosen
}

func treeRowKey(m *treeModel, i int) int { return m.state.Key(i) }

func treeHas(chosen *ui.Selection, keys ...int) bool {
	if chosen.Len() != len(keys) {
		return false
	}
	for _, k := range keys {
		if !chosen.Has(k) {
			return false
		}
	}
	return true
}

// Shift-click extends from the anchor and Primary-click toggles, skipping rows
// Selectable refuses; Changed reports each change.
func TestTreeModifierClicksAndSelectable(t *testing.T) {
	m, chosen := newSelectingTree()
	d := openPage(t, m.page)
	hosts, passwd, log := treeRowKey(m, 1), treeRowKey(m, 2), treeRowKey(m, 4)
	d.click("hosts")
	if !treeHas(chosen, hosts) || m.state.Selected() != 1 {
		t.Fatalf("click hosts: chosen %d, selected %d", chosen.Len(), m.state.Selected())
	}
	d.withModifier(gfx.KeyShiftLeft, func() { d.click("passwd") })
	if !treeHas(chosen, hosts, passwd) || m.state.Selected() != 2 {
		t.Fatalf("Shift-click passwd: chosen %d, selected %d", chosen.Len(), m.state.Selected())
	}
	// The folder row between passwd and log is skipped by the range.
	d.withModifier(gfx.KeyShiftLeft, func() { d.click("log") })
	if !treeHas(chosen, hosts, passwd, log) {
		t.Fatalf("Shift-click across a folder: %d chosen", chosen.Len())
	}
	// Primary-clicking a choice removes or adds it.
	d.withModifier(primaryKey(), func() { d.click("passwd") })
	if !treeHas(chosen, hosts, log) {
		t.Fatalf("Primary-click passwd off: %d chosen", chosen.Len())
	}
	d.withModifier(primaryKey(), func() { d.click("passwd") })
	if !treeHas(chosen, hosts, passwd, log) {
		t.Fatalf("Primary-click passwd on: %d chosen", chosen.Len())
	}
	// A folder click moves the current row without changing the choice.
	d.click("etc")
	if !treeHas(chosen, hosts, passwd, log) || m.state.Selected() != 0 {
		t.Fatalf("click folder: chosen %d, selected %d", chosen.Len(), m.state.Selected())
	}
	// A click on a selectable row alone chooses it again.
	d.click("log")
	if !treeHas(chosen, log) || m.state.Selected() != 4 {
		t.Fatalf("plain click: chosen %d, selected %d", chosen.Len(), m.state.Selected())
	}
}

// Shift with the arrows extends, Primary moves without choosing, and Primary+A
// chooses every selectable row.
func TestTreeKeysExtendAndSelectAll(t *testing.T) {
	m, chosen := newSelectingTree()
	d := openPage(t, m.page)
	hosts, passwd, log := treeRowKey(m, 1), treeRowKey(m, 2), treeRowKey(m, 4)
	d.click("hosts")
	d.keyWith(gfx.KeyDown, gfx.ModifierShift)
	if !treeHas(chosen, hosts, passwd) || d.Focused() != "passwd" {
		t.Fatalf("Shift+Down: chosen %d, focus %q", chosen.Len(), d.Focused())
	}
	d.keyWith(gfx.KeyDown, gfx.ModifierShift) // onto the folder: it is skipped
	if !treeHas(chosen, hosts, passwd) || d.Focused() != "var" {
		t.Fatalf("Shift+Down onto folder: chosen %d, focus %q", chosen.Len(), d.Focused())
	}
	d.keyWith(gfx.KeyDown, gfx.ModifierShift)
	if !treeHas(chosen, hosts, passwd, log) || d.Focused() != "log" {
		t.Fatalf("Shift+Down to log: chosen %d, focus %q", chosen.Len(), d.Focused())
	}
	d.keyWith(gfx.KeyUp, keymap.Primary)
	if !treeHas(chosen, hosts, passwd, log) || d.Focused() != "var" {
		t.Fatalf("Primary+Up moved the choice: chosen %d, focus %q", chosen.Len(), d.Focused())
	}
	d.key(gfx.KeyDown)
	if !treeHas(chosen, log) || d.Focused() != "log" {
		t.Fatalf("plain Down: chosen %d, focus %q", chosen.Len(), d.Focused())
	}
	if _, err := d.driver.ShortcutChord(keymap.Primary, 'a'); err != nil {
		t.Fatal(err)
	}
	if !treeHas(chosen, hosts, passwd, log) {
		t.Fatalf("Primary+A chose %d rows", chosen.Len())
	}
}

func TestTreeSelectAllKeepsPriorityOverHostShortcut(t *testing.T) {
	m, chosen := newSelectingTree()
	calls := 0
	d := openPageWith(t, ui.PageConfig{View: m.page}, app.Config{
		OnShortcut: func(event gfx.KeyEvent) gfx.EventResult {
			if event.Modifiers == keymap.Primary && event.Text == "a" {
				calls++
				return gfx.EventResult{Handled: true}
			}
			return gfx.EventResult{}
		},
	})
	d.click("hosts")
	if handled, err := d.driver.ShortcutChord(keymap.Primary, 'a'); !handled || err != nil {
		t.Fatalf("tree Primary+A: handled=%v err=%v", handled, err)
	}
	if calls != 0 {
		t.Fatalf("host shortcut ran %d times, want tree routing to run first", calls)
	}
	if chosen.Len() != 3 {
		t.Fatalf("tree Primary+A chose %d of 3 selectable rows", chosen.Len())
	}
}

// Selecting several rows paints without allocating.
func TestTreeSelectionRepaintAllocates(t *testing.T) {
	m, _ := newSelectingTree()
	d := openPage(t, m.page)
	d.click("hosts")
	if allocs := testing.AllocsPerRun(100, d.repaint); allocs != 0 {
		t.Fatalf("%v allocations a repaint", allocs)
	}
}

func BenchmarkTreeSelection(b *testing.B) {
	folders := make([]folder, 500)
	for i := range folders {
		folders[i] = folder{Name: "f", open: i%2 == 0, files: []string{"a", "b"}}
	}
	m := newTreeModel(folders)
	var chosen ui.Selection
	m.state.Selection = &chosen
	m.state.Selectable = func(i int) bool { return m.Visible[i].file >= 0 }
	for i := range folders {
		chosen.Add(treeRowKey(m, i))
	}
	m.state.Node = func(i int) ui.TreeNode {
		node := m.Node(i)
		node.Selected = chosen.Has(treeRowKey(m, i))
		return node
	}
	page, canvas := ui.NewPage(ui.PageConfig{Theme: &pageTheme}), benchCanvas()
	view := m.page
	b.ReportAllocs()
	for b.Loop() {
		drawPage(page, canvas, view)
	}
}
