package base

import "github.com/vivaui/viva/gfx"

// GetLead is 1 when the table has a column of checkboxes in front of its columns.
func (t *TableDecl) GetLead() int { return t.lead }

// ToggleRow ticks a row that is not ticked and unticks one that is: it adds the
// row to the Selection or takes it out, as a Primary click on the row does, and
// makes it the selected row.
func (t *TableDecl) ToggleRow(id gfx.ID, row int) {
	if t.state.Selection == nil || t.state.checkDone == id {
		return
	}
	t.state.checkDone = id
	t.state.choice.toggle(t.state.choiceRows(), row)
	t.state.ticked = true
}

// ToggleAll chooses every row when some are not chosen, and none when all are.
func (t *TableDecl) ToggleAll(id gfx.ID) {
	sel := t.state.Selection
	if sel == nil || t.state.checkDone == id {
		return
	}
	t.state.checkDone = id
	if t.AllChecked() {
		sel.Clear()
	} else {
		t.state.choice.selectAll(t.state.choiceRows())
	}
	t.state.ticked = true
}

// AllChecked reports whether the table has rows and every one is chosen: the
// Selection holds as many keys as there are rows. The keys of a table's Selection
// are its row numbers, and the application takes the ones of rows that are gone out.
func (t *TableDecl) AllChecked() bool {
	sel := t.state.Selection
	return sel != nil && t.rows > 0 && sel.Len() >= t.rows
}

// SomeChecked reports whether any row is chosen.
func (t *TableDecl) SomeChecked() bool {
	return t.state.Selection != nil && t.state.Selection.Len() > 0
}

// checks is the scope of a table's checkboxes, inside the scope of its rows: the
// header's is item 0 and the checkbox of row r is item r+1.
func checks(canvas *gfx.Canvas, rows gfx.Scope) gfx.Scope {
	return canvas.Tree().Sub(rows, gfx.Index(1<<30))
}

// CheckID names the checkbox of a row.
func CheckID(canvas *gfx.Canvas, rows gfx.Scope, row int) gfx.ID {
	return checks(canvas, rows).At(row + 1)
}

// HeaderCheckID names the checkbox of the header.
func HeaderCheckID(canvas *gfx.Canvas, rows gfx.Scope) gfx.ID {
	return checks(canvas, rows).At(0)
}

// applyCheckClick applies the click this paint is delivering, when it is on one of
// the table's checkboxes, as the declaration reads the click on a row. The rows
// that can have been clicked are the ones the last paint put on screen.
func (f *Frame) applyCheckClick(t *TableDecl) {
	if f.Surface == nil {
		return
	}
	id, ok := f.Surface.ClickTarget()
	if !ok || id.IsZero() {
		return
	}
	if id == HeaderCheckID(f.Surface, t.spec.Rows) {
		t.ToggleAll(id)
		return
	}
	for row := int(t.state.rowFirst); row < int(t.state.rowEnd); row++ {
		if id == CheckID(f.Surface, t.spec.Rows, row) {
			t.ToggleRow(id, row)
			return
		}
	}
}
