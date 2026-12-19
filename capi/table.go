//go:build darwin || linux || windows

package capi

import (
	"math"
	"unsafe"

	"github.com/vivaui/viva/ui"
)

// Host-owned Table state. A table is declared in parts — begin, one call per
// column, one call per row, end — so the host copies every input string and
// value while the call is on the stack and never retains a plugin pointer.
// Between paints the state survives in the instance's table map, keyed by the
// table's stable key; a re-declared table with the same key reconciles its
// selection and sort through the stable row and column keys.
const (
	tableMaxRowHeight   = 10000
	tableMaxFontSize    = 512
	tableMaxCellPadding = 10000
	tableMaxColumnWidth = 100000
	tableMaxColumnInset = 10000
)

type tableColumnDecl struct {
	key        uint64
	title      string
	width      float32
	alignment  uint32
	sortable   bool
	filterable bool
	filtered   bool
	inset      float32
	endInset   float32
}

type tableRowDecl struct {
	key   uint64
	cells []string
}

type tableBuilder struct {
	key           uint32
	flags         uint32
	rowCount      uint32
	columnCount   uint32
	frozenColumns uint32
	rowHeight     float32
	fontSize      float32
	cellPadding   float32

	columns []tableColumnDecl
	rows    []tableRowDecl
	colKeys map[uint64]struct{}
	rowKeys map[uint64]struct{}
	hasRows bool

	layout    layoutValues
	hasLayout bool
	style     styleValues
	hasStyle  bool
	draw      drawValues
	hasDraw   bool
}

// tableEntry is the host-owned state of one table key of one instance. Its
// *ui.TableState pointer is what ui.Table binds its row identities to, so the
// same entry and state must survive across paints for keys to stay stable.
type tableEntry struct {
	inst      *Instance
	lifecycle uint64
	key       uint32

	state       *ui.TableState
	selection   *ui.Selection
	multi       bool
	checkboxes  bool
	columns     []tableColumnDecl
	rows        []tableRowDecl
	columnIndex map[uint64]int
	rowIndex    map[uint64]int

	selectedKey   uint64
	selectionKeys map[uint64]struct{}
	sortKey       uint64
	sortDesc      bool

	// rowKeysOrder is the previous declaration's row key order, used to keep
	// the focused record focused when rows are reordered.
	rowKeysOrder []uint64

	pendingFocusKey   uint64
	pendingFocusIndex int32
	hasPendingFocus   bool

	lastFocusedKey uint64
	declared       bool
}

// Len implements ui.TableSource.
func (e *tableEntry) Len() int { return len(e.rows) }

// Cell implements ui.TableSource. The strings are the host's own copies.
func (e *tableEntry) Cell(row, column int) string {
	if row < 0 || row >= len(e.rows) {
		return ""
	}
	cells := e.rows[row].cells
	if column < 0 || column >= len(cells) {
		return ""
	}
	return cells[column]
}

func (i *Instance) lookupTable(key uint32) *tableEntry {
	i.tableMu.Lock()
	entry := i.tables[key]
	i.tableMu.Unlock()
	return entry
}

// tableForDeclare returns the surviving entry for key, creating it on first
// use. The entry's ui.TableState pointer never changes for the life of the
// instance lifecycle.
func (i *Instance) tableForDeclare(key uint32, lifecycle uint64) *tableEntry {
	i.tableMu.Lock()
	defer i.tableMu.Unlock()
	if i.tables == nil {
		i.tables = make(map[uint32]*tableEntry)
	}
	entry := i.tables[key]
	if entry == nil {
		entry = &tableEntry{inst: i, lifecycle: lifecycle, key: key, state: &ui.TableState{}}
		i.tables[key] = entry
		stats.tableStates.Add(1)
	}
	return entry
}

// pruneTables drops state whose table was not declared in the completed draw.
func (i *Instance) pruneTables(keep map[uint32]struct{}) {
	i.tableMu.Lock()
	var dropped int64
	for key := range i.tables {
		if _, ok := keep[key]; !ok {
			delete(i.tables, key)
			dropped++
		}
	}
	i.tableMu.Unlock()
	if dropped > 0 {
		stats.tableStates.Add(-dropped)
	}
}

// releaseTableStates drops every table state owned by inst. Disable calls it
// after draining in-flight calls, so old states can never be reused by a new
// lifecycle. The next Enable starts from a new map and fresh ui.TableState.
func releaseTableStates(inst *Instance) {
	inst.tableMu.Lock()
	n := int64(len(inst.tables))
	if inst.tables != nil {
		clear(inst.tables)
	}
	inst.tableMu.Unlock()
	if n > 0 {
		stats.tableStates.Add(-n)
	}
}

func (s *scope) abortTable() {
	if s.pendingTable == nil {
		return
	}
	b := s.pendingTable
	b.columns = nil
	b.rows = nil
	b.colKeys = nil
	b.rowKeys = nil
	s.pendingTable = nil
	s.dropKey()
}

func (s *scope) rejectPendingTable() bool {
	if s.pendingTable == nil {
		return false
	}
	s.abortTable()
	stats.rejectedInvalid.Add(1)
	return true
}

func readTableU32(ptr unsafe.Pointer, off uint32) uint32 {
	return *(*uint32)(unsafe.Add(ptr, off))
}

func readTableF32(ptr unsafe.Pointer, off uint32) float32 {
	return math.Float32frombits(*(*uint32)(unsafe.Add(ptr, off)))
}

func tableAlignment(v uint32) ui.TableAlignment {
	switch v {
	case tableAlignCenter:
		return ui.TableAlignCenter
	case tableAlignRight:
		return ui.TableAlignRight
	default:
		return ui.TableAlignLeft
	}
}

func setTableSort(st *ui.TableState, column int, descending bool) {
	cur, curDesc, ok := st.Sort()
	if ok && cur == column && curDesc == descending {
		return
	}
	st.ClearSort()
	st.SortBy(column)
	if descending {
		st.SortBy(column)
	}
}

func (b *tableBuilder) findRow(rowKey uint64, rowIndex int32) (int, bool) {
	if rowKey != 0 {
		for i := range b.rows {
			if b.rows[i].key == rowKey {
				return i, true
			}
		}
		return -1, false
	}
	if rowIndex < 0 || int(rowIndex) >= len(b.rows) {
		return -1, false
	}
	return int(rowIndex), true
}

func tableResolveRow(e *tableEntry, rowKey uint64, rowIndex int32) (int, bool) {
	if rowKey != 0 {
		idx, ok := e.rowIndex[rowKey]
		return idx, ok
	}
	if rowIndex < 0 || int(rowIndex) >= len(e.rows) {
		return -1, false
	}
	return int(rowIndex), true
}

// apiTableBegin validates the table header and starts one pending builder.
func apiTableBegin(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	if s.pendingTable != nil {
		s.rejectPendingTable()
		return statusInvalidArg
	}
	layout, hasLayout := s.takeLayout()
	style, hasStyle := s.takeStyle()
	_, hasTip := s.takeTooltip()
	draw, hasDraw := s.takeDraw()
	if hasTip {
		stats.rejectedInvalid.Add(1)
		s.dropElementInputs()
		return statusInvalidArg
	}
	if _, hasFocus := s.takeFocus(); hasFocus {
		stats.rejectedInvalid.Add(1)
		s.dropKey()
		return statusInvalidArg
	}
	fail := func(code int32) int32 {
		s.dropKey()
		return code
	}
	if argsPtr == nil {
		stats.rejectedInvalid.Add(1)
		return fail(statusInvalidArg)
	}
	size := readTableU32(argsPtr, abiOffsetVivaTableArgsSize)
	if size < abiSizeVivaTableArgs || size > maxArgsSize {
		stats.rejectedInvalid.Add(1)
		return fail(statusInvalidArg)
	}
	key := readTableU32(argsPtr, abiOffsetVivaTableArgsKey)
	flags := readTableU32(argsPtr, abiOffsetVivaTableArgsFlags)
	rowCount := readTableU32(argsPtr, abiOffsetVivaTableArgsRowCount)
	columnCount := readTableU32(argsPtr, abiOffsetVivaTableArgsColumnCount)
	frozen := readTableU32(argsPtr, abiOffsetVivaTableArgsFrozenColumns)
	if readTableU32(argsPtr, abiOffsetVivaTableArgsReserved) != 0 {
		stats.rejectedInvalid.Add(1)
		return fail(statusInvalidArg)
	}
	if flags&^tableFlagsAll != 0 || columnCount == 0 || frozen > columnCount {
		stats.rejectedInvalid.Add(1)
		return fail(statusInvalidArg)
	}
	if columnCount > tableMaxColumns || rowCount > tableMaxRows ||
		uint64(rowCount)*uint64(columnCount) > uint64(tableMaxCells) {
		stats.rejectedLimit.Add(1)
		return fail(statusLimit)
	}
	rowHeight := readTableF32(argsPtr, abiOffsetVivaTableArgsRowHeight)
	fontSize := readTableF32(argsPtr, abiOffsetVivaTableArgsFontSize)
	cellPadding := readTableF32(argsPtr, abiOffsetVivaTableArgsCellPadding)
	if !finiteInRange(rowHeight, 0, tableMaxRowHeight) ||
		!finiteInRange(fontSize, 0, tableMaxFontSize) ||
		!finiteInRange(cellPadding, 0, tableMaxCellPadding) {
		stats.rejectedInvalid.Add(1)
		return fail(statusInvalidArg)
	}
	if code = s.beginElement(); code != statusOK {
		return fail(code)
	}
	b := &tableBuilder{
		key:           key,
		flags:         flags,
		rowCount:      rowCount,
		columnCount:   columnCount,
		frozenColumns: frozen,
		rowHeight:     rowHeight,
		fontSize:      fontSize,
		cellPadding:   cellPadding,
		columns:       make([]tableColumnDecl, 0, columnCount),
		rows:          make([]tableRowDecl, 0, rowCount),
		colKeys:       make(map[uint64]struct{}, columnCount),
		rowKeys:       make(map[uint64]struct{}, rowCount),
		layout:        layout,
		hasLayout:     hasLayout,
		style:         style,
		hasStyle:      hasStyle,
		draw:          draw,
		hasDraw:       hasDraw,
	}
	s.pendingTable = b
	return statusOK
}

// apiTableColumn validates and copies one column into the pending table.
func apiTableColumn(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	if s.pendingTable == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	b := s.pendingTable
	abort := func(code int32) int32 {
		s.abortTable()
		return code
	}
	if argsPtr == nil {
		stats.rejectedInvalid.Add(1)
		return abort(statusInvalidArg)
	}
	size := readTableU32(argsPtr, abiOffsetVivaTableColumnArgsSize)
	if size < abiSizeVivaTableColumnArgs || size > maxArgsSize {
		stats.rejectedInvalid.Add(1)
		return abort(statusInvalidArg)
	}
	alignment := readTableU32(argsPtr, abiOffsetVivaTableColumnArgsAlignment)
	flags := readTableU32(argsPtr, abiOffsetVivaTableColumnArgsFlags)
	key := *(*uint64)(unsafe.Add(argsPtr, abiOffsetVivaTableColumnArgsKey))
	width := readTableF32(argsPtr, abiOffsetVivaTableColumnArgsWidth)
	inset := readTableF32(argsPtr, abiOffsetVivaTableColumnArgsInset)
	endInset := readTableF32(argsPtr, abiOffsetVivaTableColumnArgsEndInset)
	if readTableU32(argsPtr, abiOffsetVivaTableColumnArgsReserved) != 0 ||
		readTableU32(argsPtr, abiOffsetVivaTableColumnArgsReserved2) != 0 {
		stats.rejectedInvalid.Add(1)
		return abort(statusInvalidArg)
	}
	if alignment > tableAlignMax || flags&^tableColumnFlagsAll != 0 ||
		key == 0 || !finiteInRange(width, 0, tableMaxColumnWidth) ||
		!finiteInRange(inset, 0, tableMaxColumnInset) ||
		!finiteInRange(endInset, 0, tableMaxColumnInset) {
		stats.rejectedInvalid.Add(1)
		return abort(statusInvalidArg)
	}
	if b.hasRows || len(b.columns) >= int(b.columnCount) {
		stats.rejectedInvalid.Add(1)
		return abort(statusInvalidArg)
	}
	if _, dup := b.colKeys[key]; dup {
		stats.rejectedInvalid.Add(1)
		return abort(statusInvalidArg)
	}
	title := ""
	titlePtr := *(*unsafe.Pointer)(unsafe.Add(argsPtr, abiOffsetVivaTableColumnArgsTitle))
	if titlePtr != nil {
		var st int32
		title, st = readStr(titlePtr, s)
		if st != statusOK {
			return abort(st)
		}
	}
	b.columns = append(b.columns, tableColumnDecl{
		key:        key,
		title:      title,
		width:      width,
		alignment:  alignment,
		sortable:   flags&tableColumnSortable != 0,
		filterable: flags&tableColumnFilterable != 0,
		filtered:   flags&tableColumnFiltered != 0,
		inset:      inset,
		endInset:   endInset,
	})
	b.colKeys[key] = struct{}{}
	stats.tableColumn.Add(1)
	return statusOK
}

// apiTableRow validates and copies one row and all of its cells.
func apiTableRow(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	if s.pendingTable == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	b := s.pendingTable
	abort := func(code int32) int32 {
		s.abortTable()
		return code
	}
	if argsPtr == nil {
		stats.rejectedInvalid.Add(1)
		return abort(statusInvalidArg)
	}
	size := readTableU32(argsPtr, abiOffsetVivaTableRowArgsSize)
	if size < abiSizeVivaTableRowArgs || size > maxArgsSize {
		stats.rejectedInvalid.Add(1)
		return abort(statusInvalidArg)
	}
	cellCount := readTableU32(argsPtr, abiOffsetVivaTableRowArgsCellCount)
	key := *(*uint64)(unsafe.Add(argsPtr, abiOffsetVivaTableRowArgsKey))
	cellsPtr := *(*unsafe.Pointer)(unsafe.Add(argsPtr, abiOffsetVivaTableRowArgsCells))
	if readTableU32(argsPtr, abiOffsetVivaTableRowArgsReserved) != 0 ||
		readTableU32(argsPtr, abiOffsetVivaTableRowArgsReserved2) != 0 {
		stats.rejectedInvalid.Add(1)
		return abort(statusInvalidArg)
	}
	if key == 0 || cellCount != b.columnCount || cellsPtr == nil ||
		len(b.columns) != int(b.columnCount) || len(b.rows) >= int(b.rowCount) {
		stats.rejectedInvalid.Add(1)
		return abort(statusInvalidArg)
	}
	if _, dup := b.rowKeys[key]; dup {
		stats.rejectedInvalid.Add(1)
		return abort(statusInvalidArg)
	}
	cells := make([]string, int(cellCount))
	for i := uint32(0); i < cellCount; i++ {
		cellPtr := unsafe.Add(cellsPtr, uintptr(i)*abiSizeVivaStr)
		text, st := readStr(cellPtr, s)
		if st != statusOK {
			return abort(st)
		}
		cells[i] = text
	}
	b.rows = append(b.rows, tableRowDecl{key: key, cells: cells})
	b.rowKeys[key] = struct{}{}
	b.hasRows = true
	stats.tableRow.Add(1)
	return statusOK
}

func sameTableKeySet(a, b map[uint64]struct{}) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if _, ok := b[k]; !ok {
			return false
		}
	}
	return true
}

// apiTableEnd validates the completed table, reconciles the surviving state by
// stable keys, declares the native ui.Table and reports state and events.
func apiTableEnd(ctx uint64, argsPtr, outPtr unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	if s.pendingTable == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	b := s.pendingTable
	abort := func(code int32) int32 {
		s.abortTable()
		return code
	}
	if argsPtr == nil || outPtr == nil {
		stats.rejectedInvalid.Add(1)
		return abort(statusInvalidArg)
	}
	size := readTableU32(argsPtr, abiOffsetVivaTableEndArgsSize)
	if size < abiSizeVivaTableEndArgs || size > maxArgsSize ||
		readTableU32(argsPtr, abiOffsetVivaTableEndArgsReserved) != 0 {
		stats.rejectedInvalid.Add(1)
		return abort(statusInvalidArg)
	}
	if s.hasPendingLayout || s.hasPendingStyle || s.hasFocus {
		stats.rejectedInvalid.Add(1)
		return abort(statusInvalidArg)
	}
	if len(b.columns) != int(b.columnCount) || len(b.rows) != int(b.rowCount) {
		stats.rejectedInvalid.Add(1)
		return abort(statusInvalidArg)
	}
	if s.tableKeys == nil {
		s.tableKeys = make(map[uint32]struct{})
	}
	if _, dup := s.tableKeys[b.key]; dup {
		stats.rejectedInvalid.Add(1)
		return abort(statusInvalidArg)
	}

	entry := s.inst.tableForDeclare(b.key, s.lifecycle)
	multi := b.flags&tableFlagMultiSelect != 0 || b.flags&tableFlagCheckboxes != 0
	checkboxes := b.flags&tableFlagCheckboxes != 0
	prevRowOrder := entry.rowKeysOrder
	prevScope := entry.state.Rows()

	// Native keyboard navigation changes ui.TableState between draws. Adopt
	// that change through the previous declaration's row order before the
	// stable-key reconciliation below maps it onto the new order.
	if entry.declared {
		if multi {
			currentKeys := make(map[uint64]struct{})
			if entry.selection != nil {
				for idx := range entry.selection.All() {
					if idx >= 0 && idx < len(prevRowOrder) {
						currentKeys[prevRowOrder[idx]] = struct{}{}
					}
				}
			}
			if !sameTableKeySet(currentKeys, entry.selectionKeys) {
				entry.selectionKeys = currentKeys
			}
			if sel := entry.state.Selected(); sel >= 0 && sel < len(prevRowOrder) {
				entry.selectedKey = prevRowOrder[sel]
			} else if len(entry.selectionKeys) == 0 {
				entry.selectedKey = 0
			}
		} else if sel := entry.state.Selected(); sel >= 0 && sel < len(prevRowOrder) {
			entry.selectedKey = prevRowOrder[sel]
		} else if entry.state.Selected() < 0 {
			entry.selectedKey = 0
		}
	}

	entry.multi = multi
	entry.checkboxes = checkboxes
	entry.columns = b.columns
	entry.rows = b.rows
	entry.columnIndex = make(map[uint64]int, len(b.columns))
	for i := range b.columns {
		entry.columnIndex[b.columns[i].key] = i
	}
	entry.rowIndex = make(map[uint64]int, len(b.rows))
	for i := range b.rows {
		entry.rowIndex[b.rows[i].key] = i
	}
	if multi {
		if entry.selection == nil {
			entry.selection = &ui.Selection{}
		}
		entry.state.Selection = entry.selection
		if entry.selectionKeys == nil {
			entry.selectionKeys = make(map[uint64]struct{})
		}
	} else {
		entry.state.Selection = nil
	}

	// Reconcile the selection through stable row keys.
	if multi {
		for k := range entry.selectionKeys {
			if _, ok := entry.rowIndex[k]; !ok {
				delete(entry.selectionKeys, k)
			}
		}
		desired := make(map[int]struct{}, len(entry.selectionKeys))
		for k := range entry.selectionKeys {
			desired[entry.rowIndex[k]] = struct{}{}
		}
		current := make(map[int]struct{}, entry.selection.Len())
		for idx := range entry.selection.All() {
			current[idx] = struct{}{}
		}
		for idx := range current {
			if _, ok := desired[idx]; !ok {
				entry.selection.Remove(idx)
			}
		}
		for idx := range desired {
			if _, ok := current[idx]; !ok {
				entry.selection.Add(idx)
			}
		}
		desiredSel := -1
		if idx, ok := entry.rowIndex[entry.selectedKey]; ok {
			desiredSel = idx
		} else {
			entry.selectedKey = 0
		}
		if entry.state.Selected() != desiredSel {
			entry.state.Select(desiredSel)
		}
	} else {
		desiredSel := -1
		if idx, ok := entry.rowIndex[entry.selectedKey]; ok {
			desiredSel = idx
		} else {
			entry.selectedKey = 0
		}
		if entry.state.Selected() != desiredSel {
			entry.state.Select(desiredSel)
		}
	}

	// Reconcile the sort column through its stable column key.
	if entry.sortKey != 0 {
		if idx, ok := entry.columnIndex[entry.sortKey]; ok {
			setTableSort(entry.state, idx, entry.sortDesc)
		} else {
			entry.sortKey, entry.sortDesc = 0, false
			entry.state.ClearSort()
		}
	} else {
		entry.state.ClearSort()
	}

	// Apply a pending focus request once the table's row identities exist.
	if entry.hasPendingFocus {
		idx := -1
		if entry.pendingFocusKey != 0 {
			if i, ok := entry.rowIndex[entry.pendingFocusKey]; ok {
				idx = i
			}
		} else if entry.pendingFocusIndex >= 0 && int(entry.pendingFocusIndex) < len(entry.rows) {
			idx = int(entry.pendingFocusIndex)
		}
		if idx >= 0 && !prevScope.IsZero() {
			ui.Canvas().RequestFocusOnce(prevScope.At(idx))
			entry.hasPendingFocus = false
		}
	}

	columns := make([]ui.TableColumn, len(entry.columns))
	for i := range entry.columns {
		c := &entry.columns[i]
		columns[i] = ui.TableColumn{
			Title:      c.title,
			Width:      c.width,
			Alignment:  tableAlignment(c.alignment),
			Sortable:   c.sortable,
			Filterable: c.filterable,
			Filtered:   c.filtered,
			Inset:      c.inset,
			EndInset:   c.endInset,
		}
	}
	spec := ui.TableSpec{
		Columns:       columns,
		FitHeadings:   b.flags&tableFlagFitHeadings != 0,
		Source:        entry,
		Checkboxes:    checkboxes,
		RowHeight:     b.rowHeight,
		FontSize:      b.fontSize,
		CellPadding:   b.cellPadding,
		Striped:       b.flags&tableFlagStriped != 0,
		FrozenColumns: int(b.frozenColumns),
	}
	layout, hasLayout := b.layout, b.hasLayout
	style, hasStyle := b.style, b.hasStyle
	key := b.key
	// The pending table is complete: clear the builder before declaring the
	// element so no error path can leave it behind.
	s.pendingTable = nil
	s.setKey(key)

	box := ui.Table(entry.state, spec)
	if hasLayout {
		box = applyLayout(box, layout)
	}
	if hasStyle {
		box = applyStyle(box, style)
	}

	box = s.applyDraw(box, b.draw, b.hasDraw)

	// Events delivered in this paint. ui.Table already applied a row click to
	// the state; a sortable header click cycles SortBy here.
	clickedRow, clickedRowKey := int32(-1), uint64(0)
	if row, ok := box.RowClicked(); ok && row >= 0 && row < len(entry.rows) {
		clickedRow = int32(row)
		clickedRowKey = entry.rows[row].key
	}
	clickedColumn, clickedColumnKey := int32(-1), uint64(0)
	sortChanged := false
	if col, ok := box.HeaderClicked(); ok && col >= 0 && col < len(entry.columns) {
		clickedColumn = int32(col)
		clickedColumnKey = entry.columns[col].key
		if entry.columns[col].sortable {
			entry.state.SortBy(col)
			c, d, sorted := entry.state.Sort()
			if sorted && c >= 0 && c < len(entry.columns) {
				entry.sortKey, entry.sortDesc = entry.columns[c].key, d
			} else {
				entry.sortKey, entry.sortDesc = 0, false
			}
			sortChanged = true
		}
	}
	clickedFilter, clickedFilterKey := int32(-1), uint64(0)
	if col, ok := box.FilterClicked(); ok && col >= 0 && col < len(entry.columns) {
		clickedFilter = int32(col)
		clickedFilterKey = entry.columns[col].key
	}
	changed := entry.state.Changed()

	// Read the selection back from the native state after a click or key.
	selectedRow := int32(-1)
	selectedKey := uint64(0)
	if entry.multi {
		clear(entry.selectionKeys)
		for idx := range entry.selection.All() {
			if idx >= 0 && idx < len(entry.rows) {
				entry.selectionKeys[entry.rows[idx].key] = struct{}{}
			}
		}
		if sel := entry.state.Selected(); sel >= 0 && sel < len(entry.rows) {
			selectedRow = int32(sel)
			selectedKey = entry.rows[sel].key
			entry.selectedKey = selectedKey
		} else {
			entry.selectedKey = 0
		}
	} else {
		if sel := entry.state.Selected(); sel >= 0 && sel < len(entry.rows) {
			selectedRow = int32(sel)
			selectedKey = entry.rows[sel].key
			entry.selectedKey = selectedKey
		} else {
			entry.selectedKey = 0
		}
	}

	// Read the focused row from the canvas identity and keep the focused
	// record focused when rows were reordered.
	focusedRow, focusedKey := int32(-1), uint64(0)
	if scope := entry.state.Rows(); !scope.IsZero() {
		if idx, ok := ui.Canvas().Focused().In(scope); ok && idx >= 0 && idx < len(entry.rows) {
			newIdx := idx
			if idx < len(prevRowOrder) {
				if _, still := entry.rowIndex[prevRowOrder[idx]]; still {
					if moved, ok := entry.rowIndex[prevRowOrder[idx]]; ok && moved != idx {
						if !prevScope.IsZero() {
							ui.Canvas().RequestFocusOnce(prevScope.At(moved))
						}
						newIdx = moved
					}
				}
			}
			if newIdx >= 0 && newIdx < len(entry.rows) {
				focusedRow = int32(newIdx)
				focusedKey = entry.rows[newIdx].key
			}
		}
	}
	focusChanged := focusedKey != entry.lastFocusedKey
	entry.lastFocusedKey = focusedKey
	entry.rowKeysOrder = make([]uint64, len(entry.rows))
	for i := range entry.rows {
		entry.rowKeysOrder[i] = entry.rows[i].key
	}

	sortColumn := int32(-1)
	sortColumnKey := uint64(0)
	sortDirection := uint32(tableSortNone)
	if col, desc, sorted := entry.state.Sort(); sorted && col >= 0 && col < len(entry.columns) {
		sortColumn = int32(col)
		sortColumnKey = entry.columns[col].key
		if desc {
			sortDirection = tableSortDescending
		} else {
			sortDirection = tableSortAscending
		}
	}

	selectedCount := uint32(0)
	if entry.multi {
		selectedCount = uint32(len(entry.selectionKeys))
	} else if selectedRow >= 0 {
		selectedCount = 1
	}
	var flags uint32
	if changed {
		flags |= tableOutChanged
	}
	if clickedRow >= 0 {
		flags |= tableOutClickedRow
	}
	if clickedColumn >= 0 {
		flags |= tableOutClickedHeader
	}
	if clickedFilter >= 0 {
		flags |= tableOutClickedFilter
	}
	if focusedRow >= 0 {
		flags |= tableOutFocused
	}
	if sortChanged {
		flags |= tableOutSortChanged
	}
	out := tableOutC{
		Size:             abiSizeVivaTableOut,
		Flags:            flags,
		RowCount:         uint32(len(entry.rows)),
		ColumnCount:      uint32(len(entry.columns)),
		SelectedCount:    selectedCount,
		SortDirection:    sortDirection,
		SelectedRow:      selectedRow,
		FocusedRow:       focusedRow,
		SortColumn:       sortColumn,
		ClickedRow:       clickedRow,
		ClickedColumn:    clickedColumn,
		ClickedFilter:    clickedFilter,
		SelectedKey:      selectedKey,
		FocusedKey:       focusedKey,
		SortColumnKey:    sortColumnKey,
		ClickedRowKey:    clickedRowKey,
		ClickedColumnKey: clickedColumnKey,
		ClickedFilterKey: clickedFilterKey,
	}
	*(*tableOutC)(outPtr) = out
	entry.declared = true
	s.tableKeys[key] = struct{}{}
	stats.table.Add(1)

	if changed || clickedRow >= 0 || clickedColumn >= 0 || clickedFilter >= 0 || sortChanged || focusChanged {
		s.inst.Invalidate()
	}
	return statusOK
}

// apiTableSelect changes the surviving selection by stable row key or index.
func apiTableSelect(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	if argsPtr == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	size := readTableU32(argsPtr, abiOffsetVivaTableSelectArgsSize)
	if size < abiSizeVivaTableSelectArgs || size > maxArgsSize ||
		readTableU32(argsPtr, abiOffsetVivaTableSelectArgsReserved) != 0 ||
		readTableU32(argsPtr, abiOffsetVivaTableSelectArgsReserved2) != 0 {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	key := readTableU32(argsPtr, abiOffsetVivaTableSelectArgsKey)
	mode := readTableU32(argsPtr, abiOffsetVivaTableSelectArgsMode)
	rowKey := *(*uint64)(unsafe.Add(argsPtr, abiOffsetVivaTableSelectArgsRowKey))
	rowIndex := int32(readTableU32(argsPtr, abiOffsetVivaTableSelectArgsRowIndex))
	if mode > tableSelectMax {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	entry := s.inst.lookupTable(key)
	if entry == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	idx := -1
	if mode != tableSelectClear {
		var ok bool
		idx, ok = tableResolveRow(entry, rowKey, rowIndex)
		if !ok {
			stats.rejectedInvalid.Add(1)
			return statusInvalidArg
		}
	}
	if !entry.multi {
		switch mode {
		case tableSelectClear:
			entry.state.Selection = nil
			entry.selectedKey = 0
			entry.state.Select(-1)
		case tableSelectToggle:
			if entry.selectedKey == entry.rows[idx].key {
				entry.selectedKey = 0
				entry.state.Select(-1)
			} else {
				entry.selectedKey = entry.rows[idx].key
				entry.state.Select(idx)
			}
		default:
			entry.selectedKey = entry.rows[idx].key
			entry.state.Select(idx)
		}
		stats.tableSelect.Add(1)
		return statusOK
	}
	if entry.selection == nil {
		entry.selection = &ui.Selection{}
	}
	entry.state.Selection = entry.selection
	if entry.selectionKeys == nil {
		entry.selectionKeys = make(map[uint64]struct{})
	}
	switch mode {
	case tableSelectClear:
		clear(entry.selectionKeys)
		entry.selection.Clear()
		entry.selectedKey = 0
		entry.state.Select(-1)
	case tableSelectReplace:
		clear(entry.selectionKeys)
		entry.selectionKeys[entry.rows[idx].key] = struct{}{}
		entry.selection.Clear()
		entry.selection.Add(idx)
		entry.selectedKey = entry.rows[idx].key
		entry.state.Select(idx)
	case tableSelectToggle:
		k := entry.rows[idx].key
		if _, has := entry.selectionKeys[k]; has {
			delete(entry.selectionKeys, k)
			entry.selection.Remove(idx)
			if entry.selectedKey == k {
				entry.selectedKey = 0
				entry.state.Select(-1)
			}
		} else {
			entry.selectionKeys[k] = struct{}{}
			entry.selection.Add(idx)
			entry.selectedKey = k
			entry.state.Select(idx)
		}
	case tableSelectAdd:
		k := entry.rows[idx].key
		entry.selectionKeys[k] = struct{}{}
		entry.selection.Add(idx)
		entry.selectedKey = k
		entry.state.Select(idx)
	}
	stats.tableSelect.Add(1)
	return statusOK
}

// apiTableSort sets or clears the surviving sort column and direction.
func apiTableSort(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	if argsPtr == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	size := readTableU32(argsPtr, abiOffsetVivaTableSortArgsSize)
	if size < abiSizeVivaTableSortArgs || size > maxArgsSize ||
		readTableU32(argsPtr, abiOffsetVivaTableSortArgsReserved) != 0 ||
		readTableU32(argsPtr, abiOffsetVivaTableSortArgsReserved2) != 0 {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	key := readTableU32(argsPtr, abiOffsetVivaTableSortArgsKey)
	direction := readTableU32(argsPtr, abiOffsetVivaTableSortArgsDirection)
	columnKey := *(*uint64)(unsafe.Add(argsPtr, abiOffsetVivaTableSortArgsColumnKey))
	columnIndex := int32(readTableU32(argsPtr, abiOffsetVivaTableSortArgsColumnIndex))
	if direction > tableSortMax {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	entry := s.inst.lookupTable(key)
	if entry == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	if direction == tableSortNone {
		entry.sortKey, entry.sortDesc = 0, false
		entry.state.ClearSort()
		stats.tableSort.Add(1)
		return statusOK
	}
	idx := -1
	if columnKey != 0 {
		if i, ok := entry.columnIndex[columnKey]; ok {
			idx = i
		}
	} else if columnIndex >= 0 && int(columnIndex) < len(entry.columns) {
		idx = int(columnIndex)
	}
	if idx < 0 {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	desc := direction == tableSortDescending
	entry.sortKey, entry.sortDesc = entry.columns[idx].key, desc
	setTableSort(entry.state, idx, desc)
	stats.tableSort.Add(1)
	return statusOK
}

// apiTableFocus requests keyboard focus on a row or releases it.
func apiTableFocus(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	if argsPtr == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	size := readTableU32(argsPtr, abiOffsetVivaTableFocusArgsSize)
	if size < abiSizeVivaTableFocusArgs || size > maxArgsSize ||
		readTableU32(argsPtr, abiOffsetVivaTableFocusArgsReserved) != 0 ||
		readTableU32(argsPtr, abiOffsetVivaTableFocusArgsReserved2) != 0 {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	key := readTableU32(argsPtr, abiOffsetVivaTableFocusArgsKey)
	mode := readTableU32(argsPtr, abiOffsetVivaTableFocusArgsMode)
	rowKey := *(*uint64)(unsafe.Add(argsPtr, abiOffsetVivaTableFocusArgsRowKey))
	rowIndex := int32(readTableU32(argsPtr, abiOffsetVivaTableFocusArgsRowIndex))
	if mode > tableFocusMax {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	entry := s.inst.lookupTable(key)
	if entry == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	if mode == tableFocusClear {
		entry.hasPendingFocus = false
		entry.pendingFocusKey = 0
		entry.pendingFocusIndex = -1
		if scope := entry.state.Rows(); !scope.IsZero() {
			focused := ui.Canvas().Focused()
			if _, ok := focused.In(scope); ok {
				ui.Canvas().ReleaseFocus(focused)
			}
		}
		stats.tableFocus.Add(1)
		return statusOK
	}
	idx, ok := tableResolveRow(entry, rowKey, rowIndex)
	if !ok {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	entry.pendingFocusKey = entry.rows[idx].key
	entry.pendingFocusIndex = int32(idx)
	entry.hasPendingFocus = true
	if scope := entry.state.Rows(); !scope.IsZero() {
		ui.Canvas().RequestFocusOnce(scope.At(idx))
		entry.hasPendingFocus = false
	}
	stats.tableFocus.Add(1)
	return statusOK
}

// apiTableChosen reports whether a row is chosen in the host-owned state.
func apiTableChosen(ctx uint64, argsPtr, outPtr unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	if argsPtr == nil || outPtr == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	size := readTableU32(argsPtr, abiOffsetVivaTableChosenArgsSize)
	if size < abiSizeVivaTableChosenArgs || size > maxArgsSize ||
		readTableU32(argsPtr, abiOffsetVivaTableChosenArgsReserved) != 0 ||
		readTableU32(argsPtr, abiOffsetVivaTableChosenArgsReserved2) != 0 ||
		readTableU32(argsPtr, abiOffsetVivaTableChosenArgsReserved3) != 0 {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	key := readTableU32(argsPtr, abiOffsetVivaTableChosenArgsKey)
	rowKey := *(*uint64)(unsafe.Add(argsPtr, abiOffsetVivaTableChosenArgsRowKey))
	rowIndex := int32(readTableU32(argsPtr, abiOffsetVivaTableChosenArgsRowIndex))
	entry := s.inst.lookupTable(key)
	if entry == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	idx, ok := tableResolveRow(entry, rowKey, rowIndex)
	if !ok {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	chosen := uint32(0)
	if entry.multi {
		if _, has := entry.selectionKeys[entry.rows[idx].key]; has {
			chosen = 1
		}
	} else if entry.selectedKey == entry.rows[idx].key {
		chosen = 1
	}
	*(*uint32)(outPtr) = chosen
	stats.tableChosen.Add(1)
	return statusOK
}
