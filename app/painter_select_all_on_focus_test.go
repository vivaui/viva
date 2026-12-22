package app

import (
	"testing"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/text"
)

// selectOnFocusFixture is a window of two one-line fields: the first asks for
// its whole value to be selected when the keyboard enters it, the second is an
// ordinary field that must keep the caret placement of every press.
type selectOnFocusFixture struct {
	painter *painter
	path    *text.Editor
	plain   *text.Editor
	bounds  [2]gfx.Rect
}

func newSelectOnFocusFixture(t testing.TB) *selectOnFocusFixture {
	t.Helper()
	fixture := &selectOnFocusFixture{path: text.NewEditor("/home/me/notes.txt"), plain: text.NewEditor("127.0.0.1")}
	fixture.bounds = [2]gfx.Rect{{X: 10, Y: 8, Width: 260, Height: 36}, {X: 10, Y: 68, Width: 260, Height: 36}}
	theme := gfx.LightTheme()
	config := Config{Title: "select all on focus", Width: 300, Height: 120}
	config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
		for index, editor := range []*text.Editor{fixture.path, fixture.plain} {
			value := editor.String()
			components.PaintInput(canvas, theme, fixture.bounds[index], components.InputSnapshot{
				ID: gfx.Item(index + 1), Label: "Field", Value: value, HideEditorText: true,
				Caret: editor.ByteOffset(editor.Caret()), ShowCaret: true, SelectAllOnFocus: index == 0,
			})
		}
	}
	config.TextInput = func(context TextInputContext) *TextInput {
		switch context.ID {
		case gfx.Item(1):
			return &TextInput{Editor: fixture.path}
		case gfx.Item(2):
			return &TextInput{Editor: fixture.plain}
		}
		return nil
	}
	var canvas gfx.Canvas
	fixture.painter = newTestPainter(t, &canvas, config)
	return fixture
}

// wholePath is the selection that selects the path field's whole value.
func (fixture *selectOnFocusFixture) wholePath() text.Range {
	return text.Range{Start: 0, End: fixture.path.RuneCount()}
}

// pointer delivers a primary press, move or release of a press at the path
// field's line, in the middle of its text.
func (fixture *selectOnFocusFixture) pointer(t testing.TB, kind platform.PointerEventKind, x float32) {
	t.Helper()
	if err := fixture.pointerIn(t, 0, kind, x, 1, 0); err != nil {
		t.Fatal(err)
	}
}

// pointerIn delivers a pointer event to the field at index, with clicks and
// modifiers the caller chose.
func (fixture *selectOnFocusFixture) pointerIn(t testing.TB, index int, kind platform.PointerEventKind, x float32, clicks int, modifiers gfx.Modifiers) error {
	t.Helper()
	bounds := fixture.bounds[index]
	_, err := fixture.painter.pointerEvent(platform.PointerEvent{
		Kind: kind, X: x, Y: bounds.Y + bounds.Height/2, Button: gfx.PointerButtonPrimary, ClickCount: clicks, Modifiers: modifiers,
	})
	return err
}

// click presses and releases the primary button once on the path field.
func (fixture *selectOnFocusFixture) click(t testing.TB, index int, x float32, modifiers gfx.Modifiers) {
	t.Helper()
	if err := fixture.pointerIn(t, index, platform.PointerDown, x, 1, modifiers); err != nil {
		t.Fatal(err)
	}
	if err := fixture.pointerIn(t, index, platform.PointerUp, x, 1, modifiers); err != nil {
		t.Fatal(err)
	}
}

// indexAt is the rune index the field's last paint maps a window point to: what
// the test expects a press there to mean, without asking the code that places it.
func (fixture *selectOnFocusFixture) indexAt(t testing.TB, x float32) int {
	t.Helper()
	geometry, ok := fixture.painter.focusedTextGeometry()
	if !ok {
		t.Fatal("the focused field painted no geometry")
	}
	index, ok := geometry.IndexAt(x, fixture.bounds[0].Y+fixture.bounds[0].Height/2)
	if !ok {
		t.Fatalf("the field has no caret position at x = %v", x)
	}
	return index
}

// A field with SelectAllOnFocus takes the keyboard with its whole value
// selected, and keeps that selection through the release of the press that
// entered it; a field without the option keeps placeCaret's ordinary caret.
func TestSelectAllOnFocusSelectsTheValueOnTheEnteringPress(t *testing.T) {
	fixture := newSelectOnFocusFixture(t)
	fixture.click(t, 0, fixture.bounds[0].X+140, 0)
	if got := fixture.path.Selection(); got != fixture.wholePath() {
		t.Fatalf("the press that entered the field selected %+v, want the whole value %+v", got, fixture.wholePath())
	}

	fixture.click(t, 1, fixture.bounds[1].X+70, 0)
	if got := fixture.plain.Selection(); got.Start != got.End || got == (text.Range{}) || got == (text.Range{Start: 0, End: fixture.plain.RuneCount()}) {
		t.Fatalf("an ordinary field's first press selected %+v, want the caret at the press", got)
	}
}

// A press in the field after the keyboard is in it places the caret where the
// press landed, as it does in every other text field.
func TestSelectAllOnFocusLetsTheNextPressPlaceTheCaret(t *testing.T) {
	fixture := newSelectOnFocusFixture(t)
	fixture.click(t, 0, fixture.bounds[0].X+140, 0)
	want := fixture.indexAt(t, fixture.bounds[0].X+80)
	fixture.click(t, 0, fixture.bounds[0].X+80, 0)
	if got := fixture.path.Selection(); got != (text.Range{Start: want, End: want}) {
		t.Fatalf("a press in the focused field selected %+v, want the caret %d", got, want)
	}
}

// A drag that starts on the entering press is the user's selection: the drag
// replaces the whole-value selection the press made first.
func TestSelectAllOnFocusLeavesTheDragItsOwnSelection(t *testing.T) {
	fixture := newSelectOnFocusFixture(t)
	from := fixture.bounds[0].X + 60
	to := fixture.bounds[0].X + 160
	if err := fixture.pointerIn(t, 0, platform.PointerDown, from, 1, 0); err != nil {
		t.Fatal(err)
	}
	if got := fixture.path.Selection(); got != fixture.wholePath() {
		t.Fatalf("the entering press selected %+v, want the whole value %+v", got, fixture.wholePath())
	}
	// The drag's own range is the press and the pointer, in rune indexes.
	anchor, index := fixture.indexAt(t, from), fixture.indexAt(t, to)
	if err := fixture.pointerIn(t, 0, platform.PointerMove, to, 1, 0); err != nil {
		t.Fatal(err)
	}
	if err := fixture.pointerIn(t, 0, platform.PointerUp, to, 1, 0); err != nil {
		t.Fatal(err)
	}
	want := text.Range{Start: anchor, End: index}
	if anchor > index {
		want = text.Range{Start: index, End: anchor}
	}
	if got := fixture.path.Selection(); got != want {
		t.Fatalf("the drag selected %+v, want %+v", got, want)
	}
}

// A double click in the field takes the word under the pointer, not the whole
// value the entering press selected.
func TestSelectAllOnFocusLeavesADoubleClickItsWord(t *testing.T) {
	fixture := newSelectOnFocusFixture(t)
	fixture.click(t, 0, fixture.bounds[0].X+140, 0)
	at := fixture.bounds[0].X + 80
	index := fixture.indexAt(t, at)
	want := text.WordRange(fixture.path.String(), index)
	if err := fixture.pointerIn(t, 0, platform.PointerDown, at, 2, 0); err != nil {
		t.Fatal(err)
	}
	if err := fixture.pointerIn(t, 0, platform.PointerUp, at, 2, 0); err != nil {
		t.Fatal(err)
	}
	if got := fixture.path.Selection(); got != (text.Range{Start: want.Start, End: want.End}) {
		t.Fatalf("a double click selected %+v, want the word %+v", got, want)
	}
}

// A Shift-click after the entering press keeps Viva's meaning: the fixed end of
// the selection stays and the caret end moves to the pointer.
func TestSelectAllOnFocusLeavesAShiftClickItsAnchor(t *testing.T) {
	fixture := newSelectOnFocusFixture(t)
	fixture.click(t, 0, fixture.bounds[0].X+140, 0)
	at := fixture.bounds[0].X + 90
	index := fixture.indexAt(t, at)
	fixture.click(t, 0, at, gfx.ModifierShift)
	if got := fixture.path.Selection(); got != (text.Range{Start: 0, End: index}) {
		t.Fatalf("a Shift-click selected %+v, want the shift from the selection's start to %d", got, index)
	}
}

// A field that takes the keyboard without a press, as Tab does, selects its
// whole value before the frame that shows it; an ordinary field keeps what it
// had.
func TestSelectAllOnFocusSelectsTheValueOnAKeyboardEntry(t *testing.T) {
	fixture := newSelectOnFocusFixture(t)
	fixture.click(t, 1, fixture.bounds[1].X+70, 0)
	if got := fixture.plain.Selection(); got.Start != got.End {
		t.Fatalf("the ordinary field's press selected %+v, want a caret", got)
	}
	// Tab from the ordinary field into the path field: the keyboard enters it
	// with no press, and the repaint that shows it has the value selected.
	fixture.painter.focus.Apply(gfx.EventResult{Focus: gfx.Item(1)})
	if _, err := fixture.painter.resize(size(301, 120)); err != nil {
		t.Fatal(err)
	}
	if got := fixture.path.Selection(); got != fixture.wholePath() {
		t.Fatalf("the field the keyboard entered selected %+v, want the whole value %+v", got, fixture.wholePath())
	}
}

// An input method that composes into the field right after the entering press
// keeps its composition: the selection the press made is the text it composes
// over, and a repaint while composing does not select the whole value again.
func TestSelectAllOnFocusLeavesInputMethodCompositionAlone(t *testing.T) {
	fixture := newSelectOnFocusFixture(t)
	fixture.click(t, 0, fixture.bounds[0].X+140, 0)
	if got := fixture.path.Selection(); got != fixture.wholePath() {
		t.Fatalf("the entering press selected %+v, want the whole value %+v", got, fixture.wholePath())
	}
	if _, err := fixture.painter.applyTextEvent(platform.TextEvent{
		Kind: platform.TextSetMarked, CompositionPhase: text.CompositionUpdate, Text: "上",
	}); err != nil {
		t.Fatal(err)
	}
	marked, composing := fixture.path.Composition()
	if !composing || marked == (text.Range{}) {
		t.Fatalf("composition = %+v composing = %v, want the marked text", marked, composing)
	}
	if _, err := fixture.painter.resize(size(302, 120)); err != nil {
		t.Fatal(err)
	}
	markedAgain, stillComposing := fixture.path.Composition()
	if !stillComposing || markedAgain != marked {
		t.Fatalf("a repaint while composing = %+v composing %v, want %+v still composing", markedAgain, stillComposing, marked)
	}
	if got := fixture.path.Selection(); got == fixture.wholePath() {
		t.Fatal("a repaint while composing selected the whole value again")
	}
}

// The whole value is selected once, on the entry: a paint that keeps the
// keyboard in the field leaves the selection the user has made in it.
func TestSelectAllOnFocusSelectsOnlyTheEntry(t *testing.T) {
	fixture := newSelectOnFocusFixture(t)
	fixture.click(t, 0, fixture.bounds[0].X+140, 0)
	inside := text.Range{Start: 4, End: 4}
	fixture.path.SetSelection(inside)
	if _, err := fixture.painter.resize(size(303, 120)); err != nil {
		t.Fatal(err)
	}
	if got := fixture.path.Selection(); got != inside {
		t.Fatalf("a paint that kept the keyboard in the field selected %+v, want %+v", got, inside)
	}
}

// A field Tab enters while the pointer rests on it keeps the caret of the press
// that follows: the press is the user placing the caret, not the one that
// entered the field under the pointer.
func TestSelectAllOnFocusTabbedIntoUnderThePointerKeepsTheNextPressCaret(t *testing.T) {
	fixture := newSelectOnFocusFixture(t)
	if err := fixture.pointerIn(t, 0, platform.PointerMove, fixture.bounds[0].X+140, 1, 0); err != nil {
		t.Fatal(err)
	}
	fixture.painter.focus.Apply(gfx.EventResult{Focus: gfx.Item(1)})
	if _, err := fixture.painter.resize(size(304, 120)); err != nil {
		t.Fatal(err)
	}
	if got := fixture.path.Selection(); got != fixture.wholePath() {
		t.Fatalf("the field Tab entered selected %+v, want the whole value %+v", got, fixture.wholePath())
	}
	at := fixture.bounds[0].X + 80
	index := fixture.indexAt(t, at)
	fixture.click(t, 0, at, 0)
	if got := fixture.path.Selection(); got != (text.Range{Start: index, End: index}) {
		t.Fatalf("the press under the pointer selected %+v, want the caret %d", got, index)
	}
}

// A field that appears already holding the keyboard — the focus was moved to it
// before it was painted, as when a box turns into the path field — selects its
// whole value in the frame that paints it, with no press and no earlier hit.
func TestSelectAllOnFocusSelectsAFieldThatAppearsAlreadyEntered(t *testing.T) {
	var canvas gfx.Canvas
	editor := text.NewEditor("/srv/app")
	whole := text.Range{Start: 0, End: editor.RuneCount()}
	shown := false
	config := Config{Title: "appearing field", Width: 300, Height: 60}
	config.Paint = func(c *gfx.Canvas, size gfx.Size) {
		if !shown {
			return
		}
		value := editor.String()
		components.PaintInput(c, gfx.LightTheme(), gfx.Rect{X: 10, Y: 8, Width: 260, Height: 36}, components.InputSnapshot{
			ID: gfx.Item(2), Label: "Path", Value: value, HideEditorText: true, ShowCaret: true, SelectAllOnFocus: true,
			Caret: editor.ByteOffset(editor.Caret()),
		})
	}
	config.TextInput = func(context TextInputContext) *TextInput {
		if context.ID == gfx.Item(2) {
			return &TextInput{Editor: editor}
		}
		return nil
	}
	painter := newTestPainter(t, &canvas, config)
	painter.focus.Apply(gfx.EventResult{Focus: gfx.Item(2)})
	shown = true
	if _, err := painter.resize(size(301, 60)); err != nil {
		t.Fatal(err)
	}
	if got := editor.Selection(); got != whole {
		t.Fatalf("the field that appeared entered selected %+v, want the whole value %+v", got, whole)
	}
}

// A control's identity can be painted as another region first and as the path
// field after the press that turned it into one, as a breadcrumb box that opens
// its path field does. The field's option arriving under the keyboard that is
// already on that identity selects the whole value, once.
func TestSelectAllOnFocusSelectsAFieldWhoseHitBecameTheField(t *testing.T) {
	var canvas gfx.Canvas
	editor := text.NewEditor("/home/test")
	whole := text.Range{Start: 0, End: editor.RuneCount()}
	bounds := gfx.Rect{X: 10, Y: 8, Width: 260, Height: 36}
	editing := false
	config := Config{Title: "becoming field", Width: 300, Height: 60}
	config.Paint = func(c *gfx.Canvas, size gfx.Size) {
		if !editing {
			c.HitWithOptions(gfx.Item(2), bounds, "Path", gfx.HitOptions{Role: gfx.RoleTextField})
			return
		}
		value := editor.String()
		components.PaintInput(c, gfx.LightTheme(), bounds, components.InputSnapshot{
			ID: gfx.Item(2), Label: "Path", Value: value, HideEditorText: true, ShowCaret: true, SelectAllOnFocus: true,
			Caret: editor.ByteOffset(editor.Caret()),
		})
	}
	config.TextInput = func(context TextInputContext) *TextInput {
		if context.ID == gfx.Item(2) {
			return &TextInput{Editor: editor}
		}
		return nil
	}
	painter := newTestPainter(t, &canvas, config)
	// The press on the box moved the keyboard to the identity it opens.
	painter.focus.Apply(gfx.EventResult{Focus: gfx.Item(2)})
	editing = true
	painter.paintCanvas()
	painter.paintCanvas()
	if got := editor.Selection(); got != whole {
		t.Fatalf("the field that became the hit selected %+v, want the whole value %+v", got, whole)
	}
	// The selection is made once: a caret placed in it stays.
	editor.SetSelection(text.Range{Start: 4, End: 4})
	painter.paintCanvas()
	if got := editor.Selection(); got != (text.Range{Start: 4, End: 4}) {
		t.Fatalf("a later paint selected %+v, want the caret 4", got)
	}
}

func TestSelectAllOnFocusKeepsSelectionOnRepeatedMotion(t *testing.T) {
	f := newSelectOnFocusFixture(t)
	x := f.bounds[0].X + 60
	for _, kind := range []platform.PointerEventKind{platform.PointerDown, platform.PointerMove, platform.PointerUp} {
		if err := f.pointerIn(t, 0, kind, x, 1, 0); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.path.Selection(); got != f.wholePath() {
		t.Fatalf("selection after press jitter = %+v", got)
	}
}
