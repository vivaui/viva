package ui_test

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
	"github.com/vivaui/viva/ui"
)

// choosingTable is a table of four hosts the tests click, move through and press
// keys in, choosing several rows when multi is set.
type choosingTable struct {
	state   ui.TableState
	chosen  ui.Selection
	rows    ui.TableRows
	columns []ui.TableColumn
	changed int
	sorted  int // header clicks
}

func newChoosingTable(multi bool) *choosingTable {
	m := &choosingTable{
		rows:    ui.TableRows{{"alpha", "22"}, {"beta", "23"}, {"gamma", "24"}, {"delta", "25"}},
		columns: titledColumns(nil, []string{"Host", "Port"}, []bool{true, false}),
	}
	if multi {
		m.state.Selection = &m.chosen
	}
	return m
}

func (m *choosingTable) page() {
	table := ui.Table(&m.state, ui.TableSpec{Source: &m.rows, Columns: m.columns}).Label("Hosts").Width(400).Height(240)
	if column, ok := table.HeaderClicked(); ok {
		m.state.SortBy(column)
		m.sorted++
	}
	if m.state.Changed() {
		m.changed++
	}
}

func (m *choosingTable) has(rows ...int) bool {
	if m.chosen.Len() != len(rows) {
		return false
	}
	for _, row := range rows {
		if !m.chosen.Has(row) {
			return false
		}
	}
	return true
}

// keyWith presses key with modifiers held.
func (d *pageDriver) keyWith(key gfx.Key, modifiers gfx.Modifiers) {
	d.t.Helper()
	if err := d.driver.Key(key, modifiers); err != nil {
		d.t.Fatal(err)
	}
}

// Without a Selection a table chooses one row however it is clicked or moved:
// Shift and Primary change nothing about that, and Primary+A chooses nothing.
func TestTableSingleChoiceIgnoresRangeModifiers(t *testing.T) {
	m := newChoosingTable(false)
	d := openPage(t, m.page)
	d.click("alpha")
	d.withModifier(gfx.KeyShiftLeft, func() { d.click("gamma") })
	if m.state.Selected() != 2 || m.state.Chosen(0) || m.state.Chosen(1) || !m.state.Chosen(2) {
		t.Fatalf("Shift-click in a table of one choice: selected %d, alpha %v, beta %v", m.state.Selected(), m.state.Chosen(0), m.state.Chosen(1))
	}
	d.keyWith(gfx.KeyDown, gfx.ModifierShift)
	if m.state.Selected() != 3 || m.state.Chosen(2) || d.Focused() != "delta" {
		t.Fatalf("Shift+Down in a table of one choice: selected %d, gamma still chosen %v, focus %q", m.state.Selected(), m.state.Chosen(2), d.Focused())
	}
	if _, err := d.driver.ShortcutChord(keymap.Primary, 'a'); err != nil {
		t.Fatal(err)
	}
	if m.state.Selected() != 3 || m.state.Chosen(0) {
		t.Fatalf("Primary+A in a table of one choice chose rows: selected %d", m.state.Selected())
	}
}

// Shift-click chooses the rows from the anchor, the row last clicked without
// Shift, to the clicked one; Primary-click adds a row or takes it out and moves the
// anchor there; Changed reports each.
func TestTableModifierClicks(t *testing.T) {
	m := newChoosingTable(true)
	d := openPage(t, m.page)
	d.click("alpha")
	if !m.has(0) || m.state.Selected() != 0 || m.changed != 1 {
		t.Fatalf("click: chosen %d, selected %d, changed %d", m.chosen.Len(), m.state.Selected(), m.changed)
	}
	d.withModifier(gfx.KeyShiftLeft, func() { d.click("gamma") })
	if !m.has(0, 1, 2) || m.state.Selected() != 2 {
		t.Fatalf("Shift-click from alpha to gamma: %d chosen, selected %d", m.chosen.Len(), m.state.Selected())
	}
	// A Shift range is from the anchor whichever way it goes, and the new one
	// stands for the last.
	d.withModifier(gfx.KeyShiftLeft, func() { d.click("beta") })
	if !m.has(0, 1) || m.state.Selected() != 1 {
		t.Fatalf("Shift-click back to beta: %d chosen, selected %d", m.chosen.Len(), m.state.Selected())
	}
	d.withModifier(primaryKey(), func() { d.click("delta") })
	if !m.has(0, 1, 3) || m.state.Selected() != 3 {
		t.Fatalf("Primary-click on delta: %d chosen, selected %d", m.chosen.Len(), m.state.Selected())
	}
	d.withModifier(primaryKey(), func() { d.click("alpha") })
	if !m.has(1, 3) {
		t.Fatalf("Primary-click on a chosen row kept it: %d chosen", m.chosen.Len())
	}
	// The anchor is where the last Primary-click was.
	d.withModifier(gfx.KeyShiftLeft, func() { d.click("beta") })
	if !m.chosen.Has(0) || !m.chosen.Has(1) || m.chosen.Has(2) {
		t.Fatalf("Shift-click after a Primary-click on alpha did not range from alpha: %d chosen", m.chosen.Len())
	}
	d.click("gamma")
	if !m.has(2) || m.state.Selected() != 2 {
		t.Fatalf("a plain click did not choose gamma alone: %d chosen", m.chosen.Len())
	}
	if m.changed != 7 {
		t.Fatalf("Changed reported %d times for seven clicks that changed the choice", m.changed)
	}
}

// Shift with the arrows extends the choice from the anchor, Primary with them moves
// the keys without choosing, and Primary+A chooses every row.
func TestTableKeysExtendAndSelectAll(t *testing.T) {
	m := newChoosingTable(true)
	d := openPage(t, m.page)
	d.click("beta")
	d.keyWith(gfx.KeyDown, gfx.ModifierShift)
	d.keyWith(gfx.KeyDown, gfx.ModifierShift)
	if !m.has(1, 2, 3) || m.state.Selected() != 3 || d.Focused() != "delta" {
		t.Fatalf("Shift+Down twice from beta: %d chosen, selected %d, focus %q", m.chosen.Len(), m.state.Selected(), d.Focused())
	}
	d.keyWith(gfx.KeyUp, gfx.ModifierShift)
	if !m.has(1, 2) || m.state.Selected() != 2 {
		t.Fatalf("Shift+Up shrinks the range toward the anchor: %d chosen, selected %d", m.chosen.Len(), m.state.Selected())
	}
	d.keyWith(gfx.KeyUp, keymap.Primary)
	d.keyWith(gfx.KeyUp, keymap.Primary)
	if !m.has(1, 2) || m.state.Selected() != 0 || d.Focused() != "alpha" {
		t.Fatalf("Primary+Up moved the choice: %d chosen, selected %d, focus %q", m.chosen.Len(), m.state.Selected(), d.Focused())
	}
	d.key(gfx.KeyDown)
	if !m.has(1) || m.state.Selected() != 1 {
		t.Fatalf("a plain Down did not choose beta alone: %d chosen, selected %d", m.chosen.Len(), m.state.Selected())
	}
	changed := m.changed
	if _, err := d.driver.ShortcutChord(keymap.Primary, 'a'); err != nil {
		t.Fatal(err)
	}
	if !m.has(0, 1, 2, 3) || m.changed != changed+1 {
		t.Fatalf("Primary+A: %d chosen, changed %d (was %d)", m.chosen.Len(), m.changed, changed)
	}
}

func TestTableSelectAllKeepsPriorityOverHostShortcut(t *testing.T) {
	m := newChoosingTable(true)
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
	d.click("beta")
	if handled, err := d.driver.ShortcutChord(keymap.Primary, 'a'); !handled || err != nil {
		t.Fatalf("table Primary+A: handled=%v err=%v", handled, err)
	}
	if calls != 0 {
		t.Fatalf("host shortcut ran %d times, want table routing to run first", calls)
	}
	if !m.has(0, 1, 2, 3) {
		t.Fatalf("table Primary+A chose %d of %d rows", m.chosen.Len(), len(m.rows))
	}
}

// Space does not activate a row of a table that chooses several, which would
// choose it alone; Control+Space adds it or takes it out off macOS.
func TestTableSpaceKeepsTheChoice(t *testing.T) {
	m := newChoosingTable(true)
	d := openPage(t, m.page)
	d.click("alpha")
	d.withModifier(primaryKey(), func() { d.click("gamma") })
	d.key(gfx.KeySpace)
	if !m.has(0, 2) || m.state.Selected() != 2 {
		t.Fatalf("Space changed the choice: %d chosen, selected %d", m.chosen.Len(), m.state.Selected())
	}
	if primaryKey() == gfx.KeyMetaLeft {
		return // Control+Space is the input source switch on macOS
	}
	d.keyWith(gfx.KeySpace, gfx.ModifierControl)
	if !m.has(0) {
		t.Fatalf("Control+Space did not take gamma out: %d chosen", m.chosen.Len())
	}
}

// The rows are one stop of Tab: only the row the keys are on is reached by Tab,
// the others by the arrows.
func TestTableRowsAreOneTabStop(t *testing.T) {
	m := newChoosingTable(true)
	d := openPage(t, m.page)
	stops := func() (n int, label string) {
		for _, hit := range d.driver.Snapshot().Hits {
			if hit.Role == gfx.RoleOption && hit.Focusable && !hit.SkipTab {
				n++
				label = hit.Label
			}
		}
		return
	}
	if n, label := stops(); n != 1 || label != "alpha" {
		t.Fatalf("before a choice: %d rows reached by Tab (%q), want the first row only", n, label)
	}
	d.click("gamma")
	if n, label := stops(); n != 1 || label != "gamma" {
		t.Fatalf("after a click on gamma: %d rows reached by Tab (%q), want gamma only", n, label)
	}
}

// Assistive technology sees the rows as options of a list named by the element's
// Label, multi-selectable when the table has a Selection, each saying whether it is
// chosen; a sortable header says how it sorts, through ascending, descending and
// unsorted as it is clicked.
func TestTableAccessibility(t *testing.T) {
	find := func(nodes []app.AccessNode, role gfx.Role, label string) (app.AccessNode, bool) {
		for _, node := range nodes {
			if node.Role == role && node.Label == label {
				return node, true
			}
		}
		return app.AccessNode{}, false
	}
	for _, multi := range []bool{false, true} {
		m := newChoosingTable(multi)
		d := openPage(t, m.page)
		d.click("alpha")
		if multi {
			d.withModifier(primaryKey(), func() { d.click("gamma") })
		}
		nodes := d.driver.Accessibility()
		list, ok := find(nodes, gfx.RoleListBox, "Hosts")
		if !ok {
			t.Fatalf("multi %v: no list named Hosts in %d nodes", multi, len(nodes))
		}
		if list.MultiSelectable != multi {
			t.Fatalf("multi %v: the list is multi-selectable %v", multi, list.MultiSelectable)
		}
		for row, name := range []string{"alpha", "beta", "gamma", "delta"} {
			option, ok := find(nodes, gfx.RoleOption, name)
			if !ok {
				t.Fatalf("multi %v: no option for %s", multi, name)
			}
			if option.Selected != m.state.Chosen(row) {
				t.Fatalf("multi %v: %s reports selected %v, chosen %v", multi, name, option.Selected, m.state.Chosen(row))
			}
		}
		for clicks, want := range []gfx.SortDirection{gfx.SortNone, gfx.SortAscending, gfx.SortDescending, gfx.SortNone} {
			if clicks > 0 {
				d.click("Host")
			}
			header, ok := find(d.driver.Accessibility(), gfx.RoleColumnHeader, "Host")
			if !ok {
				t.Fatalf("multi %v: the sortable Host header is not a column header", multi)
			}
			if header.Sort != want {
				t.Fatalf("multi %v: after %d clicks the header reports %v, want %v", multi, clicks, header.Sort, want)
			}
		}
		if _, ok := find(d.driver.Accessibility(), gfx.RoleColumnHeader, "Port"); ok {
			t.Fatalf("multi %v: the Port column, not sortable, is a column header to press", multi)
		}
	}
}

// A sortable header is reached by Tab, and Enter or Space on it sorts by it, as a
// click does.
func TestTableHeaderSortsFromTheKeyboard(t *testing.T) {
	m := newChoosingTable(false)
	d := openPage(t, m.page)
	d.key(gfx.KeyTab)
	if d.Focused() != "Host" {
		t.Fatalf("Tab went to %q; the sortable header comes first", d.Focused())
	}
	d.key(gfx.KeyEnter)
	if column, descending, ok := m.state.Sort(); !ok || column != 0 || descending {
		t.Fatalf("Enter on the Host header: sort %d %v %v, want ascending by Host", column, descending, ok)
	}
	d.key(gfx.KeySpace)
	if _, descending, ok := m.state.Sort(); !ok || !descending {
		t.Fatalf("Space on the Host header: descending %v, ok %v", descending, ok)
	}
}
