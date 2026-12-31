// Package datagrid is a grid of cells the user selects, copies, pastes and edits
// in place, as in a spreadsheet: the result of a query, a table of records. It
// paints only the cells on screen, under a header and beside a column of row
// headings that both stay put while the cells scroll.
//
// ui.Table is a list of rows, each an option the user chooses. A datagrid is one
// control over a rectangle of cells: a drag or Shift selects a block, the arrows,
// Home, End, PageUp and PageDown move through it, Primary+C and Primary+V carry
// it as tab-separated text, and a double click, Enter, F2 or typing edits a cell.
//
// The grid owns where the user is; the application owns what the cells mean. It
// gives the text and the look of each cell, says which can be edited and applies
// what was typed or pasted, so a draft, a type and a rule for a column stay in
// the model:
//
//	m.grid.Declare(datagrid.Spec{
//		Label: "Results", Columns: m.columns, Rows: len(m.rows), Text: m.text,
//		Editable: m.editable, Commit: m.commit, Paste: m.paste,
//	}).Fill()
package datagrid

import (
	"time"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

// Column is one column: its heading, its width and how its cells line up.
type Column struct {
	Title string
	Width float32
	// Right lines the column's cells up at their right edge, for numbers. A
	// value too long for the column then loses its start instead of its end.
	Right bool
	// Subtitle and Note are smaller lines under the title: a type and a comment.
	Subtitle, Note string
	SubtitleColor  gfx.Color
	// Icon marks the column before its title, in IconColor.
	Icon      *gfx.Icon
	IconColor gfx.Color
	// Trailing are pictures at the end of the title line. They take no input.
	Trailing []*gfx.Icon
	// Hint is what a tooltip over the heading shows.
	Hint string
}

// Look is how one cell differs from the grid's own colors. A color whose Alpha is
// zero leaves the grid's.
type Look struct {
	Color  gfx.Color
	Italic bool
	// Fill is painted over the row's surface, and SelectedFill instead of the
	// grid's selection when the cell is selected: a changed cell shows both.
	Fill, SelectedFill gfx.Color
}

// RowLook is how one row and its heading differ from the grid's own.
type RowLook struct {
	// Fill is the row's surface, in place of the stripe and of the tint of a row
	// the selection is in.
	Fill gfx.Color
	// Heading is the text beside the row; empty is the row's number, from 1.
	Heading      string
	HeadingFill  gfx.Color
	HeadingColor gfx.Color
	HeadingBold  bool
}

// Style is the colors and measures of a grid. Zero measures and colors take the
// page theme's.
type Style struct {
	RowHeight, HeaderHeight, HeadingWidth float32
	CellPadding                           float32
	FontSize, SubtitleSize                float32
	// Face is the family of the grid's text; zero is the interface font.
	Face gfx.FontFace
	// Bars is the scrollbars' geometry, whose Size is the strip a bar takes beside
	// the cells, and Thumb their color.
	Bars  components.ScrollBarStyle
	Thumb gfx.Color
	// Ellipsis ends a value too long for its cell; empty is "…".
	Ellipsis string

	Background, Stripe, Line    gfx.Color
	Text, Muted                 gfx.Color
	Header, ActiveRow, Hover    gfx.Color
	Selected, Outline, EditLine gfx.Color
}

// Spec is what a grid shows and what it asks of the application, given again in
// every paint.
type Spec struct {
	// Label names the grid for assistive technology.
	Label   string
	Columns []Column
	Rows    int
	// Text is the text a cell shows. It is asked only for the cells on screen,
	// and for those a copy takes when Copy is nil.
	Text func(Cell) string
	// Look and RowLook style a cell and a row; nil keeps the grid's own.
	Look    func(Cell) Look
	RowLook func(row int) RowLook
	Style   Style

	// Editable reports whether a cell can be edited; nil makes the grid
	// read-only: nothing below but Copy is called.
	Editable func(Cell) bool
	// EditText is the text an edit of a cell begins with; nil is Text.
	EditText func(Cell) string
	// Commit applies what was typed to a range: one cell, or every cell of the
	// selection when the edit began on a selection of several. For an editor that
	// lost the keyboard it runs while the grid is being declared.
	Commit func(Range, string)
	// Paste applies clipboard text to the selection. ParseTSV splits it.
	Paste func(Range, string)
	// Clear empties a range, for Delete, Backspace and a cut.
	Clear func(Range)
	// Copy is the text a copy of a range puts on the clipboard, and false when
	// there is none to put there; nil is the cells' Text as FormatTSV writes it.
	Copy func(Range) (string, bool)
	// Undo and Redo take back and restore the last change.
	Undo, Redo func()
	// Revert takes back the change of one cell for Escape on the grid.
	Revert func(Cell)
	// Below is called for Down on the last row, where there is no row to move
	// to: a grid that takes new records adds one here.
	Below func()
}

// State is the state of one grid: its selection, its scroll position and the edit
// in progress. Keep it in the model. The zero value is a grid at its top with
// nothing selected.
type State struct {
	Selection Selection
	Scroll    ui.ScrollState

	spec    Spec
	style   Style
	input   ui.Handlers
	draw    func(*ui.DrawContext)
	editKey func(gfx.KeyEvent) gfx.EventResult
	id      gfx.ID

	// body is where the last paint put the cells, headings included, and lefts
	// the columns' left edges in the content, with the right edge of the last.
	body  gfx.Rect
	lefts []float32

	// pressed is a press on a cell being held, dragging whether it has moved
	// far enough to be a drag, and pointer where it is now.
	pressed, dragging bool
	press, pointer    gfx.Point
	stepAt            time.Duration
	hover             Cell
	hovering          bool

	field   ui.Field
	editing bool
	edited  Range // what Commit is given
	editAt  Cell  // the cell the editor covers
	typed   bool  // the edit began by typing, which replaced the value
	focus   bool  // the next declaration gives the editor the keyboard
	held    bool  // the editor has had the keyboard
	asked   Cell  // the cell Edit asked for, while asking
	asking  bool

	fits map[fitKey]fitted
}

// dragDistance is how far a press moves before it is a drag: less is the jitter
// of a click, which must select one cell.
const dragDistance = 12

// Edit opens the editor on a cell in the next paint, with its text selected, and
// scrolls to it, so the cell can be in a row added since the last one. The
// selection stays. It does nothing on a cell that cannot be edited.
func (g *State) Edit(cell Cell) { g.asked, g.asking = cell, true }

// Editing is the cell being edited, and false when none is.
func (g *State) Editing() (Cell, bool) { return g.editAt, g.editing }

// EditedText is the text in the editor.
func (g *State) EditedText() string { return g.field.Text() }

// CellRect is where the last paint put a cell, in window coordinates, and false
// for a cell no part of which was on screen.
func (g *State) CellRect(cell Cell) (gfx.Rect, bool) {
	if cell.Row < 0 || cell.Row >= g.spec.Rows || cell.Column < 0 || cell.Column+1 >= len(g.lefts) {
		return gfx.Rect{}, false
	}
	r := g.rectOf(cell)
	if r.X+r.Width <= g.body.X+g.style.HeadingWidth || r.X >= g.body.X+g.body.Width ||
		r.Y+r.Height <= g.body.Y || r.Y >= g.body.Y+g.body.Height {
		return gfx.Rect{}, false
	}
	return r, true
}

func (g *State) rectOf(cell Cell) gfx.Rect {
	left := g.lefts[cell.Column]
	return gfx.Rect{
		X: g.body.X + left - g.Scroll.OffsetX, Y: g.body.Y + g.rowTop(cell.Row),
		Width: g.lefts[cell.Column+1] - left, Height: g.style.RowHeight,
	}
}

// rowTop is a row's top from the top of the body. It is worked out in float64:
// the product of a large row number and a height has no room for fractions in a
// float32.
func (g *State) rowTop(row int) float32 {
	return float32(float64(row)*float64(g.style.RowHeight) - float64(g.Scroll.Offset))
}

// Reveal scrolls as little as it takes to show the whole of a cell.
func (g *State) Reveal(cell Cell) {
	g.measure()
	if cell.Column < 0 || cell.Column+1 >= len(g.lefts) {
		return
	}
	left, right := g.lefts[cell.Column], g.lefts[cell.Column+1]
	if left < g.Scroll.OffsetX+g.style.HeadingWidth {
		g.Scroll.ScrollToX(left - g.style.HeadingWidth)
	} else if right > g.Scroll.OffsetX+g.Scroll.ViewportWidth {
		g.Scroll.ScrollToX(right - g.Scroll.ViewportWidth)
	}
	top := float32(cell.Row) * g.style.RowHeight
	if top < g.Scroll.Offset {
		g.scrollTo(top)
	} else if bottom := top + g.style.RowHeight; bottom > g.Scroll.Offset+g.Scroll.Viewport {
		g.scrollTo(bottom - g.Scroll.Viewport)
	}
}

func (g *State) scrollTo(offset float32) {
	g.Scroll.ScrollTo(min(max(offset, 0), g.Scroll.Max()))
}

// measure tells the scroll position the size of the content, which a change of
// the rows or columns since the last paint has moved.
func (g *State) measure() {
	g.lefts = append(g.lefts[:0], g.style.HeadingWidth)
	x := g.style.HeadingWidth
	for i := range g.spec.Columns {
		x += max(g.spec.Columns[i].Width, 0)
		g.lefts = append(g.lefts, x)
	}
	g.Scroll.ContentWidth = x
	g.Scroll.Content = float32(g.spec.Rows) * g.style.RowHeight
}

// Declare declares the grid and returns its box; give it a size.
func (g *State) Declare(spec Spec) ui.Box {
	g.spec, g.style = spec, spec.Style.resolve(ui.PageTheme())
	if g.draw == nil {
		g.draw, g.editKey = g.paint, g.onEditKey
		g.input = ui.Handlers{Role: gfx.RoleGroup, Pointer: g.onPointer, Key: g.onKey, Scroll: g.onScroll}
	}
	g.measure()
	g.Selection.clamp(spec.Rows, len(spec.Columns))
	if g.editing && (g.editAt.Row >= spec.Rows || g.editAt.Column >= len(spec.Columns)) {
		g.editing = false
	}
	if g.asking {
		g.asking = false
		if g.editable(g.asked) {
			g.begin(g.asked, Range{g.asked, g.asked}, g.editText(g.asked), false)
			g.Reveal(g.asked)
		}
	}
	g.dragScroll(ui.Canvas())

	var control ui.Box
	outer := ui.Stack().Children(func() {
		ui.Part("cells")
		g.id = ui.ID()
		ui.Part("cells")
		control = ui.Control(spec.Label, &g.input).Fill().Draw(g.draw)
		if g.editing {
			g.declareEditor()
		}
	})
	g.declareShortcuts(control)
	return outer
}

func (g *State) declareShortcuts(control ui.Box) {
	page := ui.CurrentPage()
	selected, ok := g.Selection.Range()
	if control.Shortcut(ui.Primary, "c") && ok {
		ui.After(func() {
			if value, ok := g.copied(selected); ok {
				_ = page.WriteClipboardText(value)
			}
		})
	}
	if control.Shortcut(ui.Primary, "a") && g.spec.Rows > 0 && len(g.spec.Columns) > 0 {
		g.Selection.Select(Cell{})
		g.Selection.Extend(Cell{g.spec.Rows - 1, len(g.spec.Columns) - 1})
	}
	if g.spec.Editable == nil {
		return
	}
	if clear := g.spec.Clear; control.Shortcut(ui.Primary, "x") && ok && clear != nil {
		ui.After(func() {
			if value, ok := g.copied(selected); ok && page.WriteClipboardText(value) == nil {
				clear(selected)
			}
		})
	}
	if paste := g.spec.Paste; control.Shortcut(ui.Primary, "v") && ok && paste != nil {
		ui.After(func() { _ = page.ReadClipboardText(func(value string) { paste(selected, value) }) })
	}
	if undo := g.spec.Undo; control.Shortcut(ui.Primary, "z") && undo != nil {
		ui.After(undo)
	}
	if redo := g.spec.Redo; redo != nil {
		shifted := control.Shortcut(ui.Primary|gfx.ModifierShift, "z")
		if control.Shortcut(gfx.ModifierControl, "y") || shifted {
			ui.After(redo)
		}
	}
}

func (g *State) copied(r Range) (string, bool) {
	if g.spec.Copy != nil {
		return g.spec.Copy(r)
	}
	rows := make([][]string, 0, r.Rows())
	for row := r.From.Row; row <= r.To.Row; row++ {
		cells := make([]string, 0, r.Columns())
		for column := r.From.Column; column <= r.To.Column; column++ {
			cells = append(cells, g.spec.Text(Cell{row, column}))
		}
		rows = append(rows, cells)
	}
	return FormatTSV(rows), true
}

func (g *State) editable(cell Cell) bool {
	return g.spec.Editable != nil && g.spec.Commit != nil && cell.Row >= 0 && cell.Row < g.spec.Rows &&
		cell.Column >= 0 && cell.Column < len(g.spec.Columns) && g.spec.Editable(cell)
}

func (g *State) editText(cell Cell) string {
	if g.spec.EditText != nil {
		return g.spec.EditText(cell)
	}
	return g.spec.Text(cell)
}

// begin opens the editor on cell with value: all of it selected, or, for an edit
// the user began by typing, the caret after what was typed.
func (g *State) begin(cell Cell, target Range, value string, typed bool) {
	g.editing, g.editAt, g.edited, g.typed = true, cell, target, typed
	g.focus, g.held, g.pressed, g.dragging = true, false, false, false
	g.field.SetText(value)
	editor := g.field.GetEditor()
	end := editor.RuneCount()
	if typed {
		editor.SetSelection(text.Range{Start: end, End: end})
	} else {
		editor.SetSelection(text.Range{End: end})
	}
}

// beginSelected edits the selection: its cell, or, when it has several, the first
// that can be edited, for all of them.
func (g *State) beginSelected(typed string, isTyped bool) bool {
	selected, ok := g.Selection.Range()
	if !ok || g.editing {
		return false
	}
	if selected.Cells() == 1 {
		if !g.editable(selected.From) {
			return false
		}
		value := typed
		if !isTyped {
			value = g.editText(selected.From)
		}
		g.begin(selected.From, selected, value, isTyped)
		return true
	}
	for row := selected.From.Row; row <= selected.To.Row; row++ {
		for column := selected.From.Column; column <= selected.To.Column; column++ {
			if cell := (Cell{row, column}); g.editable(cell) {
				g.begin(cell, selected, typed, isTyped)
				return true
			}
		}
	}
	return false
}

// finish closes the editor, and applies what it holds when keep is set.
func (g *State) finish(keep bool) {
	if !g.editing {
		return
	}
	g.editing, g.focus, g.held = false, false, false
	if keep {
		g.spec.Commit(g.edited, g.field.Text())
	}
}

// declareEditor puts the editor over its cell, inside the part of the grid the
// cells scroll in. An editor that loses the keyboard keeps what was typed.
func (g *State) declareEditor() {
	if g.body.Width <= g.style.HeadingWidth {
		return
	}
	cell := g.rectOf(g.editAt)
	left, header := g.style.HeadingWidth, g.style.HeaderHeight
	ui.Stack().Absolute().Left(left).Top(header).Width(g.body.Width - left).Height(g.body.Height).Clip().Children(func() {
		line, fill := g.style.EditLine, g.style.Background
		if g.typed {
			fill = g.style.Selected
		}
		ui.Part("editor")
		field := ui.TextField(&g.field, g.spec.Columns[g.editAt.Column].Title, "").
			Absolute().Left(cell.X-g.body.X-left).Top(cell.Y-g.body.Y).Width(cell.Width).Height(cell.Height).
			Radius(0).Border(2, line).Background(fill).FontSize(g.style.FontSize).FontFace(g.style.Face).OnKey(g.editKey)
		if g.spec.Columns[g.editAt.Column].Right {
			field = field.TextEnd()
		}
		if g.focus {
			g.focus = false
			field.RequestFocus()
		}
	})
	if g.field.HasEditFocus() {
		g.held = true
	} else if g.held {
		// This paint delivers no event, so the edit is applied here, and the next
		// one declares the page with it.
		g.finish(true)
		ui.Canvas().RequestFrame()
	}
}

// onEditKey ends the edit: Enter keeps it, Escape drops it, and both give the
// keyboard back to the grid. Tab is left to the page, which moves on from the
// editor; losing the keyboard then keeps the edit.
func (g *State) onEditKey(event gfx.KeyEvent) gfx.EventResult {
	switch event.Key {
	case gfx.KeyEnter:
		g.finish(true)
	case gfx.KeyEscape:
		g.finish(false)
	default:
		return gfx.EventResult{}
	}
	return gfx.EventResult{Handled: true, Repaint: true, Focus: g.id}
}

func (g *State) onKey(event gfx.KeyEvent) gfx.EventResult {
	if event.Release || g.editing {
		return gfx.EventResult{}
	}
	took := gfx.EventResult{Handled: true, Repaint: true}
	selected, ok := g.Selection.Range()
	if !ok {
		return gfx.EventResult{}
	}
	shift := event.Modifiers&gfx.ModifierShift != 0
	primary := event.Modifiers&ui.Primary != 0
	plain := event.Modifiers&^gfx.ModifierShift == 0

	from := selected.From
	if shift {
		from = g.Selection.focus
	}
	to := from
	last := Cell{g.spec.Rows - 1, len(g.spec.Columns) - 1}
	switch event.Key {
	case gfx.KeyUp:
		to.Row--
	case gfx.KeyDown:
		if g.spec.Below != nil && g.spec.Editable != nil && event.Modifiers == 0 && selected.Cells() == 1 && from.Row == last.Row {
			g.spec.Below()
			return took
		}
		to.Row++
	case gfx.KeyLeft:
		to.Column--
	case gfx.KeyRight:
		to.Column++
	case gfx.KeyHome:
		to.Column = 0
		if primary {
			to.Row = 0
		}
	case gfx.KeyEnd:
		to.Column = last.Column
		if primary {
			to.Row = last.Row
		}
	case gfx.KeyPageUp:
		to.Row -= g.pageRows()
	case gfx.KeyPageDown:
		to.Row += g.pageRows()
	case gfx.KeyEnter, gfx.KeyF2:
		if event.Modifiers != 0 || !g.beginSelected("", false) {
			return gfx.EventResult{}
		}
		return took
	case gfx.KeyDelete, gfx.KeyBackspace:
		if event.Modifiers != 0 || g.spec.Editable == nil || g.spec.Clear == nil {
			return gfx.EventResult{}
		}
		g.spec.Clear(selected)
		return took
	case gfx.KeyEscape:
		if g.spec.Editable == nil || g.spec.Revert == nil || selected.Cells() != 1 {
			return gfx.EventResult{}
		}
		g.spec.Revert(selected.From)
		return took
	default:
		value := event.Typed
		if value == "" {
			value = event.Text
		}
		if event.Key == gfx.KeySpace && value == "" {
			value = " "
		}
		if !plain || value == "" || value[0] < ' ' || !g.beginSelected(value, true) {
			return gfx.EventResult{}
		}
		return took
	}
	to.Row = min(max(to.Row, 0), last.Row)
	to.Column = min(max(to.Column, 0), last.Column)
	if shift {
		g.Selection.Extend(to)
	} else {
		g.Selection.Select(to)
	}
	if event.Key == gfx.KeyPageUp || event.Key == gfx.KeyPageDown {
		// The page turns with the cell, which keeps its place on screen.
		g.scrollTo(g.Scroll.Offset + float32(to.Row-from.Row)*g.style.RowHeight)
	}
	g.Reveal(to)
	return took
}

func (g *State) pageRows() int { return max(int(g.Scroll.Viewport/g.style.RowHeight), 1) }

func (g *State) onScroll(event gfx.ScrollEvent) gfx.EventResult {
	if event.Modifiers&gfx.ModifierShift != 0 && event.DeltaX == 0 {
		event.DeltaX, event.DeltaY = event.DeltaY, 0
	}
	return g.Scroll.Wheel(event)
}

// cellAt is the cell under a point. clamped takes a point outside the cells for
// the nearest one, as a drag that leaves them does.
func (g *State) cellAt(at gfx.Point, clamped bool) (Cell, bool) {
	columns := len(g.lefts) - 1
	if g.spec.Rows == 0 || columns < 1 || g.style.RowHeight <= 0 {
		return Cell{}, false
	}
	left, right := g.body.X+g.style.HeadingWidth, g.body.X+g.body.Width
	top, bottom := g.body.Y, g.body.Y+g.body.Height
	if !clamped && (at.X < left || at.X >= right || at.Y < top || at.Y >= bottom) {
		return Cell{}, false
	}
	x := min(max(at.X, left), right-1) - g.body.X + g.Scroll.OffsetX
	y := float64(min(max(at.Y, top), bottom-1)-g.body.Y) + float64(g.Scroll.Offset)
	cell := Cell{Row: int(y / float64(g.style.RowHeight)), Column: 0}
	for cell.Column < columns && x >= g.lefts[cell.Column+1] {
		cell.Column++
	}
	if !clamped && (cell.Row >= g.spec.Rows || cell.Column >= columns) {
		return Cell{}, false
	}
	return Cell{min(cell.Row, g.spec.Rows-1), min(cell.Column, columns-1)}, true
}

func (g *State) onPointer(event gfx.PointerEvent) gfx.EventResult {
	at := gfx.Point{X: event.X, Y: event.Y}
	switch event.Kind {
	case gfx.PointerDown:
		if event.Button != gfx.PointerButtonPrimary {
			return gfx.EventResult{}
		}
		g.finish(true)
		took := gfx.EventResult{Handled: true, Repaint: true, Focus: g.id}
		if event.Target != g.id {
			return gfx.EventResult{Repaint: true} // a heading or a scrollbar
		}
		cell, ok := g.cellAt(at, false)
		if !ok {
			return took
		}
		if event.DoubleClick() && g.editable(cell) {
			g.Selection.Select(cell)
			g.begin(cell, Range{cell, cell}, g.editText(cell), false)
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		g.pressed, g.dragging, g.press, g.pointer = true, false, at, at
		if event.Modifiers&gfx.ModifierShift != 0 {
			g.pressed = false
			g.Selection.Extend(cell)
		} else {
			g.Selection.Select(cell)
		}
		return took
	case gfx.PointerMove:
		if !g.pressed {
			return gfx.EventResult{Repaint: g.hoverAt(at)}
		}
		g.pointer = at
		dx, dy := at.X-g.press.X, at.Y-g.press.Y
		if !g.dragging && dx*dx+dy*dy < dragDistance*dragDistance {
			return gfx.EventResult{Handled: true}
		}
		g.dragging = true
		g.extendToPointer()
		return gfx.EventResult{Handled: true, Repaint: true}
	case gfx.PointerUp:
		if !g.pressed {
			return gfx.EventResult{}
		}
		g.pointer = at
		if g.dragging {
			g.extendToPointer()
		}
		g.pressed, g.dragging = false, false
		return gfx.EventResult{Handled: true, Repaint: true}
	case gfx.PointerExit:
		// A press the system took away never gets its release.
		changed := g.hovering || g.pressed
		g.hovering, g.pressed, g.dragging = false, false, false
		return gfx.EventResult{Repaint: changed}
	}
	return gfx.EventResult{}
}

func (g *State) hoverAt(at gfx.Point) bool {
	cell, ok := g.cellAt(at, false)
	if ok == g.hovering && cell == g.hover {
		return false
	}
	g.hover, g.hovering = cell, ok
	return true
}

func (g *State) extendToPointer() {
	if cell, ok := g.cellAt(g.pointer, true); ok {
		g.Selection.Extend(cell)
	}
}

// edge is how close to an edge a drag scrolls the grid, and edgeSpeed how fast at
// the edge and past it, in pixels a second.
const (
	edge      = float32(40)
	edgeSpeed = float32(28 * 60)
)

// dragScroll scrolls while a drag holds the pointer near an edge, faster the
// nearer it is, and takes the selection along.
func (g *State) dragScroll(canvas *gfx.Canvas) {
	if !g.dragging {
		g.stepAt = 0
		return
	}
	vx := edgeVelocity(g.pointer.X, g.body.X, g.body.X+g.body.Width)
	vy := edgeVelocity(g.pointer.Y, g.body.Y, g.body.Y+g.body.Height)
	x := min(max(g.Scroll.OffsetX+vx, 0), g.Scroll.MaxX())
	y := min(max(g.Scroll.Offset+vy, 0), g.Scroll.Max())
	if (vx == 0 || x == g.Scroll.OffsetX) && (vy == 0 || y == g.Scroll.Offset) {
		g.stepAt = 0
		return
	}
	now := canvas.Now()
	if g.stepAt != 0 {
		seconds := float32(min(now-g.stepAt, 50*time.Millisecond).Seconds())
		g.Scroll.ScrollToX(min(max(g.Scroll.OffsetX+vx*seconds, 0), g.Scroll.MaxX()))
		g.scrollTo(g.Scroll.Offset + vy*seconds)
		g.extendToPointer()
	}
	g.stepAt = now
	canvas.RequestFrame()
}

func edgeVelocity(at, from, to float32) float32 {
	if near := from + edge - at; near > 0 {
		return -edgeSpeed * min(near/edge, 1)
	}
	if near := at - (to - edge); near > 0 {
		return edgeSpeed * min(near/edge, 1)
	}
	return 0
}
