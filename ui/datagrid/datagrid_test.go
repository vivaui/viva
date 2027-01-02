package datagrid_test

import (
	"fmt"
	"reflect"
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
	commits []datagrid.Range
	after   ui.Field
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
			Label: "Sheet", Columns: s.columns, Rows: s.rows, Text: s.text,
			Editable: func(c cell) bool { return c.Column != 7 },
			Commit: func(r datagrid.Range, value string) {
				s.commits = append(s.commits, r)
				s.fill(r, value)
			},
			Paste: func(r datagrid.Range, value string) {
				for i, row := range datagrid.ParseTSV(value) {
					for j, field := range row {
						s.edits[cell{Row: r.From.Row + i, Column: r.From.Column + j}] = field
					}
				}
			},
			Clear:  func(r datagrid.Range) { s.fill(r, "") },
			Revert: func(c cell) { delete(s.edits, c) },
			Below: func() {
				s.rows++
				s.grid.Edit(cell{Row: s.rows - 1})
			},
		}).FillWidth().Basis(0).Grow(1)
		ui.TextField(&s.after, "After", "")
	})
}

func (s *sheet) fill(r datagrid.Range, value string) {
	for row := r.From.Row; row <= r.To.Row; row++ {
		for column := r.From.Column; column <= r.To.Column; column++ {
			s.edits[cell{Row: row, Column: column}] = value
		}
	}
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
