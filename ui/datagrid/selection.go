package datagrid

import (
	"maps"
	"slices"
)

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

// Area is the cells an action applies to, as rectangles that do not overlap: one for
// a block, and several for rows, columns or cells picked apart from each other.
type Area []Range

// Cells is how many cells the area holds.
func (a Area) Cells() int {
	count := 0
	for _, r := range a {
		count += r.Cells()
	}
	return count
}

// Each calls visit with every cell, a rectangle at a time and row by row in each,
// until it returns false.
func (a Area) Each(visit func(Cell) bool) {
	for _, r := range a {
		for row := r.From.Row; row <= r.To.Row; row++ {
			for column := r.From.Column; column <= r.To.Column; column++ {
				if !visit(Cell{row, column}) {
					return
				}
			}
		}
	}
}

// Block is the rows and columns of the area in order, when it holds every cell where
// one of the rows meets one of the columns: what a table of values can be made of.
// Cells picked freely may not, and then it reports false.
func (a Area) Block() (rows, columns []int, ok bool) {
	inRows, inColumns := map[int]bool{}, map[int]bool{}
	for _, r := range a {
		for row := r.From.Row; row <= r.To.Row; row++ {
			inRows[row] = true
		}
		for column := r.From.Column; column <= r.To.Column; column++ {
			inColumns[column] = true
		}
	}
	if len(inRows) == 0 || len(inRows)*len(inColumns) != a.Cells() {
		return nil, nil, false
	}
	return slices.Sorted(maps.Keys(inRows)), slices.Sorted(maps.Keys(inColumns)), true
}

// Selection is what the user has selected: a rectangle, or else whole rows, whole
// columns, or cells picked one by one. The anchor of a rectangle is the corner a press
// or a key began it at, and the focus the corner a drag or Shift moves.
type Selection struct {
	anchor, focus Cell
	set           bool // the rectangle from anchor to focus is selected

	cells         map[Cell]bool
	rows, columns map[int]bool

	// The row and the column Shift selects from, and whether there is one.
	rowAnchor, columnAnchor int
	fromRow, fromColumn     bool

	// The size of the grid, which a selection of rows or columns spans.
	height, width int
}

// Range is the selected rectangle, and false when there is none: rows, columns and
// cells picked one by one are not a range.
func (s *Selection) Range() (Range, bool) {
	return Range{
		From: Cell{min(s.anchor.Row, s.focus.Row), min(s.anchor.Column, s.focus.Column)},
		To:   Cell{max(s.anchor.Row, s.focus.Row), max(s.anchor.Column, s.focus.Column)},
	}, s.set
}

// Rows and Columns are the rows or the columns selected by their headings, in order.
func (s *Selection) Rows() []int    { return slices.Sorted(maps.Keys(s.rows)) }
func (s *Selection) Columns() []int { return slices.Sorted(maps.Keys(s.columns)) }

// HasRows reports whether rows are selected by their headings.
func (s *Selection) HasRows() bool { return len(s.rows) > 0 }

// Area is the selected cells, however they were selected.
func (s *Selection) Area() Area {
	switch {
	case s.set:
		selected, _ := s.Range()
		return Area{selected}
	case len(s.rows) > 0:
		var area Area
		for _, run := range runs(s.Rows()) {
			area = append(area, Range{Cell{run[0], 0}, Cell{run[1], s.width - 1}})
		}
		return area
	case len(s.columns) > 0:
		if s.height == 0 {
			return nil
		}
		var area Area
		for _, run := range runs(s.Columns()) {
			area = append(area, Range{Cell{0, run[0]}, Cell{s.height - 1, run[1]}})
		}
		return area
	}
	var area Area
	for _, cell := range slices.SortedFunc(maps.Keys(s.cells), func(a, b Cell) int {
		if a.Row != b.Row {
			return a.Row - b.Row
		}
		return a.Column - b.Column
	}) {
		area = append(area, Range{cell, cell})
	}
	return area
}

// runs is the first and last of each run of consecutive numbers in sorted.
func runs(sorted []int) [][2]int {
	var found [][2]int
	for _, n := range sorted {
		if last := len(found) - 1; last >= 0 && found[last][1] == n-1 {
			found[last][1] = n
		} else {
			found = append(found, [2]int{n, n})
		}
	}
	return found
}

// Contains reports whether a cell is selected.
func (s *Selection) Contains(cell Cell) bool {
	if s.set {
		selected, _ := s.Range()
		return selected.Contains(cell)
	}
	return s.cells[cell] || s.rows[cell.Row] || s.columns[cell.Column]
}

// Anchor and Focus are the corners the selection began at and was moved to.
func (s *Selection) Anchor() Cell { return s.anchor }
func (s *Selection) Focus() Cell  { return s.focus }

// Select selects one cell.
func (s *Selection) Select(cell Cell) {
	s.drop()
	s.anchor, s.focus, s.set = cell, cell, true
	s.fromRow = false
	s.columnAnchor, s.fromColumn = cell.Column, true
}

// Extend moves the focus to cell and leaves the anchor, or selects cell when
// nothing is selected.
func (s *Selection) Extend(cell Cell) {
	if !s.set && len(s.cells) == 0 {
		s.Select(cell)
		return
	}
	// Cells picked one by one leave the last of them to extend from.
	s.drop()
	s.focus, s.set = cell, true
}

// Toggle adds a cell to the selection, or takes it out. A rectangle becomes the cells
// in it, so one can be taken out of its middle.
func (s *Selection) Toggle(cell Cell) {
	cells := s.cells
	if cells == nil {
		cells = map[Cell]bool{}
	}
	if selected, ok := s.Range(); ok {
		Area{selected}.Each(func(cell Cell) bool {
			cells[cell] = true
			return true
		})
	}
	s.drop()
	if cells[cell] {
		delete(cells, cell)
	} else {
		cells[cell] = true
	}
	s.cells, s.anchor, s.focus = cells, cell, cell
	s.fromRow = false
	s.columnAnchor, s.fromColumn = cell.Column, true
}

// SelectColumn selects a column by its heading: alone, with toggle beside the columns
// already selected or out of them, and with extend all from the last one to it.
func (s *Selection) SelectColumn(column int, toggle, extend bool) {
	columns := s.columns
	first, last := column, column
	if extend = extend && s.fromColumn; extend {
		first, last = min(s.columnAnchor, column), max(s.columnAnchor, column)
	}
	s.drop()
	s.fromRow = false
	if columns == nil || !toggle && !extend {
		columns = map[int]bool{}
	}
	if toggle && !extend && columns[column] {
		delete(columns, column)
	} else {
		for i := first; i <= last; i++ {
			columns[i] = true
		}
	}
	s.columns = columns
	s.columnAnchor, s.fromColumn = column, true
}

// SelectRows selects whole rows and nothing else.
func (s *Selection) SelectRows(rows ...int) {
	s.drop()
	s.rows = map[int]bool{}
	for _, row := range rows {
		s.rows[row] = true
	}
	s.fromRow = len(rows) > 0
	if s.fromRow {
		s.rowAnchor = rows[0]
	}
}

// drop leaves nothing selected, and the anchors where they are.
func (s *Selection) drop() { s.set, s.cells, s.rows, s.columns = false, nil, nil, nil }

// Clear drops the selection.
func (s *Selection) Clear() { *s = Selection{height: s.height, width: s.width} }

// clamp keeps the selection inside a grid of rows and columns.
func (s *Selection) clamp(rows, columns int) {
	s.height, s.width = max(rows, 0), max(columns, 0)
	if s.set && (rows <= 0 || columns <= 0) {
		s.Clear()
		return
	}
	if s.set {
		for _, cell := range []*Cell{&s.anchor, &s.focus} {
			cell.Row = min(max(cell.Row, 0), rows-1)
			cell.Column = min(max(cell.Column, 0), columns-1)
		}
	}
	maps.DeleteFunc(s.cells, func(cell Cell, _ bool) bool { return cell.Row >= rows || cell.Column >= columns })
	maps.DeleteFunc(s.rows, func(row int, _ bool) bool { return row >= rows })
	maps.DeleteFunc(s.columns, func(column int, _ bool) bool { return column >= columns })
}

// rowDrag is a selection of rows being dragged down or up their headings: the rows
// from the one pressed to the one under the pointer are added to those selected
// before, or taken out of them.
type rowDrag struct {
	before map[int]bool
	from   int
	remove bool
}

// pressRow begins a selection of rows at a heading.
func (s *Selection) pressRow(row int, toggle, extend bool) rowDrag {
	drag := rowDrag{from: row}
	switch {
	case toggle:
		drag.before, drag.remove = s.rows, s.rows[row]
	case extend && s.fromRow:
		drag.from = s.rowAnchor
	}
	s.dragRow(drag, row)
	return drag
}

func (s *Selection) dragRow(drag rowDrag, row int) {
	rows := maps.Clone(drag.before)
	if rows == nil {
		rows = map[int]bool{}
	}
	for i := min(drag.from, row); i <= max(drag.from, row); i++ {
		if drag.remove {
			delete(rows, i)
		} else {
			rows[i] = true
		}
	}
	s.drop()
	s.rows, s.rowAnchor, s.fromRow = rows, drag.from, true
}
