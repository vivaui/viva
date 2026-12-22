package base

import (
	"math"
	"runtime"
	"strings"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
)

// rowChoice is the choice of rows a List and a Table share: the row the keys are
// on and, in one that lets the user choose several (a Selection), where a Shift
// range starts and how far the last one reached. Both widgets keep one, so a click,
// a Shift or Primary click, the keys that move and Primary+A choose the same way in
// either, as the platform's own lists and tables do.
type rowChoice struct {
	selected int32 // 1 + the row the keys are on, or 0
	anchor   int32 // 1 + the row a Shift range starts at, or 0
	span     int32 // where the last Shift range ended, from the anchor
}

// choiceRows is what a choice is made over in one paint: how many rows, the
// Selection when several can be chosen, how a row is keyed in it (nil: by its
// index) and which rows head a section and are never chosen (nil: none).
type choiceRows struct {
	n          int
	selection  *Selection
	key        func(int) int
	header     func(int) bool
	selectable func(int) bool
}

// rowKey is row i's key given a Key function: its index without one. A key
// outside 0 to 2^31-1 panics: gfx.Index names every such number as it names item
// 0, so those rows would share one identity and a click on any of them would
// reach them all.
func rowKey(key func(int) int, i int) int {
	if key != nil {
		i = key(i)
	}
	if uint(i) > math.MaxInt32 {
		panic("ui: a row's key is outside 0 to 2^31-1, the numbers gfx.Index names; give ListState.Key the items' numbers, not hashes")
	}
	return i
}

func (rows choiceRows) keyOf(i int) int { return rowKey(rows.key, i) }

func (rows choiceRows) isHeader(i int) bool {
	return rows.header != nil && i >= 0 && i < rows.n && rows.header(i)
}

// canSelect reports whether row i may be chosen in a Selection: it is in range,
// is not a header, and its widget allows selecting it.
func (rows choiceRows) canSelect(i int) bool {
	if i < 0 || i >= rows.n || rows.isHeader(i) {
		return false
	}
	return rows.selectable == nil || rows.selectable(i)
}

// Selected is the row the keys are on, or -1.
func (c *rowChoice) Selected() int { return int(c.selected) - 1 }

// clamp forgets a row and an anchor past the last of n rows.
func (c *rowChoice) clamp(n int) {
	if int(c.selected) > n {
		c.selected = 0
	}
	if int(c.anchor) > n {
		c.anchor = 0
	}
}

// set makes row the one the keys are on and where a Shift range starts, as the
// program asks; a negative row clears it. Setting the row it is on already
// changes nothing, so an application that hands the widget its own idea of the
// row every paint does not lose the anchor of the range the user is making.
func (c *rowChoice) set(row int) {
	selected := int32(max(row, -1) + 1)
	if selected == c.selected {
		return
	}
	c.selected = selected
	c.anchor, c.span = selected, 0
}

// chosen reports whether row is in the choice: in the Selection when there is
// one, else the row the keys are on.
func (c *rowChoice) chosen(rows choiceRows, row int) bool {
	if row < 0 || row >= rows.n {
		return false
	}
	if rows.selection != nil {
		return rows.selection.Has(rows.keyOf(row))
	}
	return c.Selected() == row
}

// choose makes row the choice, alone, and reports whether that changed anything
// the user would see as their choice.
func (c *rowChoice) choose(rows choiceRows, row int) bool {
	changed := false
	if sel := rows.selection; sel != nil {
		if !rows.canSelect(row) {
			out := c.lead(row)
			c.anchor, c.span = int32(row+1), 0
			return out
		}
		k := rows.keyOf(row)
		if sel.Len() != 1 || !sel.Has(k) {
			sel.Clear()
			sel.Add(k)
			changed = true
		}
	}
	if c.Selected() != row {
		c.selected = int32(row + 1)
		changed = true
	}
	c.anchor, c.span = int32(row+1), 0
	return changed
}

// toggle adds row to the Selection or takes it out, and makes it the row the keys
// are on and where the next Shift range starts. It always changes the choice.
func (c *rowChoice) toggle(rows choiceRows, row int) bool {
	if !rows.canSelect(row) {
		return false
	}
	k := rows.keyOf(row)
	rows.selection.set(k, !rows.selection.Has(k))
	c.selected = int32(row + 1)
	c.anchor, c.span = int32(row+1), 0
	return true
}

// extend chooses the rows from the anchor to row, as Shift does: on macOS in
// place of those the last Shift range chose, elsewhere in place of all others
// unless keep (Primary held with Shift). Without a Selection, or without an
// anchor, it chooses row alone, as Shift with a key does in a list that chooses
// one row.
func (c *rowChoice) extend(rows choiceRows, row int, keep bool) bool {
	sel := rows.selection
	pivot := int(c.anchor) - 1
	if sel == nil || pivot < 0 || pivot >= rows.n {
		return c.choose(rows, row)
	}
	lo, hi := min(pivot, row), max(pivot, row)
	changed := false
	if runtime.GOOS == "darwin" {
		last := min(max(pivot+int(c.span), 0), rows.n-1)
		for j := min(pivot, last); j <= max(pivot, last); j++ {
			if (j < lo || j > hi) && rows.canSelect(j) && sel.set(rows.keyOf(j), false) {
				changed = true
			}
		}
	} else if !keep {
		in := 0
		for j := lo; j <= hi; j++ {
			if rows.canSelect(j) && sel.Has(rows.keyOf(j)) {
				in++
			}
		}
		if sel.Len() > in {
			sel.Clear()
			changed = true
		}
	}
	for j := lo; j <= hi; j++ {
		if rows.canSelect(j) && sel.set(rows.keyOf(j), true) {
			changed = true
		}
	}
	c.span = int32(row - pivot)
	return c.lead(row) || changed
}

// lead makes row the one the keys move from, without choosing it.
func (c *rowChoice) lead(row int) bool {
	if c.Selected() == row {
		return false
	}
	c.selected = int32(row + 1)
	return true
}

// selectAll chooses every row, and reports whether that changed the choice.
func (c *rowChoice) selectAll(rows choiceRows) bool {
	changed := false
	for i := 0; i < rows.n; i++ {
		if rows.canSelect(i) && rows.selection.set(rows.keyOf(i), true) {
			changed = true
		}
	}
	return changed
}

// click chooses row as a click with modifiers does: alone, or, in a choice of
// several, extending from the anchor with Shift (keeping the rest with Primary as
// well, off macOS) or adding or taking out the row with Primary.
func (c *rowChoice) click(rows choiceRows, row int, modifiers gfx.Modifiers) bool {
	switch {
	case rows.selection == nil:
		return c.choose(rows, row)
	case !rows.canSelect(row):
		return c.choose(rows, row)
	case modifiers&gfx.ModifierShift != 0:
		return c.extend(rows, row, modifiers&keymap.Primary != 0)
	case modifiers&keymap.Primary != 0:
		return c.toggle(rows, row)
	}
	return c.choose(rows, row)
}

// rowMove is how a key moves the choice: choosing the row it reaches, extending
// from the anchor with Shift, or moving the keys' row without choosing with Primary
// in a choice of several.
type rowMove uint8

const (
	moveChoose rowMove = iota + 1
	moveExtend
	moveCursor
)

// moveOf says how event moves the choice, if it is a key that does.
func moveOf(event gfx.KeyEvent, multi bool) (rowMove, bool) {
	switch event.Modifiers {
	case 0:
		return moveChoose, true
	case gfx.ModifierShift:
		return moveExtend, true
	case keymap.Primary:
		if multi {
			return moveCursor, true
		}
	}
	return 0, false
}

// move moves the choice to target as how says, and reports whether it changed.
func (c *rowChoice) move(rows choiceRows, how rowMove, target int) bool {
	switch how {
	case moveExtend:
		return c.extend(rows, target, false)
	case moveCursor:
		return c.lead(target)
	}
	return c.choose(rows, target)
}

// isSelectAll reports whether event is Primary+A, which chooses every row of a
// choice of several.
func isSelectAll(event gfx.KeyEvent) bool {
	return event.Modifiers == keymap.Primary && strings.EqualFold(event.Text, "a")
}
