package base

import (
	"slices"

	"github.com/vivaui/viva/gfx"
)

// MenuEntry is a row of a menu as Arrange places it: one that its body declared, or
// one the arrangement makes, a submenu of others or a line.
type MenuEntry struct {
	Label       string
	Icon        gfx.Icon
	Destructive bool
	Separator   bool
	Submenu     bool
	Items       []MenuEntry // of a submenu

	row  MenuRow
	path []int // where body declared it; nil for one made since
}

// Declared reports whether body declared the row, which choosing it then chooses.
func (e MenuEntry) Declared() bool { return e.path != nil }

// menuProbe is a menu that only records what a body declares. The rows that are
// declared in it answer Clicked for the one that was chosen in the menu shown.
type menuProbe struct {
	path    []int // of the submenu the rows are in
	chosen  []int
	subs    map[int][]MenuRow
	entries map[int][]MenuEntry
	closes  *bool // set when the chosen row was asked with Clicked
}

// Arrange declares the rows of body in the order and the submenus that arrange gives
// them: a menu whose layout the user chooses is declared once, in its own order. body
// declares as it always does, and runs once more when a row of it is chosen, with
// Clicked true for that row. arrange gets every row, the ones of submenus included.
func (m *MenuItems) Arrange(body func(*MenuItems), arrange func([]MenuEntry) []MenuEntry) {
	m.place(body, arrange(m.probe(nil, new(bool), body)))
}

// probe declares body into a menu that is not shown and returns its rows.
func (m *MenuItems) probe(chosen []int, closes *bool, body func(*MenuItems)) []MenuEntry {
	return m.probeMenu(&menuProbe{chosen: chosen, closes: closes}, body)
}

func (m *MenuItems) probeMenu(probe *menuProbe, body func(*MenuItems)) []MenuEntry {
	child := &MenuItems{page: m.page, f: m.f, open: m.open, Anchor: -1, scope: m.scope, context: m.context, probing: probe, sub: -1}
	child.root = child
	body(child)
	entries := make([]MenuEntry, len(child.Items))
	for i, row := range child.Items {
		entries[i] = MenuEntry{
			Label: row.Label, Icon: row.icon, Destructive: row.destructive, Separator: row.Kind == MenuRowSeparator,
			Submenu: row.submenu, Items: probe.entries[i], row: row, path: append(slices.Clip(probe.path), i),
		}
	}
	return entries
}

// probeSub records the rows of a submenu of a menu that is not shown.
func (m *MenuItems) probeSub(i int, body func(*MenuItems)) {
	probe := m.probing
	if probe.entries == nil {
		probe.entries = map[int][]MenuEntry{}
	}
	probe.entries[i] = m.probeMenu(&menuProbe{path: append(slices.Clip(probe.path), i), chosen: probe.chosen, closes: probe.closes}, body)
}

// probedChoice reports whether row i of a menu that is not shown is the chosen one.
func (m *MenuItems) probedChoice(i int) bool {
	chosen, path := m.probing.chosen, m.probing.path
	return len(chosen) == len(path)+1 && chosen[len(path)] == i && slices.Equal(chosen[:len(path)], path)
}

// place declares arranged rows.
func (m *MenuItems) place(body func(*MenuItems), entries []MenuEntry) {
	for _, entry := range entries {
		if entry.Separator {
			m.Separator()
			continue
		}
		if entry.Submenu || entry.Items != nil {
			item := m.Sub(entry.Label, func(sub *MenuItems) { sub.place(body, entry.Items) })
			row := &m.Items[item.i]
			row.icon, row.destructive, row.disabled = entry.Icon, entry.Destructive, entry.row.disabled
			continue
		}
		row := entry.row
		row.Label, row.icon, row.destructive = entry.Label, entry.Icon, entry.Destructive
		m.Items = append(m.Items, row)
		i := len(m.Items) - 1
		canvas := m.f.Surface
		if !entry.Declared() || row.Kind != MenuRowItem || row.disabled || canvas == nil || !canvas.Clicked(m.scope.At(MenuRowsPart+i)) {
			continue
		}
		closes := false
		m.probe(entry.path, &closes, body)
		if closes {
			*m.open = false
		}
	}
}
