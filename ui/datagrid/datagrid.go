// Package datagrid is a grid of cells the user selects, copies, pastes and edits
// in place, as in a spreadsheet: the result of a query, a table of records. It
// paints only the cells on screen, under a header and beside a column of row
// headings that both stay put while the cells scroll.
//
// ui.Table is a list of rows, each an option the user chooses. A datagrid is one
// control over a rectangle of cells: a drag or Shift selects a block, a heading its
// row or column, and a click with Primary adds to what is selected; the arrows,
// Home, End, PageUp and PageDown move through the cells, Primary+C and Primary+V
// carry them as tab-separated text, and a double click, Enter, F2 or typing edits one.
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
	// Marks are icons before the buttons that tell what holds for the column, such
	// as a filter in effect. A press on one is a press on the heading.
	Marks []HeaderMark
	// Buttons are at the end of the title line; Spec.PressButton hears of a press.
	Buttons []HeaderButton
	// Hint is what a tooltip over the heading shows.
	Hint string
	// Fill and Outline mark the heading, such as one that a search has found.
	Fill, Outline gfx.Color
}

// HeaderMark is an icon in a column's heading, in a color of its own.
type HeaderMark struct {
	Icon  *gfx.Icon
	Color gfx.Color
}

// HeaderButton is a small button in a column's heading: to sort by it, to filter it.
type HeaderButton struct {
	Icon *gfx.Icon
	// Label names the button for assistive technology.
	Label string
	// On fills the button in the style's Accent, for a sort or a filter in effect.
	On bool
}

// Look is how one cell differs from the grid's own colors. A color whose Alpha is
// zero leaves the grid's.
type Look struct {
	Color  gfx.Color
	Italic bool
	// Fill is painted over the row's surface, and SelectedFill instead of the
	// grid's selection when the cell is selected: a changed cell shows both.
	Fill, SelectedFill gfx.Color
	// Outline is a frame inside the cell, such as around the match a search is at.
	Outline gfx.Color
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
	// HeadingNote is a smaller line under the heading, which then begins at its left
	// edge: a row that is a field and not a record has a name and a type.
	HeadingNote      string
	HeadingNoteColor gfx.Color
	// Strike rules through the text of the row, for one that is to be deleted.
	Strike bool
	// Opacity lets the row fade into the background; zero is a solid row.
	Opacity float32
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
	// HeaderHover is a heading under the pointer, and Accent a header button that is
	// on, with AccentText on it.
	HeaderHover, Accent, AccentText gfx.Color
	// SelectedRow is a row selected by its heading, Reached the headings of the rows a
	// selection of columns runs through, and Marker the bar before a selected row.
	SelectedRow, Reached, Marker gfx.Color
	// Heading is the surface of the rows' headings; zero is Background.
	Heading gfx.Color
	// FrozenEdge is the line after the frozen columns.
	FrozenEdge gfx.Color
	// FrozenHeader is behind the titles of the frozen columns; Header if not set.
	FrozenHeader gfx.Color
}

// Spec is what a grid shows and what it asks of the application, given again in
// every paint.
type Spec struct {
	// Label names the grid for assistive technology.
	Label   string
	Columns []Column
	Rows    int
	// Frozen is how many of the first columns stay beside the headings of the rows while
	// the others scroll. They all scroll when there would be no room for the rest.
	Frozen int
	// Corner is the text over the rows' headings; empty is "#".
	Corner string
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
	// Commit applies what was typed: to one cell, or to every cell of the
	// selection when the edit began on a selection of several. For an editor that
	// lost the keyboard it runs while the grid is being declared.
	Commit func(Area, string)
	// Choices are the values a cell can be set to, when they are few: editing the
	// cell then opens a list of them instead of an editor, and Choose applies the
	// one the user picks. No choices leave the editor.
	Choices func(Cell) []string
	Choose  func(Cell, int)
	// Paste applies clipboard text to the selection, a block or whole columns.
	// ParseTSV splits it.
	Paste func(Area, string)
	// Clear empties cells, for Delete, Backspace and a cut.
	Clear func(Area)
	// Fill is a drag of the handle at the lower right corner of the selection, from the
	// last selected cell down to a row. The handle is there while cells of one column are
	// selected and FillFrom allows it for the last of them.
	FillFrom func(Cell) bool
	Fill     func(from Cell, to int)
	// DeleteRows is Delete and Backspace on rows selected by their headings; nil
	// clears their cells.
	DeleteRows func(rows []int)
	// Copy is the text a copy puts on the clipboard, and false when there is none
	// to put there; nil is the cells' Text as FormatTSV writes it, for cells that
	// make a block.
	Copy func(Area) (string, bool)
	// Undo and Redo take back and restore the last change.
	Undo, Redo func()
	// Revert takes back the change of one cell for Escape on the grid.
	Revert func(Cell)
	// Below is called for Down on the last row, where there is no row to move
	// to: a grid that takes new records adds one here.
	Below func()

	// Resize is a drag of a column's right edge to a new width, and Fit a double
	// click on it. Without Resize the widths are fixed.
	Resize func(column int, width float32)
	Fit    func(column int)
	// Move is a drag of a column's heading: the column from is to be where to is. Without
	// it the columns stay in their places.
	Move func(from, to int)
	// PressButton is a press on a button of a heading, which was painted at rect.
	PressButton func(column, button int, rect gfx.Rect)
	// CellButton is a button at the right of the cell under the pointer, such as one that
	// shows the whole value; nil is none.
	CellButton *CellButton
	// Menu is the context menu of the cells and the headings. A secondary press outside
	// the selection selects the cell, or the row or column by its heading, first;
	// State.MenuCell tells what was pressed.
	Menu func(*ui.MenuItems)
}

// CellButton is an action on one cell.
type CellButton struct {
	Icon  *gfx.Icon
	Label string
	// Press is called for the cell the button is in.
	Press func(Cell)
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
	// bounds is where it put the whole grid.
	bounds gfx.Rect

	// pressed is a press on a cell or a row's heading being held, dragging whether
	// it has moved far enough to be a drag, and pointer where it is now.
	pressed, dragging bool
	press, pointer    gfx.Point
	byRow             bool // the press is on a row's heading
	rows              rowDrag
	stepAt            time.Duration
	hover             Cell
	hovering          bool

	// filling is a drag of the fill handle of a cell, and filled the last row it reaches,
	// which is the cell's own while it reaches none.
	filling  bool
	fillFrom Cell
	filled   int

	menuAt   Cell // what the context menu was opened on
	headMenu bool // it is open, on the heading of a column

	// resizing is a drag of the right edge of a column that was from wide.
	resizing bool
	resized  int
	from     float32

	// carried is a column whose heading is held, and carrying whether it has moved.
	held     bool
	carrying bool
	carried  int

	field   ui.Field
	editing bool
	edited  Area // what Commit is given
	editAt  Cell // the cell the editor covers
	typed   bool // the edit began by typing, which replaced the value
	focus   bool // the next declaration gives the editor the keyboard
	typing  bool // the editor has had the keyboard
	asked   Cell // the cell Edit asked for, while asking
	asking  bool
	// choices are what the cell at editAt can be set to while a list of them is open.
	choices  []string
	choosing bool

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

// MenuCell is what the context menu was opened on. The heading of a row is in column
// -1, and the heading of a column in row -1.
func (g *State) MenuCell() Cell { return g.menuAt }

// EditedText is the text in the editor.
func (g *State) EditedText() string { return g.field.Text() }

// CellRect is where the last paint put a cell, in window coordinates, and false
// for a cell no part of which was on screen.
func (g *State) CellRect(cell Cell) (gfx.Rect, bool) {
	if cell.Row < 0 || cell.Row >= g.spec.Rows || cell.Column < 0 || cell.Column+1 >= len(g.lefts) {
		return gfx.Rect{}, false
	}
	r := g.rectOf(cell)
	if r.X+r.Width <= g.body.X+g.fixed(cell.Column) || r.X >= g.body.X+g.body.Width ||
		r.Y+r.Height <= g.body.Y || r.Y >= g.body.Y+g.body.Height {
		return gfx.Rect{}, false
	}
	return r, true
}

// HeadingRect is where the heading of a column is, in window coordinates.
func (g *State) HeadingRect(column int) gfx.Rect {
	return gfx.Rect{
		X: g.columnX(column), Y: g.bounds.Y,
		Width: g.lefts[column+1] - g.lefts[column], Height: g.style.HeaderHeight,
	}
}

func (g *State) rectOf(cell Cell) gfx.Rect {
	return gfx.Rect{
		X: g.columnX(cell.Column), Y: g.body.Y + g.rowTop(cell.Row),
		Width: g.lefts[cell.Column+1] - g.lefts[cell.Column], Height: g.style.RowHeight,
	}
}

// frozen is how many columns do not scroll: those of the spec, unless they would leave
// no room for the others.
func (g *State) frozen() int {
	count := min(max(g.spec.Frozen, 0), len(g.spec.Columns))
	if count > 0 && g.lefts[count] > g.Scroll.ViewportWidth-minScrolled && g.Scroll.ViewportWidth > 0 {
		return 0
	}
	return count
}

// minScrolled is the least room for the columns that scroll.
const minScrolled = 60

// fixed is what covers a column from the left of the grid: the headings, and for one that
// scrolls the frozen columns too.
func (g *State) fixed(column int) float32 {
	if frozen := g.frozen(); column >= frozen {
		return g.lefts[frozen]
	}
	return g.style.HeadingWidth
}

// columnX is where a column starts in window coordinates.
func (g *State) columnX(column int) float32 {
	x := g.body.X + g.lefts[column]
	if column >= g.frozen() {
		x -= g.Scroll.OffsetX
	}
	return x
}

// rowTop is a row's top from the top of the body. It is worked out in float64:
// the product of a large row number and a height has no room for fractions in a
// float32.
func (g *State) rowTop(row int) float32 {
	return float32(float64(row)*float64(g.style.RowHeight) - float64(g.Scroll.Offset))
}

// Reveal scrolls as little as it takes to show the whole of a cell.
func (g *State) Reveal(cell Cell) {
	if g.measure(); cell.Column < 0 || cell.Column+1 >= len(g.lefts) {
		return
	}
	g.RevealColumn(cell.Column)
	top := float32(cell.Row) * g.style.RowHeight
	if top < g.Scroll.Offset {
		g.scrollTo(top)
	} else if bottom := top + g.style.RowHeight; bottom > g.Scroll.Offset+g.Scroll.Viewport {
		g.scrollTo(bottom - g.Scroll.Viewport)
	}
}

// RevealColumn scrolls as little as it takes to show the whole of a column.
func (g *State) RevealColumn(column int) {
	if g.measure(); column < 0 || column+1 >= len(g.lefts) {
		return
	}
	if column < g.frozen() {
		return
	}
	left, right := g.lefts[column], g.lefts[column+1]
	if fixed := g.fixed(column); left < g.Scroll.OffsetX+fixed {
		g.Scroll.ScrollToX(left - fixed)
	} else if right > g.Scroll.OffsetX+g.Scroll.ViewportWidth {
		g.Scroll.ScrollToX(right - g.Scroll.ViewportWidth)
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
	if (g.editing || g.choosing) && (g.editAt.Row >= spec.Rows || g.editAt.Column >= len(spec.Columns)) {
		g.editing, g.choosing = false, false
	}
	if g.asking {
		g.asking = false
		if g.editable(g.asked) {
			g.begin(g.asked, Area{{g.asked, g.asked}}, g.editText(g.asked), false)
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
		if g.choosing {
			g.declareChoices()
		}
	})
	if spec.Menu != nil {
		ui.ContextMenu(control, spec.Menu)
		// The headings of the columns are parts of their own, which a press on does not
		// reach the menu of the cells from.
		ui.MenuAt(&g.headMenu, gfx.Rect{X: g.press.X, Y: g.press.Y}, spec.Menu)
	}
	g.declareShortcuts(control)
	return outer
}

func (g *State) declareShortcuts(control ui.Box) {
	page := ui.CurrentPage()
	selected := g.Selection.Area()
	_, block := g.Selection.Range()
	if control.Shortcut(ui.Primary, "c") && len(selected) > 0 {
		ui.After(func() {
			if value, ok := g.copied(selected); ok {
				_ = page.WriteClipboardText(value)
			}
		})
	}
	if control.Shortcut(ui.Primary, "a") {
		g.selectAll()
	}
	if g.spec.Editable == nil {
		return
	}
	if clear := g.spec.Clear; control.Shortcut(ui.Primary, "x") && block && clear != nil {
		ui.After(func() {
			if value, ok := g.copied(selected); ok && page.WriteClipboardText(value) == nil {
				clear(selected)
			}
		})
	}
	if paste := g.spec.Paste; control.Shortcut(ui.Primary, "v") && (block || len(g.Selection.columns) > 0) && paste != nil {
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

func (g *State) selectAll() {
	if g.spec.Rows > 0 && len(g.spec.Columns) > 0 {
		g.Selection.Select(Cell{})
		g.Selection.Extend(Cell{g.spec.Rows - 1, len(g.spec.Columns) - 1})
	}
}

func (g *State) copied(area Area) (string, bool) {
	if g.spec.Copy != nil {
		return g.spec.Copy(area)
	}
	rows, columns, ok := area.Block()
	if !ok {
		return "", false
	}
	block := make([][]string, 0, len(rows))
	for _, row := range rows {
		cells := make([]string, 0, len(columns))
		for _, column := range columns {
			cells = append(cells, g.spec.Text(Cell{row, column}))
		}
		block = append(block, cells)
	}
	return FormatTSV(block), true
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
func (g *State) begin(cell Cell, target Area, value string, typed bool) {
	g.pressed, g.dragging, g.choosing = false, false, false
	if g.spec.Choices != nil && target.Cells() == 1 {
		if g.choices = g.spec.Choices(cell); len(g.choices) > 0 {
			g.editAt, g.choosing = cell, true
			return
		}
	}
	g.editing, g.editAt, g.edited, g.typed = true, cell, target, typed
	g.focus, g.typing = true, false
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
// that can be edited, for all of them. Only a block and whole columns are edited as
// one: typing over rows, or over cells picked here and there, changes nothing.
func (g *State) beginSelected(typed string, isTyped bool) bool {
	if g.editing || len(g.Selection.rows) > 0 || len(g.Selection.cells) > 0 {
		return false
	}
	if selected, ok := g.Selection.Range(); ok && selected.Cells() == 1 {
		if !g.editable(selected.From) {
			return false
		}
		value := typed
		if !isTyped {
			value = g.editText(selected.From)
		}
		g.begin(selected.From, Area{selected}, value, isTyped)
		return true
	}
	area := g.Selection.Area()
	if area.Cells() < 2 {
		return false
	}
	began := false
	area.Each(func(cell Cell) bool {
		if began = g.editable(cell); began {
			g.begin(cell, area, typed, isTyped)
		}
		return !began
	})
	return began
}

// finish closes the editor, and applies what it holds when keep is set.
func (g *State) finish(keep bool) {
	if !g.editing {
		return
	}
	g.editing, g.focus, g.typing = false, false, false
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
	left, header := g.fixed(g.editAt.Column), g.style.HeaderHeight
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
		g.typing = true
	} else if g.typing {
		// This paint delivers no event, so the edit is applied here, and the next
		// one declares the page with it.
		g.finish(true)
		ui.Canvas().RequestFrame()
	}
}

// declareChoices frames the cell and lists what it can be set to under it.
func (g *State) declareChoices() {
	cell := g.rectOf(g.editAt)
	left, header := g.fixed(g.editAt.Column), g.style.HeaderHeight
	ui.Stack().Absolute().Left(left).Top(header).Width(g.body.Width - left).Height(g.body.Height).Clip().Children(func() {
		ui.Column().Absolute().Left(cell.X-g.body.X-left).Top(cell.Y-g.body.Y).Width(cell.Width).Height(cell.Height).
			Border(2, g.style.EditLine)
	})
	ui.MenuAt(&g.choosing, cell, func(menu *ui.MenuItems) {
		menu.WidthRange(cell.Width, 320)
		menu.FontSize(g.style.FontSize)
		for i, choice := range g.choices {
			if menu.Item(choice).Chosen(choice == g.spec.Text(g.editAt)).Clicked() {
				g.spec.Choose(g.editAt, i)
			}
		}
	})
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
	if g.filling && event.Key == gfx.KeyEscape {
		g.filling = false
		return took
	}
	shift := event.Modifiers&gfx.ModifierShift != 0
	primary := event.Modifiers&ui.Primary != 0
	plain := event.Modifiers&^gfx.ModifierShift == 0
	switch event.Key {
	case gfx.KeyEnter, gfx.KeyF2:
		if event.Modifiers != 0 || !g.beginSelected("", false) {
			return gfx.EventResult{}
		}
		return took
	case gfx.KeyDelete, gfx.KeyBackspace:
		area := g.Selection.Area()
		if event.Modifiers != 0 || g.spec.Editable == nil || len(area) == 0 {
			return gfx.EventResult{}
		}
		if rows := g.Selection.Rows(); len(rows) > 0 && g.spec.DeleteRows != nil {
			g.spec.DeleteRows(rows)
		} else if g.spec.Clear != nil {
			g.spec.Clear(area)
		}
		return took
	case gfx.KeyUp, gfx.KeyDown, gfx.KeyLeft, gfx.KeyRight, gfx.KeyHome, gfx.KeyEnd, gfx.KeyPageUp, gfx.KeyPageDown, gfx.KeyEscape:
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

	// The rest moves from a cell or acts on one.
	selected, ok := g.Selection.Range()
	if !ok {
		return gfx.EventResult{}
	}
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
	case gfx.KeyEscape:
		if g.spec.Editable == nil || g.spec.Revert == nil || selected.Cells() != 1 {
			return gfx.EventResult{}
		}
		g.spec.Revert(selected.From)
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
	y := float64(min(max(at.Y, top), bottom-1)-g.body.Y) + float64(g.Scroll.Offset)
	cell := Cell{Row: int(y / float64(g.style.RowHeight)), Column: g.columnAt(at.X)}
	if !clamped && (cell.Row >= g.spec.Rows || cell.Column >= columns) {
		return Cell{}, false
	}
	return Cell{min(cell.Row, g.spec.Rows-1), min(cell.Column, columns-1)}, true
}

// columnAt is the column under x, the nearest one for a point beside the columns, and the
// number of columns for one after the last of them.
func (g *State) columnAt(x float32) int {
	x = min(max(x-g.body.X, g.style.HeadingWidth), g.body.Width-1)
	if x >= g.lefts[g.frozen()] {
		x += g.Scroll.OffsetX
	}
	column := 0
	for column < len(g.spec.Columns) && x >= g.lefts[column+1] {
		column++
	}
	return column
}

// headingAt is the row whose heading is under a point; clamped takes the nearest one
// for a point above or below them.
func (g *State) headingAt(at gfx.Point, clamped bool) (int, bool) {
	inside := at.X >= g.body.X && at.X < g.body.X+g.style.HeadingWidth
	cell, ok := g.cellAt(gfx.Point{X: g.body.X + g.style.HeadingWidth, Y: at.Y}, clamped)
	return cell.Row, ok && (inside || clamped)
}

func (g *State) onPointer(event gfx.PointerEvent) gfx.EventResult {
	at := gfx.Point{X: event.X, Y: event.Y}
	toggle, extend := event.Modifiers&ui.Primary != 0, event.Modifiers&gfx.ModifierShift != 0
	switch event.Kind {
	case gfx.PointerDown:
		switch event.Button {
		case gfx.PointerButtonPrimary:
		case gfx.PointerButtonSecondary:
			g.finish(true)
			if event.Target == g.id {
				g.selectForMenu(at)
			} else if part, ok := event.Target.In(g.input.Parts()); ok && part/headingParts < len(g.spec.Columns) {
				g.selectColumnForMenu(part / headingParts)
				g.headMenu, g.press = g.spec.Menu != nil, at
				return gfx.EventResult{Handled: true, Repaint: true, Focus: g.id}
			}
			return gfx.EventResult{Repaint: true, Focus: g.id}
		default:
			return gfx.EventResult{}
		}
		g.finish(true)
		took := gfx.EventResult{Handled: true, Repaint: true, Focus: g.id}
		if event.Target != g.id {
			if !g.pressHeader(event) {
				return gfx.EventResult{Repaint: true} // a scrollbar
			}
			return took
		}
		if row, ok := g.headingAt(at, false); ok {
			g.pressed, g.byRow, g.dragging, g.press, g.pointer = true, true, false, at, at
			g.rows = g.Selection.pressRow(row, toggle, extend)
			return took
		}
		cell, ok := g.cellAt(at, false)
		if !ok {
			return took
		}
		if event.DoubleClick() && !toggle && g.editable(cell) {
			g.Selection.Select(cell)
			g.begin(cell, Area{{cell, cell}}, g.editText(cell), false)
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		switch {
		case toggle:
			g.Selection.Toggle(cell)
		case extend:
			g.Selection.Extend(cell)
		default:
			g.pressed, g.byRow, g.dragging, g.press, g.pointer = true, false, false, at, at
			g.Selection.Select(cell)
		}
		return took
	case gfx.PointerMove:
		if g.filling {
			g.filled = g.fillAt(at)
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if g.resizing {
			g.spec.Resize(g.resized, g.from+at.X-g.press.X)
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if g.held {
			g.pointer = at
			g.carrying = g.carrying || max(at.X-g.press.X, g.press.X-at.X) >= dragDistance
			return gfx.EventResult{Handled: true, Repaint: g.carrying}
		}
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
		if g.filling {
			g.filling = false
			if to := g.fillAt(at); to > g.fillFrom.Row && g.spec.Fill != nil {
				g.spec.Fill(g.fillFrom, to)
			}
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if g.resizing {
			g.resizing = false
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if g.held {
			g.pointer = at
			if to := g.dropAt(); g.carrying && to != g.carried {
				g.spec.Move(g.carried, to)
			}
			g.held, g.carrying = false, false
			return gfx.EventResult{Handled: true, Repaint: true}
		}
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
		changed := g.hovering || g.pressed || g.resizing || g.held || g.filling
		g.filling = false
		g.hovering, g.pressed, g.dragging, g.resizing, g.held, g.carrying = false, false, false, false, false, false
		return gfx.EventResult{Repaint: changed}
	}
	return gfx.EventResult{}
}

// The parts of the control are numbered: each column has headingParts of them, its
// heading, its right edge and its buttons, and the corner and the scrollbars follow
// the last column's.
const (
	headingParts = 8
	edgePart     = 1
	buttonPart   = 2
	fillPart     = headingParts - 1 // of those after the last column
	cellPart     = headingParts - 2 // of those too
)

// fillable is the cell that has the fill handle.
func (g *State) fillable() (Cell, bool) {
	selected, ok := g.Selection.Range()
	if !ok || g.spec.FillFrom == nil || g.editing || g.choosing || g.dragging || selected.Columns() > 1 || !g.spec.FillFrom(selected.To) {
		return Cell{}, false
	}
	return selected.To, true
}

// fillAt is the row a drag of the fill handle reaches at a point: its own outside the cells
// and while the pointer has not left it.
func (g *State) fillAt(at gfx.Point) int {
	if cell, ok := g.cellAt(at, false); ok && at.Y > g.press.Y+3 {
		return max(cell.Row, g.fillFrom.Row)
	}
	return g.fillFrom.Row
}

func (g *State) headingID(column, part int) gfx.ID {
	return g.input.Parts().At(column*headingParts + part)
}

func (g *State) cornerID() gfx.ID { return g.headingID(len(g.spec.Columns), 0) }

// pressHeader acts on a press on a part of the header, and reports false for a part
// of the scrollbars.
func (g *State) pressHeader(event gfx.PointerEvent) bool {
	if event.Target == g.cornerID() {
		g.selectAll()
		return true
	}
	part, _ := event.Target.In(g.input.Parts())
	column, part := part/headingParts, part%headingParts
	if cell, ok := g.fillable(); ok && column == len(g.spec.Columns) && part == fillPart {
		g.filling, g.fillFrom, g.filled, g.press = true, cell, cell.Row, gfx.Point{X: event.X, Y: event.Y}
		return true
	}
	if column == len(g.spec.Columns) && part == cellPart {
		if button := g.spec.CellButton; button != nil && g.hovering {
			button.Press(g.hover)
		}
		return true
	}
	if column >= len(g.spec.Columns) {
		return false
	}
	switch part {
	case 0:
		g.Selection.SelectColumn(column, event.Modifiers&ui.Primary != 0, event.Modifiers&gfx.ModifierShift != 0)
		if g.spec.Move != nil && event.Modifiers == 0 {
			at := gfx.Point{X: event.X, Y: event.Y}
			g.held, g.carrying, g.carried, g.press, g.pointer = true, false, column, at, at
		}
	case edgePart:
		if !event.DoubleClick() {
			g.resizing, g.resized = true, column
			g.from, g.press = g.spec.Columns[column].Width, gfx.Point{X: event.X, Y: event.Y}
		} else if g.spec.Fit != nil {
			g.spec.Fit(column)
		}
	default:
		if g.spec.PressButton != nil {
			g.spec.PressButton(column, part-buttonPart, g.buttonRect(column, part-buttonPart))
		}
	}
	return true
}

// dropAt is the place the carried column gets when it is let go: that of the column under
// the pointer once the pointer is past its middle, else the place just before it.
func (g *State) dropAt() int {
	at := min(g.columnAt(g.pointer.X), len(g.spec.Columns)-1)
	middle := g.columnX(at) + (g.lefts[at+1]-g.lefts[at])/2
	switch {
	case at > g.carried && g.pointer.X < middle:
		at--
	case at < g.carried && g.pointer.X > middle:
		at++
	}
	return at
}

// selectForMenu selects what a context menu opened at a point is for, unless it is
// selected already.
func (g *State) selectForMenu(at gfx.Point) {
	if row, ok := g.headingAt(at, false); ok {
		g.menuAt = Cell{Row: row, Column: -1}
		if !g.Selection.rows[row] {
			g.Selection.SelectRows(row)
		}
	} else if cell, ok := g.cellAt(at, false); ok {
		if g.menuAt = cell; !g.Selection.Contains(cell) {
			g.Selection.Select(cell)
		}
	}
}

func (g *State) selectColumnForMenu(column int) {
	g.menuAt = Cell{Row: -1, Column: column}
	if !g.Selection.columns[column] {
		g.Selection.SelectColumn(column, false, false)
	}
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
	if g.byRow {
		if row, ok := g.headingAt(g.pointer, true); ok {
			g.Selection.dragRow(g.rows, row)
		}
		return
	}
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
	if !g.dragging && !g.carrying {
		g.stepAt = 0
		return
	}
	vx := edgeVelocity(g.pointer.X, g.body.X+g.lefts[g.frozen()]-g.style.HeadingWidth, g.body.X+g.body.Width)
	vy := edgeVelocity(g.pointer.Y, g.body.Y, g.body.Y+g.body.Height)
	if vx < 0 && g.press.X < g.body.X+g.lefts[g.frozen()] {
		vx = 0 // a drag within the frozen columns scrolls nothing
	}
	if g.carrying {
		vy = 0
	} else if g.byRow {
		vx = 0
	}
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
		if g.dragging {
			g.extendToPointer()
		}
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

// Finish closes the editor and keeps what was typed, for a command outside the grid
// that acts on its values: a button's click reaches the page before the editor has
// lost the keyboard.
func (g *State) Finish() { g.finish(true) }

// RequestFocus gives the grid the keyboard, such as after a dialog about its rows. Call it
// while painting, once the grid was declared.
func (g *State) RequestFocus() { ui.Canvas().RequestFocus(g.id) }

// Bounds is where the last paint put the grid, header included.
func (g *State) Bounds() gfx.Rect { return g.bounds }
