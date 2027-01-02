package datagrid_test

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/datagrid"
	"github.com/vivaui/viva/ui/desktop"
)

type cell = datagrid.Cell

// sheet is a grid of 40 rows and 8 columns of 100 pixels in a 480 by 300 window,
// so it scrolls both ways. Column 7 cannot be edited.
type sheet struct {
	t       *testing.T
	driver  *app.Driver
	grid    datagrid.State
	columns []datagrid.Column
	rows    int
	edits   map[cell]string
	commits []datagrid.Area
	after   ui.Field
	deleted []int
	pressed [2]int
	frozen  int
	moved   [][2]int
	fills   [][3]int
	menu    []cell // what the context menu was opened on, each time
	request bool   // the next paint gives the grid the keyboard
	button  *datagrid.CellButton
}

func openSheet(t *testing.T) *sheet {
	t.Helper()
	s := &sheet{t: t, rows: 40, edits: map[cell]string{}}
	for i := range 8 {
		s.columns = append(s.columns, datagrid.Column{Title: fmt.Sprintf("c%d", i), Width: 100, Right: i == 1})
	}
	page := ui.NewPage(ui.PageConfig{View: s.view})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 480, Height: 300}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	s.driver = driver
	s.must(driver.Paint())
	return s
}

func (s *sheet) text(c cell) string {
	if value, ok := s.edits[c]; ok {
		return value
	}
	return fmt.Sprintf("r%dc%d", c.Row, c.Column)
}

func (s *sheet) view() {
	ui.Column().Fill().Children(func() {
		s.grid.Declare(datagrid.Spec{
			Label: "Sheet", Columns: s.columns, Rows: s.rows, Text: s.text, Frozen: s.frozen, CellButton: s.button,
			Move:     func(from, to int) { s.moved = append(s.moved, [2]int{from, to}) },
			Editable: func(c cell) bool { return c.Column != 7 },
			Commit: func(area datagrid.Area, value string) {
				s.commits = append(s.commits, area)
				s.fill(area, value)
			},
			Paste: func(area datagrid.Area, value string) {
				from := area[0].From
				for i, row := range datagrid.ParseTSV(value) {
					for j, field := range row {
						s.edits[cell{Row: from.Row + i, Column: from.Column + j}] = field
					}
				}
			},
			Clear:       func(area datagrid.Area) { s.fill(area, "") },
			Revert:      func(c cell) { delete(s.edits, c) },
			DeleteRows:  func(rows []int) { s.deleted = rows },
			Resize:      func(column int, width float32) { s.columns[column].Width = max(width, 60) },
			Fit:         func(column int) { s.columns[column].Width = 75 },
			PressButton: func(column, button int, _ gfx.Rect) { s.pressed = [2]int{column, button} },
			Menu: func(menu *ui.MenuItems) {
				if last := len(s.menu) - 1; last < 0 || s.menu[last] != s.grid.MenuCell() {
					s.menu = append(s.menu, s.grid.MenuCell())
				}
				menu.Item("Entry")
			},
			Choices: func(c cell) []string {
				if c.Column != 6 {
					return nil
				}
				return []string{"none", "some"}
			},
			FillFrom: func(c cell) bool { return c.Column == 2 },
			Fill:     func(from cell, to int) { s.fills = append(s.fills, [3]int{from.Row, from.Column, to}) },
			Choose:   func(c cell, choice int) { s.edits[c] = fmt.Sprint("choice ", choice) },
			Below: func() {
				s.rows++
				s.grid.Edit(cell{Row: s.rows - 1})
			},
		}).FillWidth().Basis(0).Grow(1)
		if s.request {
			s.request = false
			s.grid.RequestFocus()
		}
		ui.TextField(&s.after, "After", "")
	})
}

func (s *sheet) fill(area datagrid.Area, value string) {
	area.Each(func(c cell) bool {
		s.edits[c] = value
		return true
	})
}

func (s *sheet) must(err error) {
	s.t.Helper()
	if err != nil {
		s.t.Fatal(err)
	}
}

func (s *sheet) at(c cell) (float32, float32) {
	s.t.Helper()
	r, ok := s.grid.CellRect(c)
	if !ok {
		s.t.Fatalf("cell %v is not on screen", c)
	}
	return r.X + r.Width/2, r.Y + r.Height/2
}

func (s *sheet) click(c cell) {
	s.t.Helper()
	x, y := s.at(c)
	s.must(s.driver.Press(x, y, gfx.PointerButtonPrimary))
	s.must(s.driver.Release(x, y, gfx.PointerButtonPrimary))
	s.must(s.driver.Paint())
}

func (s *sheet) key(modifiers gfx.Modifiers, keys ...gfx.Key) {
	s.t.Helper()
	for _, key := range keys {
		s.must(s.driver.Key(key, modifiers))
		s.must(s.driver.Paint())
	}
}

func (s *sheet) chord(character rune) {
	s.t.Helper()
	_, err := s.driver.ShortcutChord(keymap.Primary, character)
	s.must(err)
	s.must(s.driver.Paint())
}

func (s *sheet) selects(r0, c0, r1, c1 int) {
	s.t.Helper()
	want := datagrid.Range{From: cell{Row: r0, Column: c0}, To: cell{Row: r1, Column: c1}}
	if got, ok := s.grid.Selection.Range(); !ok || got != want {
		s.t.Fatalf("selected %v %v, want %v", got, ok, want)
	}
}

func (s *sheet) holds(want map[cell]string) {
	s.t.Helper()
	if !reflect.DeepEqual(s.edits, want) {
		s.t.Fatalf("edits are %v, want %v", s.edits, want)
	}
}

func TestDragSelectsTheRectangleAndClickJitterDoesNot(t *testing.T) {
	s := openSheet(t)
	x, y := s.at(cell{Row: 3, Column: 2})
	s.must(s.driver.Press(x, y, gfx.PointerButtonPrimary))
	s.must(s.driver.Move(x+8, y+8))
	s.selects(3, 2, 3, 2)
	tx, ty := s.at(cell{Row: 1, Column: 0})
	s.must(s.driver.Move(tx, ty))
	s.must(s.driver.Release(tx, ty, gfx.PointerButtonPrimary))
	s.selects(1, 0, 3, 2)
	if s.grid.Selection.Anchor() != (cell{Row: 3, Column: 2}) {
		t.Fatalf("the anchor moved to %v", s.grid.Selection.Anchor())
	}
}

func TestArrowsMoveFromTheTopLeftAndShiftFromTheFocus(t *testing.T) {
	s := openSheet(t)
	s.click(cell{Row: 2, Column: 2})
	s.key(gfx.ModifierShift, gfx.KeyDown, gfx.KeyDown, gfx.KeyRight)
	s.selects(2, 2, 4, 3)
	s.key(gfx.ModifierShift, gfx.KeyUp)
	s.selects(2, 2, 3, 3)
	s.key(0, gfx.KeyDown)
	s.selects(3, 2, 3, 2)
	s.key(0, gfx.KeyHome)
	s.selects(3, 0, 3, 0)
	s.key(0, gfx.KeyUp, gfx.KeyUp, gfx.KeyUp, gfx.KeyUp, gfx.KeyLeft)
	s.selects(0, 0, 0, 0)
}

func TestEndAndPagesRevealTheCell(t *testing.T) {
	s := openSheet(t)
	s.click(cell{Row: 1, Column: 1})
	s.key(0, gfx.KeyEnd)
	s.selects(1, 7, 1, 7)
	s.at(cell{Row: 1, Column: 7})
	if s.grid.Scroll.OffsetX != s.grid.Scroll.MaxX() {
		t.Fatalf("End scrolled to %v of %v", s.grid.Scroll.OffsetX, s.grid.Scroll.MaxX())
	}
	s.key(gfx.ModifierShift, gfx.KeyHome)
	s.selects(1, 0, 1, 7)
	if s.grid.Scroll.OffsetX != 0 {
		t.Fatalf("Shift+Home left the grid at %v", s.grid.Scroll.OffsetX)
	}
	s.key(keymap.Primary, gfx.KeyEnd)
	s.selects(39, 7, 39, 7)
	s.at(cell{Row: 39, Column: 7})
	s.key(keymap.Primary, gfx.KeyHome)
	page := int(s.grid.Scroll.Viewport / 26)
	s.key(0, gfx.KeyPageDown)
	s.selects(page, 0, page, 0)
	if want := float32(page * 26); s.grid.Scroll.Offset != want {
		t.Fatalf("PageDown scrolled to %v, want %v", s.grid.Scroll.Offset, want)
	}
}

func TestCopyAndPasteCarryTheBlock(t *testing.T) {
	s := openSheet(t)
	s.edits[cell{Row: 1, Column: 1}] = "two\nlines"
	s.click(cell{Row: 1, Column: 0})
	s.key(gfx.ModifierShift, gfx.KeyDown, gfx.KeyRight)
	s.driver.SetClipboard("")
	s.chord('c')
	if got, want := s.driver.Clipboard(), "r1c0\t\"two\nlines\"\nr2c0\tr2c1"; got != want {
		t.Fatalf("copied %q, want %q", got, want)
	}
	delete(s.edits, cell{Row: 1, Column: 1})
	s.driver.SetClipboard("a\tb\r\nc\td\r\n")
	s.click(cell{Row: 4, Column: 1})
	s.chord('v')
	s.holds(map[cell]string{{Row: 4, Column: 1}: "a", {Row: 4, Column: 2}: "b", {Row: 5, Column: 1}: "c", {Row: 5, Column: 2}: "d"})
	s.selects(4, 1, 4, 1)
}

func TestEnterEditsKeepsAndEscapeDrops(t *testing.T) {
	s := openSheet(t)
	at := cell{Row: 2, Column: 1}
	s.click(at)
	s.key(0, gfx.KeyEnter)
	if editing, ok := s.grid.Editing(); !ok || editing != at || s.grid.EditedText() != "r2c1" {
		t.Fatalf("Enter edits %v %v %q", editing, ok, s.grid.EditedText())
	}
	s.must(s.driver.Type("new"))
	s.key(0, gfx.KeyEnter)
	s.holds(map[cell]string{at: "new"})
	s.selects(2, 1, 2, 1)
	s.key(0, gfx.KeyF2)
	s.must(s.driver.Type("other"))
	s.key(0, gfx.KeyEscape)
	s.holds(map[cell]string{at: "new"})
	s.key(0, gfx.KeyRight) // the grid has the keyboard again
	s.selects(2, 2, 2, 2)
	s.key(0, gfx.KeyLeft, gfx.KeyEscape)
	s.holds(map[cell]string{})
}

func TestLeavingTheEditorKeepsWhatWasTyped(t *testing.T) {
	s := openSheet(t)
	s.click(cell{Row: 1, Column: 1})
	s.key(0, gfx.KeyEnter)
	s.must(s.driver.Type("tabbed"))
	s.key(0, gfx.KeyTab)
	s.holds(map[cell]string{{Row: 1, Column: 1}: "tabbed"})
	if _, editing := s.grid.Editing(); editing {
		t.Fatal("Tab left the editor open")
	}
	s.click(cell{Row: 3, Column: 1})
	s.key(0, gfx.KeyEnter)
	s.must(s.driver.Type("clicked"))
	s.click(cell{Row: 5, Column: 2})
	s.selects(5, 2, 5, 2)
	s.holds(map[cell]string{{Row: 1, Column: 1}: "tabbed", {Row: 3, Column: 1}: "clicked"})
}

func TestTypingReplacesAndFillsASelection(t *testing.T) {
	s := openSheet(t)
	s.click(cell{Row: 0, Column: 0})
	s.must(s.driver.Chord(0, "x"))
	s.must(s.driver.Paint())
	if s.grid.EditedText() != "x" {
		t.Fatalf("typing began the edit with %q", s.grid.EditedText())
	}
	s.must(s.driver.Type("y"))
	s.key(0, gfx.KeyEnter)
	s.holds(map[cell]string{{}: "xy"})
	s.key(gfx.ModifierShift, gfx.KeyRight)
	s.key(0, gfx.KeyEnter)
	s.must(s.driver.Type("all"))
	s.key(0, gfx.KeyEnter)
	s.holds(map[cell]string{{}: "all", {Column: 1}: "all"})
	s.key(0, gfx.KeyDelete)
	s.holds(map[cell]string{{}: "", {Column: 1}: ""})
}

func TestReadOnlyCellsAndTheRowBelow(t *testing.T) {
	s := openSheet(t)
	s.click(cell{Row: 1, Column: 1})
	s.key(0, gfx.KeyEnd, gfx.KeyEnter)
	if _, editing := s.grid.Editing(); editing {
		t.Fatal("a cell that cannot be edited opened an editor")
	}
	s.key(keymap.Primary, gfx.KeyEnd)
	s.key(0, gfx.KeyDown)
	if s.rows != 41 {
		t.Fatalf("Down on the last row left %d rows", s.rows)
	}
	if editing, ok := s.grid.Editing(); !ok || editing != (cell{Row: 40}) {
		t.Fatalf("the added row is not edited: %v %v", editing, ok)
	}
	s.at(cell{Row: 40})
	s.selects(39, 7, 39, 7)
}

func TestDoubleClickEdits(t *testing.T) {
	s := openSheet(t)
	x, y := s.at(cell{Row: 2, Column: 2})
	for clicks := 1; clicks <= 2; clicks++ {
		s.must(s.driver.PressCount(x, y, gfx.PointerButtonPrimary, clicks))
		s.must(s.driver.Release(x, y, gfx.PointerButtonPrimary))
	}
	s.must(s.driver.Paint())
	s.must(s.driver.Type("double"))
	s.key(0, gfx.KeyEnter)
	s.holds(map[cell]string{{Row: 2, Column: 2}: "double"})
}

// press clicks at a point of the window with a modifier held, or none.
func (s *sheet) press(modifier gfx.Modifiers, x, y float32) {
	s.t.Helper()
	held := map[gfx.Modifiers]gfx.Key{gfx.ModifierShift: gfx.KeyShiftLeft, gfx.ModifierControl: gfx.KeyControlLeft, gfx.ModifierMeta: gfx.KeyMetaLeft}[modifier]
	if modifier != 0 {
		s.must(s.driver.KeyDown(held, ""))
	}
	s.must(s.driver.Click(x, y))
	if modifier != 0 {
		s.must(s.driver.KeyUp(held, ""))
	}
	s.must(s.driver.Paint())
}

func TestAMarkInAHeadingTakesNoPresses(t *testing.T) {
	s := openSheet(t)
	s.columns[0].Marks = []datagrid.HeaderMark{{Icon: &gfx.Icon{ViewBox: 24}}}
	s.columns[0].Buttons = []datagrid.HeaderButton{{Icon: &gfx.Icon{ViewBox: 24}, Label: "Sort"}}
	s.pressed = [2]int{-1, -1}
	s.must(s.driver.Paint())
	var sort gfx.Rect
	for _, hit := range s.driver.Snapshot().Hits {
		if hit.Label == "Sort" {
			sort = hit.Bounds
		}
	}
	// The mark is where a button would be before this one.
	s.press(0, sort.X-12, sort.Y+sort.Height/2)
	if s.pressed != [2]int{-1, -1} || len(s.grid.Selection.Columns()) != 1 {
		t.Fatalf("pressed %v and selected %v", s.pressed, s.grid.Selection.Columns())
	}
}

// clickLabel clicks the control with a label.
func (s *sheet) clickLabel(label string) {
	s.t.Helper()
	for _, hit := range s.driver.Snapshot().Hits {
		if hit.Label == label {
			s.press(0, hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2)
			return
		}
	}
	s.t.Fatalf("no control labelled %q", label)
}

// area is what is selected, as a list of "row,column-row,column".
func (s *sheet) area(want ...string) {
	s.t.Helper()
	var got []string
	for _, r := range s.grid.Selection.Area() {
		got = append(got, fmt.Sprintf("%d,%d-%d,%d", r.From.Row, r.From.Column, r.To.Row, r.To.Column))
	}
	if !reflect.DeepEqual(got, want) {
		s.t.Fatalf("selected %v, want %v", got, want)
	}
}

// The heading of a column is at the top of the window and that of a row at its left.
func column(i int) (float32, float32) { return 48 + 100*float32(i) + 20, 10 }
func row(i int) (float32, float32)    { return 20, 30 + 26*float32(i) + 13 }

func TestHeadingsSelectRowsAndColumns(t *testing.T) {
	s := openSheet(t)
	pressRow := func(modifiers gfx.Modifiers, i int) { x, y := row(i); s.press(modifiers, x, y) }
	pressColumn := func(modifiers gfx.Modifiers, i int) { x, y := column(i); s.press(modifiers, x, y) }

	pressRow(0, 1)
	pressRow(keymap.Primary, 3)
	s.area("1,0-1,7", "3,0-3,7")
	pressRow(gfx.ModifierShift, 5)
	s.area("3,0-5,7")
	pressRow(keymap.Primary, 4)
	s.area("3,0-3,7", "5,0-5,7")
	if _, ok := s.grid.Selection.Range(); ok {
		t.Fatal("rows are a range")
	}
	s.key(0, gfx.KeyDown, gfx.KeyEnter) // neither moves nor edits
	s.area("3,0-3,7", "5,0-5,7")
	s.key(0, gfx.KeyDelete)
	if !reflect.DeepEqual(s.deleted, []int{3, 5}) || len(s.edits) != 0 {
		t.Fatalf("Delete asked for rows %v and left %v", s.deleted, s.edits)
	}

	pressColumn(0, 1)
	pressColumn(keymap.Primary, 3)
	s.area("0,1-39,1", "0,3-39,3")
	pressColumn(gfx.ModifierShift, 2)
	s.area("0,1-39,3")
	s.rows = 2
	s.must(s.driver.Paint())
	s.chord('c')
	if got, want := s.driver.Clipboard(), "r0c1\tr0c2\tr0c3\nr1c1\tr1c2\tr1c3"; got != want {
		t.Fatalf("copied %q, want %q", got, want)
	}

	x, y := row(0)
	s.must(s.driver.Press(x, y, gfx.PointerButtonPrimary))
	x, y = row(1)
	s.must(s.driver.Move(x, y))
	s.must(s.driver.Release(x, y, gfx.PointerButtonPrimary))
	s.area("0,0-1,7")
	s.press(0, 20, 10)
	s.selects(0, 0, 1, 7)
}

func TestTheMenuIsForWhatWasPressed(t *testing.T) {
	s := openSheet(t)
	open := func(x, y float32) {
		s.must(s.driver.Press(x, y, gfx.PointerButtonSecondary))
		s.must(s.driver.Release(x, y, gfx.PointerButtonSecondary))
		s.must(s.driver.Paint())
		s.key(0, gfx.KeyEscape)
	}
	x, y := s.at(cell{Row: 2, Column: 1})
	open(x, y)
	s.selects(2, 1, 2, 1)
	x, y = row(3)
	open(x, y)
	s.area("3,0-3,7")
	x, y = column(2)
	open(x, y)
	s.area("0,2-39,2")
	if want := []cell{{Row: 2, Column: 1}, {Row: 3, Column: -1}, {Row: -1, Column: 2}}; !reflect.DeepEqual(s.menu, want) {
		t.Fatalf("the menu was for %v, want %v", s.menu, want)
	}
}

func TestRevealColumnLeavesTheRowsWhereTheyAre(t *testing.T) {
	s := openSheet(t)
	s.grid.Reveal(cell{Row: 30})
	top := s.grid.Scroll.Offset
	s.grid.RevealColumn(7)
	s.must(s.driver.Paint())
	if s.grid.Scroll.Offset != top || top == 0 {
		t.Fatalf("the rows moved from %v to %v", top, s.grid.Scroll.Offset)
	}
	if _, ok := s.grid.CellRect(cell{Row: 30, Column: 7}); !ok {
		t.Fatal("the column is not on screen")
	}
}

func TestPrimaryClickPicksCells(t *testing.T) {
	s := openSheet(t)
	pick := func(modifiers gfx.Modifiers, c cell) { x, y := s.at(c); s.press(modifiers, x, y) }
	pick(0, cell{Row: 1, Column: 1})
	pick(gfx.ModifierShift, cell{Row: 1, Column: 2})
	pick(keymap.Primary, cell{Row: 1, Column: 1})
	pick(keymap.Primary, cell{Row: 3, Column: 3})
	s.area("1,2-1,2", "3,3-3,3")
	s.driver.SetClipboard("before")
	s.chord('c') // no table of values can be made of them
	if s.driver.Clipboard() != "before" {
		t.Fatalf("copied %q", s.driver.Clipboard())
	}
	s.key(0, gfx.KeyEnter)
	if _, editing := s.grid.Editing(); editing {
		t.Fatal("cells picked apart are edited as one")
	}
	s.key(0, gfx.KeyDelete)
	s.holds(map[cell]string{{Row: 1, Column: 2}: "", {Row: 3, Column: 3}: ""})
	pick(gfx.ModifierShift, cell{Row: 4, Column: 2})
	s.selects(3, 2, 4, 3)
}

func TestHeaderResizesFitsAndPresses(t *testing.T) {
	s := openSheet(t)
	s.columns[0].Buttons = []datagrid.HeaderButton{{Icon: &gfx.Icon{ViewBox: 24}, Label: "Sort"}, {Icon: &gfx.Icon{ViewBox: 24}, Label: "Filter"}}
	s.pressed = [2]int{-1, -1}
	s.must(s.driver.Paint())
	const edge = 48 + 100 - 4
	s.must(s.driver.Press(edge, 10, gfx.PointerButtonPrimary))
	s.must(s.driver.Move(edge+35, 10))
	s.must(s.driver.Release(edge+35, 10, gfx.PointerButtonPrimary))
	if got := s.columns[0].Width; got != 135 {
		t.Fatalf("the column is %v wide, want 135", got)
	}
	s.must(s.driver.Paint())
	s.must(s.driver.PressCount(edge+35, 10, gfx.PointerButtonPrimary, 2))
	s.must(s.driver.Release(edge+35, 10, gfx.PointerButtonPrimary))
	if got := s.columns[0].Width; got != 75 {
		t.Fatalf("the column was fitted to %v, want 75", got)
	}
	s.must(s.driver.Paint())
	s.clickLabel("Filter")
	if s.pressed != [2]int{0, 1} || len(s.grid.Selection.Area()) != 0 {
		t.Fatalf("pressed %v and selected %v", s.pressed, s.grid.Selection.Area())
	}
}

func TestFrozenColumnsStayWhileTheOthersScroll(t *testing.T) {
	s := openSheet(t)
	s.frozen = 2
	s.must(s.driver.Paint())
	first, _ := s.grid.CellRect(cell{Column: 1})
	s.click(cell{Row: 1, Column: 1})
	s.key(0, gfx.KeyEnd)
	s.selects(1, 7, 1, 7)
	if s.grid.Scroll.OffsetX == 0 {
		t.Fatal("the grid did not scroll")
	}
	if now, ok := s.grid.CellRect(cell{Column: 1}); !ok || now != first {
		t.Fatalf("the frozen column is at %v, was at %v", now, first)
	}
	if _, ok := s.grid.CellRect(cell{Column: 2}); ok {
		t.Fatal("a column under the frozen ones counts as on screen")
	}
	s.click(cell{Row: 2, Column: 1})
	s.selects(2, 1, 2, 1)
	// The next column is brought out from under the frozen ones.
	s.key(0, gfx.KeyRight)
	s.selects(2, 2, 2, 2)
	if r, ok := s.grid.CellRect(cell{Row: 2, Column: 2}); !ok || r.X < first.X+first.Width {
		t.Fatalf("column 2 is at %v, under the frozen ones", r)
	}
	// No room is left for the others: they all scroll.
	s.frozen = 8
	s.grid.RevealColumn(7)
	s.must(s.driver.Paint())
	if _, ok := s.grid.CellRect(cell{Column: 0}); ok {
		t.Fatal("eight frozen columns cover a window for four")
	}
}

func TestDraggingAHeadingMovesTheColumn(t *testing.T) {
	s := openSheet(t)
	drag := func(from int, to float32) {
		t.Helper()
		r, ok := s.grid.CellRect(cell{Column: from})
		if !ok {
			t.Fatalf("column %d is not on screen", from)
		}
		x, y := r.X+20, r.Y-10
		s.must(s.driver.Press(x, y, gfx.PointerButtonPrimary))
		s.must(s.driver.Move(to, y))
		s.must(s.driver.Paint())
		s.must(s.driver.Release(to, y, gfx.PointerButtonPrimary))
		s.must(s.driver.Paint())
	}
	left := func(column int) float32 {
		r, _ := s.grid.CellRect(cell{Column: column})
		return r.X
	}
	drag(0, left(0)+24) // a click that shook
	drag(0, left(1)+30) // not past the middle of the next one
	drag(0, left(1)+70) // past it
	drag(2, left(0)+30) // to the front
	drag(2, left(0)+70) // to just after the first
	want := [][2]int{{0, 1}, {2, 0}, {2, 1}}
	if !reflect.DeepEqual(s.moved, want) {
		t.Fatalf("moved %v, want %v", s.moved, want)
	}
}

func TestTheFillHandleReachesDownOneColumn(t *testing.T) {
	s := openSheet(t)
	drag := func(from, to cell, escape bool) {
		t.Helper()
		r, _ := s.grid.CellRect(from)
		x, y := r.X+r.Width-1, r.Y+r.Height+1
		s.must(s.driver.Press(x, y, gfx.PointerButtonPrimary))
		_, end := s.at(to)
		s.must(s.driver.Move(x, end))
		s.must(s.driver.Paint())
		if escape {
			s.key(0, gfx.KeyEscape)
		}
		s.must(s.driver.Release(x, end, gfx.PointerButtonPrimary))
		s.must(s.driver.Paint())
	}
	s.click(cell{Row: 1, Column: 2})
	drag(cell{Row: 1, Column: 2}, cell{Row: 4, Column: 2}, false)
	s.selects(1, 2, 1, 2)                                         // the spec decides what to select then
	drag(cell{Row: 1, Column: 2}, cell{Row: 1, Column: 2}, false) // it was only clicked
	drag(cell{Row: 1, Column: 2}, cell{Row: 0, Column: 2}, false) // there is no filling up
	drag(cell{Row: 1, Column: 2}, cell{Row: 3, Column: 2}, true)
	s.key(gfx.ModifierShift, gfx.KeyDown)
	drag(cell{Row: 2, Column: 2}, cell{Row: 3, Column: 2}, false) // from the last of several
	if want := [][3]int{{1, 2, 4}, {2, 2, 3}}; !reflect.DeepEqual(s.fills, want) {
		t.Fatalf("filled %v, want %v", s.fills, want)
	}
}

func TestChoicesOpenAListInsteadOfAnEditor(t *testing.T) {
	s := openSheet(t)
	at := cell{Row: 1, Column: 6}
	s.click(cell{Row: 1, Column: 0})
	s.key(0, gfx.KeyEnd, gfx.KeyLeft, gfx.KeyEnter)
	if _, editing := s.grid.Editing(); editing {
		t.Fatal("a cell with choices opened an editor")
	}
	s.clickLabel("some")
	s.holds(map[cell]string{at: "choice 1"})
	s.key(0, gfx.KeyEnter)
	s.key(0, gfx.KeyDown, gfx.KeyEnter)
	if s.edits[at] != "choice 0" {
		t.Fatalf("the keyboard chose %q", s.edits[at])
	}
	s.key(0, gfx.KeyLeft) // the grid has the keyboard again
	s.selects(1, 5, 1, 5)
}

func TestTSV(t *testing.T) {
	for text, want := range map[string][][]string{
		"":                       {{""}},
		"a\tb\n":                 {{"a", "b"}},
		"a\r\nb\rc":              {{"a"}, {"b"}, {"c"}},
		"\"x\ty\"\t\"q\"\"\"":    {{"x\ty", `q"`}},
		"\"open\tb":              {{`"open`, "b"}},
		"{\"k\": 1}\t'a':1\n\tz": {{`{"k": 1}`, "'a':1"}, {"", "z"}},
	} {
		if got := datagrid.ParseTSV(text); !reflect.DeepEqual(got, want) {
			t.Errorf("ParseTSV(%q) = %q, want %q", text, got, want)
		}
	}
	block := [][]string{{"plain", "tab\there"}, {`"quoted"`, "line\nbreak"}, {`{"k": 1}`, ""}}
	if got := datagrid.ParseTSV(datagrid.FormatTSV(block)); !reflect.DeepEqual(got, block) {
		t.Errorf("a block came back as %q", got)
	}
}

func TestRequestFocusGivesTheGridTheKeyboard(t *testing.T) {
	s := openSheet(t)
	s.grid.Selection.Select(cell{Row: 1, Column: 1})
	s.request = true
	s.must(s.driver.Paint())
	s.must(s.driver.Key(gfx.KeyDown, 0))
	if at := s.grid.Selection.Focus(); at != (cell{Row: 2, Column: 1}) {
		t.Errorf("Down goes to %v", at)
	}
}

func TestTheButtonOfACellActsOnTheOneUnderThePointer(t *testing.T) {
	s := openSheet(t)
	var pressed []cell
	s.button = &datagrid.CellButton{Icon: &gfx.Icon{}, Label: "Details", Press: func(at cell) { pressed = append(pressed, at) }}
	s.must(s.driver.Paint())
	if slices.ContainsFunc(s.driver.Snapshot().Hits, func(hit gfx.Hit) bool { return hit.Label == "Details" }) {
		t.Fatal("the button is there without a pointer")
	}
	at := cell{Row: 1, Column: 1}
	s.must(s.driver.Move(s.at(at)))
	s.must(s.driver.Paint())
	s.clickLabel("Details")
	if !reflect.DeepEqual(pressed, []cell{at}) {
		t.Errorf("pressed %v", pressed)
	}
}
