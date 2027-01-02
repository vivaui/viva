package datagrid

// Cell is a cell of the grid by its row and column in the Source.
type Cell struct{ Row, Column int }

// Range is a rectangle of cells, both corners included.
type Range struct{ From, To Cell }

// Rows and Columns are how many the range spans, and Cells how many it holds.
func (r Range) Rows() int    { return r.To.Row - r.From.Row + 1 }
func (r Range) Columns() int { return r.To.Column - r.From.Column + 1 }
func (r Range) Cells() int   { return r.Rows() * r.Columns() }

// Contains reports whether cell is in the range.
func (r Range) Contains(cell Cell) bool {
	return cell.Row >= r.From.Row && cell.Row <= r.To.Row && cell.Column >= r.From.Column && cell.Column <= r.To.Column
}

// Selection is the selected rectangle. The anchor is the corner a press or a key
// began it at, and the focus the corner a drag or Shift moves.
type Selection struct {
	anchor, focus Cell
	set           bool
}

// Range is the selected rectangle, and false when nothing is selected.
func (s *Selection) Range() (Range, bool) {
	return Range{
		From: Cell{min(s.anchor.Row, s.focus.Row), min(s.anchor.Column, s.focus.Column)},
		To:   Cell{max(s.anchor.Row, s.focus.Row), max(s.anchor.Column, s.focus.Column)},
	}, s.set
}

// Anchor and Focus are the corners the selection began at and was moved to.
func (s *Selection) Anchor() Cell { return s.anchor }
func (s *Selection) Focus() Cell  { return s.focus }

// Select selects one cell.
func (s *Selection) Select(cell Cell) { s.anchor, s.focus, s.set = cell, cell, true }

// Extend moves the focus to cell and leaves the anchor, or selects cell when
// nothing is selected.
func (s *Selection) Extend(cell Cell) {
	if !s.set {
		s.Select(cell)
		return
	}
	s.focus = cell
}

// Clear drops the selection.
func (s *Selection) Clear() { *s = Selection{} }

// clamp keeps the corners inside a grid of rows and columns.
func (s *Selection) clamp(rows, columns int) {
	if !s.set {
		return
	}
	if rows <= 0 || columns <= 0 {
		s.Clear()
		return
	}
	for _, cell := range []*Cell{&s.anchor, &s.focus} {
		cell.Row = min(max(cell.Row, 0), rows-1)
		cell.Column = min(max(cell.Column, 0), columns-1)
	}
}
