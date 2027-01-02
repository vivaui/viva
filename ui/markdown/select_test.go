package markdown_test

import (
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
	"github.com/vivaui/viva/ui/markdown"
)

// selectableView is a window with a document whose text can be selected.
type selectableView struct {
	t      *testing.T
	driver *app.Driver
	view   markdown.State
	field  ui.Field
}

func openSelectable(t *testing.T, source string) *selectableView {
	t.Helper()
	s := &selectableView{t: t}
	s.view.Source, s.view.Selectable, s.view.AutoHeight = source, true, true
	s.view.Style = markdown.Style{Size: 13, LineHeight: 20}
	page := ui.NewPage(ui.PageConfig{View: func() {
		ui.Column().Fill().Children(func() {
			markdown.View("Answer", &s.view).FillWidth()
			ui.TextField(&s.field, "Name", "")
		})
	}})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 480, Height: 480}), nil)
	s.must(err)
	t.Cleanup(driver.Close)
	s.driver = driver
	s.must(driver.Paint())
	return s
}

func (s *selectableView) must(err error) {
	s.t.Helper()
	if err != nil {
		s.t.Fatal(err)
	}
}

// before is a point of the window just before the first place text is in the document.
func (s *selectableView) before(text string) (float32, float32) {
	s.t.Helper()
	at := strings.Index(s.view.PlainText(), text)
	caret, ok := s.view.CaretAt(at)
	if at < 0 || !ok {
		s.t.Fatalf("%q is not in %q", text, s.view.PlainText())
	}
	return caret.X + 1, caret.Y + caret.Height/2
}

func (s *selectableView) drag(from, to string) {
	s.t.Helper()
	x, y := s.before(from)
	toX, toY := s.before(to)
	s.must(s.driver.Press(x, y, gfx.PointerButtonPrimary))
	s.must(s.driver.Move((x+toX)/2, (y+toY)/2))
	s.must(s.driver.Move(toX, toY))
	s.must(s.driver.Release(toX, toY, gfx.PointerButtonPrimary))
	s.must(s.driver.Paint())
}

func (s *selectableView) clickLabel(label string) {
	s.t.Helper()
	hits := s.driver.Snapshot().Hits
	for i := len(hits) - 1; i >= 0; i-- {
		if hit := hits[i]; hit.Label == label && !hit.IsLabel && !hit.Backdrop && !hit.ID.IsZero() {
			s.must(s.driver.Click(hit.Bounds.X+hit.Bounds.Width/2, hit.Bounds.Y+hit.Bounds.Height/2))
			return
		}
	}
	s.t.Fatalf("no control labeled %q", label)
}

func (s *selectableView) chord(key rune) {
	s.t.Helper()
	_, err := s.driver.ShortcutChord(keymap.Primary, key)
	s.must(err)
	s.must(s.driver.Paint())
}

func (s *selectableView) copied() string {
	s.t.Helper()
	s.driver.SetClipboard("")
	s.chord('c')
	return s.driver.Clipboard()
}

const selectableSource = "The **first** paragraph.\n\nA second one with [a link](https://example.com).\n\n- one item\n- two\n\n| a | b |\n|---|---|\n| 中文 | x |\n"

func TestSelectableDragsAcrossParagraphs(t *testing.T) {
	s := openSelectable(t, selectableSource)
	s.drag("first", "item")
	got := s.copied()
	if !strings.HasPrefix(got, "first paragraph.\n") || !strings.Contains(got, "A second one with a link.") || !strings.HasSuffix(got, "one ") {
		t.Errorf("copied %q", got)
	}
	if got != s.view.SelectedText() {
		t.Errorf("SelectedText is %q", s.view.SelectedText())
	}
	s.drag("item", "first") // and back
	if again := s.copied(); again != got {
		t.Errorf("copied %q the other way", again)
	}
}

func TestSelectablePressesSelectAWordAndALine(t *testing.T) {
	s := openSelectable(t, selectableSource)
	x, y := s.before("econd")
	s.must(s.driver.ClickCount(x, y, 2))
	s.must(s.driver.Paint())
	if got := s.copied(); got != "second" {
		t.Errorf("a double press copied %q", got)
	}
	s.must(s.driver.ClickCount(x, y, 3))
	s.must(s.driver.Paint())
	if got := strings.TrimSpace(s.copied()); got != "A second one with a link." {
		t.Errorf("a triple press copied %q", got)
	}
}

func TestSelectableShiftPressExtends(t *testing.T) {
	s := openSelectable(t, selectableSource)
	x, y := s.before("paragraph")
	s.must(s.driver.Click(x, y))
	x, y = s.before("second")
	s.must(s.driver.KeyDown(gfx.KeyShiftLeft, ""))
	s.must(s.driver.Click(x, y))
	s.must(s.driver.KeyUp(gfx.KeyShiftLeft, ""))
	s.must(s.driver.Paint())
	if got := s.copied(); !strings.HasPrefix(got, "paragraph.") || !strings.HasSuffix(got, "A ") {
		t.Errorf("copied %q", got)
	}
}

func TestSelectableSelectsAllAndNothing(t *testing.T) {
	s := openSelectable(t, selectableSource)
	x, y := s.before("first")
	s.must(s.driver.Click(x, y))
	s.must(s.driver.Paint())
	if got := s.copied(); got != "" {
		t.Errorf("a click copied %q", got)
	}
	s.chord('a')
	if got := s.copied(); got != s.view.PlainText() || !strings.Contains(got, "中文") {
		t.Errorf("copied %q of all", got)
	}
	s.must(s.driver.KeyDown(gfx.KeyEscape, ""))
	s.must(s.driver.Paint())
	if got := s.view.SelectedText(); got != "" {
		t.Errorf("%q is selected after Escape", got)
	}
}

// A press on a link is for the link, and a drag may end over it.
func TestSelectableLeavesLinksAlone(t *testing.T) {
	s := openSelectable(t, selectableSource)
	opened := ""
	s.view.Pointer = func(event gfx.PointerEvent) gfx.EventResult {
		if i, ok := s.view.LinkIndex(event.Target); ok && event.Kind == gfx.PointerUp {
			opened = s.view.Link(i)
			return gfx.EventResult{Handled: true}
		}
		return gfx.EventResult{}
	}
	s.drag("second", "link")
	if got := s.copied(); got != "second one with a " || opened != "" {
		t.Errorf("copied %q and opened %q", got, opened)
	}
	x, y := s.before("link")
	s.must(s.driver.Click(x, y))
	if opened != "https://example.com" {
		t.Errorf("opened %q", opened)
	}
}

func TestSelectableDropsItsSelectionForAnotherControl(t *testing.T) {
	s := openSelectable(t, selectableSource)
	s.drag("first", "second")
	s.clickLabel("Name")
	s.must(s.driver.Paint())
	s.must(s.driver.Paint())
	if got := s.view.SelectedText(); got != "" {
		t.Errorf("%q is still selected", got)
	}
}

func TestSelectableMenuCopies(t *testing.T) {
	s := openSelectable(t, selectableSource)
	s.drag("first", "paragraph")
	x, y := s.before("first")
	s.must(s.driver.Press(x, y, gfx.PointerButtonSecondary))
	s.must(s.driver.Release(x, y, gfx.PointerButtonSecondary))
	s.must(s.driver.Paint())
	s.clickLabel("Copy")
	s.must(s.driver.Paint())
	if got := s.driver.Clipboard(); got != "first " {
		t.Errorf("copied %q", got)
	}
	if got := s.view.SelectedText(); got != "first " {
		t.Errorf("%q is selected after the menu", got)
	}
}

// A selection stays with its text while more of a message comes, and is cut when the text
// gets shorter than it.
func TestSelectableKeepsItsSelectionWhileTheSourceGrows(t *testing.T) {
	s := openSelectable(t, "one two three")
	s.drag("two", "three")
	s.view.Source = "one two three four\n\nfive"
	s.must(s.driver.Paint())
	if got := s.copied(); got != "two " {
		t.Errorf("copied %q", got)
	}
	s.view.Source = "one t"
	s.must(s.driver.Paint())
	if got := s.copied(); got != "t" {
		t.Errorf("copied %q of a shorter text", got)
	}
}

func TestViewThatIsNotSelectableTakesNoPress(t *testing.T) {
	s := openSelectable(t, selectableSource)
	s.view.Selectable = false
	s.drag("first", "second")
	if got := s.view.SelectedText(); got != "" {
		t.Errorf("%q is selected", got)
	}
}

// A drag held below the scrolling area the view is in scrolls it, and the selection goes on
// into what comes up.
func TestSelectableDragScrollsTheAreaAroundIt(t *testing.T) {
	s := &selectableView{t: t}
	s.view.Source, s.view.Selectable, s.view.AutoHeight = strings.Repeat("A paragraph.\n\n", 60)+"The end.", true, true
	s.view.Style = markdown.Style{Size: 13, LineHeight: 20}
	var area *ui.ScrollState
	page := ui.NewPage(ui.PageConfig{View: func() {
		box := ui.Scroll().Height(200).FillWidth()
		box.Children(func() { markdown.View("Answer", &s.view).FillWidth() })
		area = box.ScrollState()
	}})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 480, Height: 480}), nil)
	s.must(err)
	t.Cleanup(driver.Close)
	s.driver = driver
	s.must(driver.Paint())
	x, y := s.before("paragraph")
	s.must(driver.Press(x, y, gfx.PointerButtonPrimary))
	s.must(driver.Move(x, 150))
	for range 5 {
		s.must(driver.Advance(50 * time.Millisecond))
	}
	if area.Offset != 0 {
		t.Fatalf("scrolled to %v with the pointer inside", area.Offset)
	}
	s.must(driver.Move(x+40, 300))
	for range 200 {
		s.must(driver.Advance(50 * time.Millisecond))
	}
	if got := s.view.SelectedText(); area.Offset < area.Max() || !strings.HasPrefix(got, "paragraph.") || !strings.Contains(got, "The") {
		t.Errorf("at %v of %v with %d bytes selected", area.Offset, area.Max(), len(got))
	}
	s.must(driver.Move(x, -40))
	for range 200 {
		s.must(driver.Advance(50 * time.Millisecond))
	}
	s.must(driver.Release(x, -40, gfx.PointerButtonPrimary))
	if got := s.view.SelectedText(); area.Offset != 0 || len(got) > 3 {
		t.Errorf("at %v with %q selected after going back", area.Offset, got)
	}
}

func TestSelectablePaintAllocatesNothing(t *testing.T) {
	view := markdown.State{Source: selectableSource, Selectable: true, AutoHeight: true, Style: markdown.Style{Size: 13, LineHeight: 20}}
	declare := func() { markdown.View("Answer", &view).FillWidth() }
	theme := gfx.LightTheme()
	page, canvas := ui.NewPage(ui.PageConfig{View: declare, Theme: &theme}), new(gfx.Canvas)
	drawPage(page, canvas, declare)
	view.SelectAll()
	drawPage(page, canvas, declare)
	if allocs := testing.AllocsPerRun(100, func() { drawPage(page, canvas, declare) }); allocs != 0 {
		t.Errorf("a warm paint allocates %v times", allocs)
	}
}
