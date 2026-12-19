package base

import (
	"math"
	"runtime"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
)

// TableSource is where a Table reads its rows from, a row at a time and only the
// rows that are on screen, so a table of ten thousand rows costs what the visible
// ones cost. Implement it on a pointer (or use *TableRows), because a value
// converted to an interface is boxed.
type TableSource interface {
	Len() int
	// Cell is the text of one cell. It is called for each visible cell once a frame.
	Cell(row, column int) string
}

// TableRowTinter is an optional extra a TableSource can implement to give an
// individual row a background colour, as a data grid marks a changed or an error
// row. A source that does not implement it paints exactly as before -- the
// interface is additive, so every existing TableSource keeps working. The bool is
// false when the row has no tint of its own. A row's own tint is painted under the
// row's state, so a selected or hovered row still shows its state on top.
type TableRowTinter interface {
	RowTint(row int) (gfx.Color, bool)
}

// TableRows is a TableSource for text that is already in memory.
type TableRows [][]string

func (t *TableRows) Len() int { return len(*t) }
func (t *TableRows) Cell(row, column int) string {
	if cells := (*t)[row]; column < len(cells) {
		return cells[column]
	}
	return ""
}

// TableSpec declares a Table.
type TableSpec struct {
	// Rows names the rows: row i is Rows.At(i). Header names the header cells of
	// the Sortable columns: column c is Header.At(). Header may be zero when
	// nothing is sortable.
	Rows, Header gfx.Scope
	// Columns are the columns, each with its Title, Width, Alignment and Sortable:
	// a column without a width (the last) takes what is left, and a table none of
	// whose columns has a width shares its width equally between them. A table none
	// of whose columns has a Title has no header row.
	Columns []style.TableColumn
	// HeaderTooltips are the hints of the header cells, one per column: the text a
	// tooltip shows while the pointer rests on that column's heading. A data grid
	// uses them to say what a column HOLDS -- its type and comment -- which the
	// title alone cannot. An empty string means no hint for that column, and a
	// table without this field behaves exactly as before. The hint rides the
	// heading's own hit, so it shows wherever a heading hit is declared.
	HeaderTooltips []string
	// FitHeadings widens each fixed-width column that is narrower than its
	// heading to the width the heading needs, so no heading is cut or ends in an
	// ellipsis, the page equivalent of fitting the component's headings. A
	// column that takes the remaining space (Width <= 0) and a column without a
	// heading keep their width. Headings are measured at the table's own font
	// size and cell padding, so a heading translated longer than a hand-written
	// width still fits. It applies to the preferred width and to painting.
	FitHeadings bool
	Source      TableSource
	// Checkboxes, in a table whose state has a Selection, gives it a leading column
	// with a checkbox for each row, ticked while the row is chosen, and one in the
	// header that chooses every row or none: the checkboxes show the Selection and
	// change it, as a Primary click on the row would, so a ticked row and a chosen
	// one are the same thing. Space ticks or unticks the row the keys are on. The
	// column is not one of Columns: the indexes of Source.Cell, Header and
	// TableState.SortBy stay those of Columns. A table without a Selection has no
	// column of checkboxes.
	Checkboxes bool
	// SelectAllLabel and SelectRowLabel are the accessible names of the header's
	// checkbox and of a row's, "Select all rows" and "Select row" when empty.
	SelectAllLabel, SelectRowLabel string
	// FilterLabel is the accessible name of a column's filter button, "Filter" when
	// empty; the column's title is its description.
	FilterLabel string
	// RowHeight is the height of every row, header included; zero takes the
	// theme's TableRowHeight and TableHeaderHeight.
	RowHeight float32
	// FontSize is the size of body and header text; zero takes the theme's
	// Metrics.FontSizeM.
	FontSize float32
	// CellPadding is the horizontal padding inside every cell; zero takes the
	// theme's Metrics.GapItem.
	CellPadding float32
	// Striped shades every second row.
	Striped bool
	// FrozenColumns pins the first columns that have explicit widths to the
	// table's left edge while the rest scroll under OffsetX: the vertical
	// identity rows keep, a header's sort hits keep their place in paint
	// order, and the horizontal scrollbar and drag mapping account for the
	// frozen width. Zero, the default, keeps every column moving with the
	// scroll, as tables always have; a table that does not scroll sideways
	// ignores it.
	FrozenColumns int
	// Scrollbar is the identity of the vertical bar a table that scrolls itself
	// draws under its columns; zero paints the bar without an action.
	Scrollbar gfx.ID
	// HorizontalScrollbar is the identity of the bar below the body when the
	// columns overflow their viewport; zero paints that bar without an action.
	HorizontalScrollbar gfx.ID
	// ScrollbarLabel names the vertical bar for assistive technology; empty is
	// "Table rows". HorizontalScrollbarLabel does the same for the horizontal
	// bar, whose default is "Table columns".
	ScrollbarLabel           string
	HorizontalScrollbarLabel string
	// ScrollbarSize is the bars' thickness; zero keeps the thin hover default.
	ScrollbarSize float32
	// ScrollbarGutter is the strip reserved beside or below the cells for an
	// overflowing bar; zero lets the bars sit over their edges. The columns lose
	// the width of a vertical gutter, and the rows the height of a horizontal one.
	ScrollbarGutter float32
	// HideHoverScrollbars hides the un-named vertical hover overlay for an
	// application that paints its own vertical bar beside the table. It does not
	// change scrollbar geometry, the horizontal overlay, scrolling, or any bar
	// with an explicit Scrollbar ID. The default paints the overlay as usual.
	HideHoverScrollbars bool
}

// tableRoute is a Table of the last paint that scrolls itself, and where: the
// page gives it the wheel and the keys that reach it.
type tableRoute struct {
	state      *TableState
	bounds     Rect
	Scrolls    bool
	sideways   bool
	root       int32 // the root of the tree the table is in: the page's or a panel's (frame.rootOf)
	bar        gfx.ID
	horizontal gfx.ID
}

// TableState is what a Table keeps between frames, in the application's state: the
// selected row, the sort, and, when the table has a height of its own, how far it is
// scrolled. The zero value is a table with nothing selected, unsorted, at the top.
type TableState struct {
	route *tableLifetime
	// Selection, when set, lets the user choose several rows, which it holds by
	// their indexes in Source, as a List's Selection does: a click chooses one,
	// Primary (Command on macOS, Control elsewhere) with a click adds a row or
	// takes it out, Shift with a click or the arrow keys chooses those from the
	// row last chosen, and Primary+A chooses all. On Linux and Windows Control
	// with the keys moves without choosing, and Control+Space adds the row there
	// or takes it out. Selected, set as well, is the row last chosen, where the
	// keys move from. The indexes are the rows' places in Source: an application
	// that reorders or removes rows moves or takes out the keys with them. Nil, the
	// default, chooses one row at a time.
	Selection *Selection

	// Scroll is the scroll position of a table with a height of its own (a Height,
	// Fill or Grow that is less than its rows need), and, when its explicit column
	// widths are wider than it, how far across it is scrolled. Give config.OnScroll
	// state.Wheel, or call it for the table under the pointer. A table in a
	// ScrollArea is as tall as its rows, as wide as its area makes it, and needs
	// none of it.
	Scroll ScrollState
	choice rowChoice // the selected row, and where a Shift range starts
	// changed is a selection the user made, reported by Changed in the paint
	// changedAt: the one a click is delivered in, or the one after a key.
	changed    bool
	changedAt  uint32
	sortColumn int32 // 1 + the column, or 0
	descending bool
	reveal     bool  // scroll the selected row into view at the next paint
	rows, page int32 // as of the last paint: how many rows, how many fit at once
	lead       int32 // 1 when the last paint had a column of checkboxes in front
	// ticked is whether the paint being declared applied a click on one of its
	// checkboxes, which the page reports through Changed.
	ticked bool
	// checkDone is the checkbox whose click this paint has already applied, so a
	// table painted in two passes (frozen columns) applies it once.
	checkDone gfx.ID
	// checkboxes is whether the last paint showed a column of checkboxes, so
	// Space ticks the row the keys are on.
	checkboxes bool
	// tabRows is the identities of the rows and checkboxes of the last paint, to
	// make them one stop of Tab. It keeps its capacity across frames.
	tabRows []gfx.ID
	// headerY and headerHeight are where the header was painted last, for HeaderRect.
	headerY, headerHeight float32
	rowFirst, rowEnd      int32     // the declared source rows: rowFirst <= i < rowEnd
	scope                 gfx.Scope // the rows' identities, to tell a key meant for the table
	// cellLefts are the painted columns' left edges and the last column's right
	// edge, and cellTop and cellRowHeight the first visible row's top and every
	// row's height, as of the last paint; see CellRect. They keep their
	// capacity across frames, so a warm table records them without allocating.
	cellLefts     []float32
	cellTop       float32
	cellRowHeight float32
}

// Selected is the selected row, or -1: in a table with a Selection, the row last
// chosen, where the keys move from.
func (s *TableState) Selected() int { return s.choice.Selected() }

// Chosen reports whether row is in the choice: in the Selection when the table has
// one, else the selected row.
func (s *TableState) Chosen(row int) bool { return s.choice.chosen(s.choiceRows(), row) }

// Changed reports whether the paint that declared the table delivered a choice the
// user made: a click on a row or a checkbox, a key that moved the selection or
// changed the Selection. It is true in the paint that delivers it, and in the one
// after a key between paints, and false again in the next, as ListState.Changed
// is. Select by the program does not set it.
func (s *TableState) Changed() bool { return s.changed }

// choiceRows is what the table's choice is made over, as of the last paint.
func (s *TableState) choiceRows() choiceRows {
	return choiceRows{n: int(s.rows), selection: s.Selection}
}

// markChanged records a choice the user made, reported by Changed in epoch.
func (s *TableState) markChanged(epoch uint32) { s.changed, s.changedAt = true, epoch }

// click chooses row as a click with modifiers does, reported by Changed in epoch.
func (s *TableState) click(row int, modifiers gfx.Modifiers, epoch uint32) {
	if s.choice.click(s.choiceRows(), row, modifiers) {
		s.markChanged(epoch)
	}
}

// Select makes row the selected row, where the keys move from and a Shift range
// starts; a negative row clears it. It leaves the Selection of a table that
// chooses several to the application, and selecting the row it is on already
// changes nothing.
func (s *TableState) Select(row int) { s.choice.set(row) }

// Sort is the sorted column and its direction; ok is false when nothing is sorted.
func (s *TableState) Sort() (column int, descending, ok bool) {
	return int(s.sortColumn) - 1, s.descending, s.sortColumn > 0
}

// SortBy is what a click on a column's header does: sort by it ascending, then
// descending when it is sorted ascending already, then leave the rows unsorted
// when it is sorted descending, as a native table's header and a data table's
// sorter cycle. The application orders its rows by what Sort says, and back in
// their own order when Sort says nothing is sorted.
func (s *TableState) SortBy(column int) {
	switch {
	case int(s.sortColumn) != column+1:
		s.sortColumn, s.descending = int32(column)+1, false
	case !s.descending:
		s.descending = true
	default:
		s.ClearSort()
	}
}

// ClearSort leaves no column sorted.
func (s *TableState) ClearSort() { s.sortColumn, s.descending = 0, false }

// GetSortDirection is how the header of column shows its sort to assistive
// technology, for the styled painting layer.
func (s *TableState) GetSortDirection(column int) gfx.SortDirection {
	switch {
	case int(s.sortColumn) != column+1:
		return gfx.SortNone
	case s.descending:
		return gfx.SortDescending
	}
	return gfx.SortAscending
}

// Wheel applies a scroll event to a table that scrolls itself; see ScrollState.Wheel.
func (s *TableState) Wheel(event gfx.ScrollEvent) gfx.EventResult { return s.Scroll.Wheel(event) }

// Key moves the selection when a row of the table has the keyboard: Up and Down by a
// row, PageUp and PageDown by what is on screen, Home and End to the first and last
// row. The new row is selected, takes the keyboard focus and is scrolled into view
// (in the table's own scroll position, or in the nearest ScrollArea around it). In a
// table with a Selection, Shift with those keys chooses the rows from the anchor,
// Primary moves without choosing, Control+Space (off macOS) adds the row the keys
// are on or takes it out, and Space does so in a table with Checkboxes. A page
// routes a declared Table its keys, and gives it Primary+A, which chooses every
// row; a host that paints a table without a page gives Key to Config.OnKey. It
// ignores every other key and any other focus, and reports Handled only for the
// keys it used.
func (s *TableState) Key(event gfx.KeyEvent) gfx.EventResult {
	result, _ := s.key(event)
	return result
}

// key is Key, and whether it changed the choice.
func (s *TableState) key(event gfx.KeyEvent) (gfx.EventResult, bool) {
	if s.rows == 0 {
		return gfx.EventResult{}, false
	}
	at, ok := event.Target.In(s.scope)
	if !ok || at < 0 || at >= int(s.rows) {
		return gfx.EventResult{}, false
	}
	rows := s.choiceRows()
	if rows.selection != nil && isSelectAll(event) {
		return gfx.EventResult{Handled: true, Repaint: true}, s.choice.selectAll(rows)
	}
	if event.Key == gfx.KeySpace && rows.selection != nil {
		toggles := s.checkboxes && event.Modifiers == 0 ||
			runtime.GOOS != "darwin" && event.Modifiers == gfx.ModifierControl
		if !toggles {
			// Not the row's activation, which would choose it alone.
			return gfx.EventResult{Handled: event.Modifiers == 0}, false
		}
		s.choice.toggle(rows, at)
		return s.focusRow(at), true
	}
	how, ok := moveOf(event, rows.selection != nil)
	if !ok {
		return gfx.EventResult{}, false
	}
	last, page := int(s.rows)-1, max(int(s.page)-1, 1)
	row := at
	switch event.Key {
	case gfx.KeyUp:
		row--
	case gfx.KeyDown:
		row++
	case gfx.KeyPageUp:
		row -= page
	case gfx.KeyPageDown:
		row += page
	case gfx.KeyHome:
		row = 0
	case gfx.KeyEnd:
		row = last
	default:
		return gfx.EventResult{}, false
	}
	row = min(max(row, 0), last)
	changed := s.choice.move(rows, how, row)
	return s.focusRow(row), changed
}

// focusRow is the result that gives row the keyboard focus, visibly, and scrolls
// it into view at the next paint.
func (s *TableState) focusRow(row int) gfx.EventResult {
	s.reveal = true
	return gfx.EventResult{Handled: true, Repaint: true, Focus: s.scope.At(row), FocusVisible: true}
}

// tableKey gives a key to the Table whose row has the keyboard: TableState.Key,
// for the tables of the last paint.
func (p *Page) tableKey(event gfx.KeyEvent) (gfx.EventResult, bool) {
	if event.Release {
		return gfx.EventResult{}, false
	}
	for i := range p.tables {
		state := p.tables[i].state
		if result, changed := state.key(event); result.Handled {
			if changed {
				state.markChanged(p.epoch + 1)
			}
			return result, true
		}
	}
	return gfx.EventResult{}, false
}

// tableType gives Primary+A, which a window offers as a shortcut, to the Table
// whose row has the keyboard.
func (p *Page) tableType(event gfx.KeyEvent) (gfx.EventResult, bool) {
	if !isSelectAll(event) {
		return gfx.EventResult{}, false
	}
	return p.tableKey(event)
}

type TableDecl struct {
	spec  TableSpec
	state *TableState
	rows  int
	// columns is the fitted copy of spec.Columns a FitHeadings table measures
	// and paints from. It keeps its capacity across frames, so a warm table
	// fits no heading into a new allocation.
	columns []style.TableColumn
	// lead is 1 when the table has a column of checkboxes in front of its Columns,
	// and userColumns the Columns the application declared, which spec.Columns
	// follows from with that column in front. withLead is the buffer it is built in.
	lead        int
	userColumns []style.TableColumn
	withLead    []style.TableColumn
	// even is a table none of whose columns has a width: its columns share its
	// width equally, the last taking what rounding leaves.
	even bool
	// titles are the columns' titles, in the order of the columns, for the header
	// row. It keeps its capacity across frames.
	titles []string
	// fontSize and foreground are the element's explicit text style: what the
	// recipe's spec default is replaced with when the element set one.
	fontSize      float32
	foreground    gfx.Color
	hasForeground bool
}

// Table adds a table painted by components.Table, with a header row of sortable
// column titles, rows that show selection and hover, and optional stripes. It is as
// wide as its container and as tall as its header and rows, so in a ScrollArea only
// the rows on screen are read and painted; given a smaller height it scrolls its
// rows under a fixed header, by state.Scroll.
//
// A table of explicit column widths wider than itself also scrolls left and
// right under its fixed header, the header riding along with its rows: the
// horizontal wheel, Shift with the wheel, or a horizontal scrollbar
// (HorizontalScrollbar) moves the columns, and state.Scroll reports how far
// across it is. FrozenColumns pins the first columns to the table's left edge
// while the rest scroll: the pinned band covers what passes under it, a rule
// at its right edge keeps the two apart, hits over the band still name the
// row and column under the pointer whatever the offset, and the horizontal
// scrollbar maps exactly the columns that move — MaxX reaches every scrolled
// pixel while the offset never moves the pinned ones. A table whose last
// column has no width keeps the layout it always had: the last column takes
// what is left, however narrow that is. A table inside a ScrollArea is never
// scrolled across by itself; the area owns its width, sideways or not.
//
//	tbl := f.Table(&state, ui.TableSpec{Rows: rows, Header: heads, Columns: cols, Source: &data})
//	if row, ok := tbl.RowClicked(); ok { state.Select(row) }
//	if col, ok := tbl.HeaderClicked(); ok { state.SortBy(col); data.Sort(state.Sort()) }
func (f *Frame) Table(state *TableState, spec TableSpec) Box {
	if len(spec.HeaderTooltips) != 0 {
		f.tooltips = true
		f.paintTooltipFn = (*Frame).paintTooltip
	}
	b := f.Box(kindTable)
	n := &f.Nodes[b.i]
	decls := &WidgetsOf(f).tables
	index := len(*decls)
	n.Aux = int32(index)
	rows := 0
	if spec.Source != nil {
		rows = max(spec.Source.Len(), 0)
	}
	decl := TableDecl{spec: spec, state: state, rows: rows, userColumns: spec.Columns}
	state.ticked, state.checkDone = false, gfx.ID{}
	// The choice is made over the rows of this paint: a click it delivers and the
	// keys before the next one see as many as the application declared.
	state.rows = int32(rows)
	state.choice.clamp(rows)
	if index < cap(*decls) {
		// Reuse the titles, and the fitted columns of a table that fits or shares,
		// of this table from the last paint even though the fit itself waits for
		// the element's FontSize in resolveTables.
		last := &(*decls)[:cap(*decls)][index]
		decl.titles, decl.withLead = last.titles, last.withLead
		if spec.FitHeadings || tableColumnsShare(spec.Columns) {
			decl.columns = last.columns
		}
	}
	*decls = append(*decls, decl)
	if spec.Checkboxes && state.Selection != nil {
		f.applyCheckClick(&(*decls)[index])
	}
	return b
}

// resolveTables reads the element-level text style into each table's declaration
// and fits the headings once the element's FontSize is known, before measurement.
func (f *Frame) resolveTables() {
	decls := &WidgetsOf(f).tables
	for i := range f.Nodes {
		n := &f.Nodes[i]
		if n.Kind != kindTable || int(n.Aux) >= len(*decls) {
			continue
		}
		decl := &(*decls)[n.Aux]
		decl.spec.Columns = decl.userColumns
		decl.fontSize = decl.spec.FontSize
		if n.FontSet {
			decl.fontSize = n.FontSize
		}
		if n.Flags&flagHasColor != 0 {
			decl.foreground, decl.hasForeground = n.Color, true
		}
		decl.titles = decl.titles[:0]
		for _, column := range decl.spec.Columns {
			decl.titles = append(decl.titles, column.Title)
		}
		if tableColumnsShare(decl.spec.Columns) {
			// Columns are shared out when the table's width is known (paintTable);
			// the declared ones are left as the application wrote them.
			decl.columns = append(decl.columns[:0], decl.spec.Columns...)
			decl.spec.Columns, decl.even = decl.columns, true
			decl.addLead()
			continue
		}
		if !decl.spec.FitHeadings || f.Surface == nil || len(decl.spec.Columns) == 0 {
			decl.addLead()
			continue
		}
		decl.columns = append(decl.columns[:0], decl.spec.Columns...)
		fitTableHeadings(f.Surface, f.Palette, decl.columns, decl.fontSize, decl.spec.CellPadding)
		decl.spec.Columns = decl.columns
		decl.addLead()
	}
}

// tableCheckWidth is the width of the column of checkboxes.
const tableCheckWidth = 40

// addLead puts the column of checkboxes in front of the columns and the title
// that goes with it in front of the titles, for a table given Checked.
func (t *TableDecl) addLead() {
	t.lead = 0
	if !t.spec.Checkboxes || t.state.Selection == nil {
		return
	}
	t.lead = 1
	t.withLead = append(t.withLead[:0], style.TableColumn{Width: tableCheckWidth, Alignment: style.TableAlignCenter})
	t.withLead = append(t.withLead, t.spec.Columns...)
	t.spec.Columns = t.withLead
	t.titles = append(t.titles, "")
	copy(t.titles[1:], t.titles)
	t.titles[0] = ""
}

// fitTableHeadings widens each fixed-width column of columns that is narrower
// than its heading to the width the heading needs, so no heading is cut or ends
// in an ellipsis. A column that takes the remaining space (Width <= 0) and a
// column without a heading keep their width. The heading is measured at the
// table's own font size and cell padding; a heading of a column too wide for
// the room left is still ellipsized.
func fitTableHeadings(canvas *gfx.Canvas, palette Theme, columns []style.TableColumn, fontSize, cellPadding float32) {
	size := fontSize
	if size <= 0 {
		size = palette.Metrics.FontSizeM
	}
	padding := cellPadding
	if padding <= 0 {
		padding = palette.Metrics.GapItem
	}
	for index := range columns {
		column := &columns[index]
		if column.Width <= 0 || column.Title == "" {
			continue
		}
		need := canvas.TextWidthWeight(column.Title, size, gfx.WeightMedium)
		inset := float32(0)
		if column.Alignment == style.TableAlignLeft {
			inset = max(column.Inset, 0) + max(column.EndInset, 0)
		}
		// A heading is measured to the pixel, so round it up: it must fit, not tie.
		column.Width = max(column.Width, float32(math.Ceil(float64(need)))+padding*2+inset)
	}
}

// RowClicked reports which row of a Table this paint is delivering a click on.
func (b Box) RowClicked() (int, bool) {
	n := b.N()
	if n.Kind != kindTable || b.f.Surface == nil {
		return 0, false
	}
	return b.f.Surface.ClickedIn(WidgetsOf(b.f).tables[n.Aux].spec.Rows)
}

// HeaderClicked reports which column header of a Table this paint is delivering a
// click on.
func (b Box) HeaderClicked() (int, bool) {
	n := b.N()
	if n.Kind != kindTable || b.f.Surface == nil {
		return 0, false
	}
	return b.f.Surface.ClickedIn(WidgetsOf(b.f).tables[n.Aux].spec.Header)
}

// FilterClicked reports which column's filter button this paint is delivering a
// press on (see TableColumn.Filterable): the index in Columns. The application opens
// its choice of what to show, anchored at TableState.HeaderRect.
func (b Box) FilterClicked() (int, bool) {
	n := b.N()
	if n.Kind != kindTable || b.f.Surface == nil {
		return 0, false
	}
	t := &WidgetsOf(b.f).tables[n.Aux]
	for column := t.lead; column < len(t.spec.Columns); column++ {
		if t.spec.Columns[column].Filterable && b.f.Surface.Clicked(FilterID(b.f.Surface, t.spec.Header, column-t.lead)) {
			return column - t.lead, true
		}
	}
	return 0, false
}

// FilterID names the filter button of a column, in a scope inside the header's.
func FilterID(canvas *gfx.Canvas, header gfx.Scope, column int) gfx.ID {
	return canvas.Tree().Sub(header, gfx.Index(1<<30)).At(column)
}

// measureTable: as wide as its fixed columns, as tall as its header and rows.
func (f *Frame) measureTable(n *Node) {
	t := &WidgetsOf(f).tables[n.Aux]
	var width float32
	for _, column := range t.spec.Columns {
		width += max(column.Width, 0)
	}
	n.Pref = [2]float32{width, t.headerHeight(f.Palette) + float32(t.rows)*t.rowHeight(f.Palette)}
}

// tableColumnsWidth is the total width a table's columns declare: the fixed
// widths of every column, zero for the flexible one that takes what is left.
func tableColumnsWidth(columns []style.TableColumn) float32 {
	width := float32(0)
	for _, column := range columns {
		width += max(column.Width, 0)
	}
	return width
}

// frozenColumnCount is how many leading columns a table with FrozenColumns
// count pins: the count itself, cut at the first column without a width of
// its own, which takes what is left and pins nothing after it.
func frozenColumnCount(columns []style.TableColumn, count int) int {
	if count <= 0 {
		return 0
	}
	frozen := min(count, len(columns))
	for index := 0; index < frozen; index++ {
		if columns[index].Width <= 0 {
			return index
		}
	}
	return frozen
}

// frozenColumnsWidth is the combined width of the columns a table freezes.
// Every one of them must declare an explicit width, so a flexible column ends
// the frozen band: it takes what is left and pins nothing. The count was cut
// at it already. Zero when the table pins nothing.
func frozenColumnsWidth(columns []style.TableColumn, count int) float32 {
	width := float32(0)
	for index := 0; index < count && index < len(columns); index++ {
		width += columns[index].Width
	}
	return width
}

// tableFrozenSeparator is how wide the rule at a frozen band's right edge is.
const tableFrozenSeparator = float32(2)

// scrollAncestor is the state and viewport of the ScrollArea nearest around element n.
func (f *Frame) ScrollAncestor(n *Node) (*ScrollState, Rect) {
	for p := n.Parent; p >= 0; p = f.Nodes[p].Parent {
		if ext := f.Nodes[p].Ext; ext != 0 && f.Exts[ext].scrollState != nil {
			return f.Exts[ext].scrollState, f.Nodes[p].Rect
		}
	}
	return nil, Rect{}
}

// paintTable paints the header, then the rows that are on screen, with the same
// components.Table calls an application would make by hand. A table as tall as its
// rows inside a clip (a ScrollArea) keeps its header at the top of what is visible
// while its rows scroll under it.
func (f *Frame) paintTable(n *Node) {
	t := &WidgetsOf(f).tables[n.Aux]
	r := n.Rect
	rowHeight, headerHeight := t.rowHeight(f.Palette), t.headerHeight(f.Palette)
	canvas := f.Surface
	body := Rect{X: r.X, Y: r.Y + headerHeight, Width: r.Width, Height: max(r.Height-headerHeight, 0)}
	content := float32(t.rows) * rowHeight
	gutter := max(t.spec.ScrollbarGutter, 0)
	// A table whose last column has no width keeps the layout it always had: the
	// last column takes what is left, however narrow that is. Only explicit widths
	// that do not fit move the whole grid across, with the header riding along —
	// and never inside a ScrollArea, whose viewport (sideways or not) owns the
	// table's width; such a table is only ever clipped.
	if t.even {
		// The columns after the column of checkboxes share what it leaves.
		room := r.Width - tableColumnsWidth(t.spec.Columns[:t.lead])
		share := float32(math.Floor(float64(room / float32(len(t.spec.Columns)-t.lead))))
		for i := t.lead; i < len(t.spec.Columns)-1; i++ {
			t.spec.Columns[i].Width = share
		}
	}
	declaredWidth := tableColumnsWidth(t.spec.Columns)
	flexibleLast := len(t.spec.Columns) == 0 || t.spec.Columns[len(t.spec.Columns)-1].Width <= 0
	selfContained := true
	if ancestor, _ := f.ScrollAncestor(n); ancestor != nil {
		selfContained = false
	}
	verticalGutter := float32(0)
	if body.Height+0.5 < content {
		verticalGutter = min(gutter, body.Width)
		body.Width -= verticalGutter
	}
	sideways := selfContained && !flexibleLast && declaredWidth > body.Width+0.5
	horizontalGutter := float32(0)
	if sideways {
		horizontalGutter = min(gutter, body.Height)
		body.Height -= horizontalGutter
	}
	scrolls := body.Height+0.5 < content
	contentWidth := body.Width
	if !flexibleLast && declaredWidth > contentWidth {
		contentWidth = declaredWidth
	}
	var offset, offsetX float32
	s := &t.state.Scroll
	s.sideways = true // TableState.Wheel accepts both axes; only the overflows below can move.
	s.Content, s.Viewport = content, min(body.Height, content)
	if scrolls {
		s.Viewport = body.Height
	}
	s.ContentWidth, s.ViewportWidth = contentWidth, body.Width
	if !sideways {
		s.OffsetX = 0 // an outer ScrollArea owns the table's geometry instead
	}
	t.state.rows, t.state.scope, t.state.checkboxes = int32(t.rows), t.spec.Rows, t.lead > 0
	if t.state.reveal {
		f.RevealSelected(n, t, body, rowHeight, headerHeight, scrolls)
	}
	s.Offset = min(max(s.Offset, 0), s.Max())
	s.OffsetX = min(max(s.OffsetX, 0), s.MaxX())
	if scrolls {
		offset = snapScroll(s.Offset)
	}
	if sideways {
		offsetX = snapScroll(s.OffsetX)
	}
	left := body.X - offsetX
	// Frozen columns pin a band of the body's leading width while the rest
	// scrolls under the offset. A band with no width, or as wide as the body,
	// pins nothing — there would be no window left to scroll in.
	frozenWidth := float32(0)
	frozenColumns := 0
	if sideways {
		frozenColumns = frozenColumnCount(t.spec.Columns, t.spec.FrozenColumns+min(t.lead, t.spec.FrozenColumns))
		frozenWidth = frozenColumnsWidth(t.spec.Columns, frozenColumns)
		if frozenWidth <= 0 || frozenWidth >= body.Width {
			frozenWidth, frozenColumns = 0, 0
		}
	}
	seam := body.X + frozenWidth

	// The rows on screen: the table's body, cut by every clip it sits in.
	top := body.Y - offset
	lo, hi := body.Y, body.Y+body.Height
	clipTop := f.bounds.Y
	for p := n.Parent; p >= 0; p = f.Nodes[p].Parent {
		if f.Nodes[p].Flags&flagClip != 0 {
			clip := f.Nodes[p].Rect
			lo, hi = max(lo, clip.Y), min(hi, clip.Y+clip.Height)
			clipTop = max(clipTop, clip.Y)
		}
	}
	// A header that has scrolled above the visible area stays at its top, until the
	// last row would push it out.
	headerY := r.Y
	t.state.headerHeight = headerHeight
	sticky := !scrolls && headerHeight > 0 && r.Y < clipTop
	if sticky {
		headerY = min(clipTop, r.Y+r.Height-headerHeight)
		lo = max(lo, headerY+headerHeight)
	}
	t.state.headerY = headerY
	t.state.page = int32(max(int((hi-lo)/rowHeight), 1))
	first, last := 0, 0
	if hi > lo && t.rows > 0 {
		first = min(max(int(math.Floor(float64((lo-top)/rowHeight))), 0), t.rows)
		last = min(max(int(math.Ceil(float64((hi-top)/rowHeight))), first), t.rows)
	}
	t.state.rowFirst, t.state.rowEnd = int32(first), int32(last)
	// The cells CellRect answers with, laid out once from the same columns and
	// the same top the rows are painted from (see recordTableCells).
	f.RecordTableCells(t, body, left, top, contentWidth, rowHeight, frozenColumns, frozenWidth)

	if !scrolls && !sticky {
		// Height: r.Height lets paintTableHeader keep its rule of the header's
		// bottom rule needing room below it.
		f.paintTableHeader(t, Rect{X: left, Y: r.Y, Width: contentWidth, Height: r.Height}, body, headerHeight, rowHeight, sideways && frozenWidth == 0, frozenWidth)
	}
	// The rows are one list for assistive technology, named by the element's
	// Label, of which the user chooses several when the table has a Selection.
	canvas.ContainerWithOptions(body, gfx.RoleListBox, n.Label, gfx.HitOptions{MultiSelectable: t.state.Selection != nil})
	rowsMark := canvas.Mark()
	if last > first {
		extra := float32(0)
		if top+float32(last)*rowHeight < r.Y+r.Height {
			extra = 1 // a divider under the last row painted, when something follows or the table is taller
		}
		if scrolls || sideways {
			canvas.Clip(body)
		} else if sticky {
			below := headerY + headerHeight
			canvas.Clip(Rect{X: r.X, Y: below, Width: body.Width, Height: max(r.Y+r.Height-below, 0)})
		}
		// The scrolling pass paints every column of the on-screen rows, and the
		// clip does the work of the segmentation: the frozen columns fall
		// outside the window the clip leaves and stay out of it.
		if sideways && frozenWidth > 0 {
			canvas.Clip(Rect{X: seam, Y: body.Y, Width: max(body.X+body.Width-seam, 0), Height: body.Height})
		}
		f.paintTableRows(t, Rect{X: left, Y: top + float32(first)*rowHeight, Width: contentWidth, Height: float32(last-first)*rowHeight + extra}, first, last, top, contentWidth, rowHeight)
		if sideways && frozenWidth > 0 {
			// The frozen band rides above, opaque, on the unscrolled origin:
			// the same rows again, clipped to the band, with the columns
			// painted from the body's left edge rather than the offset one.
			canvas.Unclip()
			canvas.Clip(Rect{X: body.X, Y: body.Y, Width: frozenWidth, Height: body.Height})
			canvas.Fill(Rect{X: body.X, Y: top + float32(first)*rowHeight, Width: frozenWidth, Height: float32(last-first)*rowHeight + extra}, f.Palette.Background)
			f.paintTableRows(t, Rect{X: body.X, Y: top + float32(first)*rowHeight, Width: contentWidth, Height: float32(last-first)*rowHeight + extra}, first, last, top, contentWidth, rowHeight)
			canvas.Unclip()
		}
		if scrolls || sideways || sticky {
			canvas.Unclip()
		}
		if sideways && frozenWidth > 0 {
			canvas.Fill(Rect{X: seam - tableFrozenSeparator, Y: top + float32(first)*rowHeight, Width: tableFrozenSeparator, Height: float32(last-first)*rowHeight + extra}, f.Palette.Border)
		}
		// The rows, and their checkboxes, are one stop of Tab, as a native
		// table is: the row that has the keyboard, else the selected row, else
		// the first on screen. The arrows move between them.
		var stop gfx.ID
		if row := t.state.Selected(); row >= first && row < last {
			stop = t.spec.Rows.At(row)
		}
		_, t.state.tabRows = canvas.OneTabStop(rowsMark, stop, t.state.tabRows[:0])
	}
	if scrolls || sticky {
		if headerHeight > 0 {
			canvas.Fill(Rect{X: r.X, Y: headerY, Width: body.Width, Height: headerHeight}, f.Palette.Background)
		}
		f.paintTableHeader(t, Rect{X: left, Y: headerY, Width: contentWidth, Height: r.Height}, body, headerHeight, rowHeight, sideways && frozenWidth == 0, frozenWidth)
	}
	if scrolls || sideways {
		f.paintTableScrollbars(t, r, body, gfx.Size{Width: contentWidth, Height: content}, offsetX, offset, frozenWidth)
	}
	if f.page != nil {
		f.page.keepTableRoute(tableRoute{
			root: f.rootOf(n.Parent), state: t.state, bounds: r, Scrolls: scrolls, sideways: sideways,
			bar: t.spec.Scrollbar, horizontal: t.spec.HorizontalScrollbar,
		}, !selfContained || sticky)
	}
}

// revealSelected scrolls the selected row into view after a key moved it: the table's
// own position when it scrolls itself, otherwise the ScrollArea around it (which takes
// effect at the next frame, so one is asked for).
func (f *Frame) RevealSelected(n *Node, t *TableDecl, body Rect, rowHeight, headerHeight float32, Scrolls bool) {
	t.state.reveal = false
	row := t.state.Selected()
	if row < 0 || row >= t.rows {
		return
	}
	rowTop := float32(row) * rowHeight
	if Scrolls {
		s := &t.state.Scroll
		switch {
		case rowTop < s.Offset:
			s.Offset = rowTop
		case rowTop+rowHeight > s.Offset+body.Height:
			s.Offset = rowTop + rowHeight - body.Height
		}
		return
	}
	outer, view := f.ScrollAncestor(n)
	if outer == nil {
		return
	}
	y := body.Y + rowTop
	if above := view.Y + headerHeight; y < above {
		outer.Offset = max(outer.Offset-(above-y), 0)
	} else if below := view.Y + view.Height; y+rowHeight > below {
		outer.Offset += y + rowHeight - below
	}
	if f.Surface != nil {
		f.Surface.RequestFrame()
	}
}

// paintTableHeader paints the header row and, over it, the hit regions and arrow
// of the sortable columns. A sideways table clips it to the body's columns, and
// one with frozen columns paints it in two passes clipped to each band, so the
// header of the frozen columns rides above what scrolls under it.
func (f *Frame) paintTableHeader(t *TableDecl, r, viewport Rect, headerHeight, rowHeight float32, sideways bool, frozenWidth float32) {
	if headerHeight <= 0 {
		return
	}
	canvas := f.Surface
	if sideways {
		// The header scrolls with the body, clipped to the same columns; without
		// an overflow it is laid out over the table, as it always was.
		canvas.Clip(Rect{X: viewport.X, Y: r.Y, Width: viewport.Width, Height: headerHeight})
		defer canvas.Unclip()
	}
	if frozenWidth > 0 {
		// Frozen columns are only of a sideways table, whose clip is already
		// on. The scrolling pass narrows it to the window past the frozen
		// band; the band then paints its header above, opaque, from the
		// body's unscrolled origin, and rules itself off from the columns
		// that pass under it.
		seam := viewport.X + frozenWidth
		canvas.Clip(Rect{X: seam, Y: r.Y, Width: max(viewport.X+viewport.Width-seam, 0), Height: headerHeight})
		f.paintTableHeaderRow(t, r, headerHeight, rowHeight)
		canvas.Unclip()
		canvas.Clip(Rect{X: viewport.X, Y: r.Y, Width: frozenWidth, Height: headerHeight})
		canvas.Fill(Rect{X: viewport.X, Y: r.Y, Width: frozenWidth, Height: headerHeight}, f.Palette.Background)
		pinned := r
		pinned.X = viewport.X
		f.paintTableHeaderRow(t, pinned, headerHeight, rowHeight)
		canvas.Fill(Rect{X: seam - tableFrozenSeparator, Y: r.Y, Width: tableFrozenSeparator, Height: headerHeight}, f.Palette.Border)
		canvas.Unclip()
		return
	}
	f.paintTableHeaderRow(t, r, headerHeight, rowHeight)
}

func (t *TableDecl) rowHeight(Palette Theme) float32 {
	if t.spec.RowHeight > 0 {
		return t.spec.RowHeight
	}
	return TableRowHeight(Palette)
}

// hasHeader reports whether any column has a title to draw.
func (t *TableDecl) hasHeader() bool {
	for _, column := range t.spec.Columns {
		if column.Title != "" {
			return true
		}
	}
	return false
}

// tableColumnsShare reports whether a table's columns share its width equally: it
// has some and none has a width of its own.
func tableColumnsShare(columns []style.TableColumn) bool {
	if len(columns) == 0 {
		return false
	}
	for _, column := range columns {
		if column.Width > 0 {
			return false
		}
	}
	return true
}

func (t *TableDecl) headerHeight(Palette Theme) float32 {
	if !t.hasHeader() {
		return 0
	}
	if t.spec.RowHeight > 0 {
		return t.spec.RowHeight
	}
	return TableHeaderHeight(Palette)
}
