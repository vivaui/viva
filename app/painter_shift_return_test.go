package app

import (
	"testing"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/text"
)

// shiftReturnFixture is a window with a path field that listens for the pointer
// and an ordinary control to move the keyboard away. Listening makes the runtime
// run the paint again as a pointer event pass before it places the caret of a
// press, so a field that also selects on focus is selected there first.
type shiftReturnFixture struct {
	painter *painter
	path    *text.Editor
	bounds  gfx.Rect
}

func newShiftReturnFixture(t *testing.T, caret int) *shiftReturnFixture {
	t.Helper()
	fixture := &shiftReturnFixture{path: text.NewEditor("ab cd ef"), bounds: gfx.Rect{X: 10, Y: 8, Width: 260, Height: 36}}
	fixture.path.SetSelection(text.Range{Start: caret, End: caret})
	theme := gfx.LightTheme()
	config := Config{Title: "shift return", Width: 300, Height: 120}
	config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
		value := fixture.path.String()
		components.PaintInput(canvas, theme, fixture.bounds, components.InputSnapshot{
			ID: gfx.Item(1), Label: "Path", Value: value, HideEditorText: true, ShowCaret: true, SelectAllOnFocus: true,
			Caret: fixture.path.ByteOffset(fixture.path.Caret()),
		})
		// The field listens for the pointer without consuming the press: the
		// runtime paints the event pass first and places the caret after it.
		canvas.PointerOn(gfx.Item(1))
		canvas.HitWithOptions(gfx.Item(2), gfx.Rect{X: 10, Y: 70, Width: 260, Height: 36}, "Other", gfx.HitOptions{Role: gfx.RoleButton})
	}
	config.TextInput = func(context TextInputContext) *TextInput {
		if context.ID == gfx.Item(1) {
			return &TextInput{Editor: fixture.path}
		}
		return nil
	}
	var canvas gfx.Canvas
	fixture.painter = newTestPainter(t, &canvas, config)
	return fixture
}

// focusElsewhere moves the keyboard off the path field, as the user leaving it
// for another control does, and paints the interaction.
func (fixture *shiftReturnFixture) focusElsewhere(t testing.TB) {
	t.Helper()
	fixture.painter.focus.Apply(gfx.EventResult{Focus: gfx.Item(2)})
	fixture.painter.paintCanvas()
}

// shiftClick delivers the first press back into the path field with Shift held
// and releases it, as the user extending a selection does.
func (fixture *shiftReturnFixture) shiftClick(t testing.TB, x float32) {
	t.Helper()
	y := fixture.bounds.Y + fixture.bounds.Height/2
	for _, kind := range []platform.PointerEventKind{platform.PointerDown, platform.PointerUp} {
		if _, err := fixture.painter.pointerEvent(platform.PointerEvent{
			Kind: kind, X: x, Y: y, Button: gfx.PointerButtonPrimary, ClickCount: 1, Modifiers: gfx.ModifierShift,
		}); err != nil {
			t.Fatal(err)
		}
	}
}

// A first Shift-click that brings the keyboard back to a field selecting its
// whole value extends the selection from the caret the field had before the
// keyboard left: the entry's select-all must not move that anchor to 0.
func TestFirstShiftClickBackKeepsTheOriginalCaretAnchor(t *testing.T) {
	fixture := newShiftReturnFixture(t, 4)
	fixture.focusElsewhere(t)
	fixture.shiftClick(t, fixture.bounds.X+fixture.bounds.Width-2)
	if got, want := fixture.path.Selection(), (text.Range{Start: 4, End: 8}); got != want {
		t.Fatalf("the Shift-click that entered the field selected %+v, want the caret before it extended to %v: %+v", got, fixture.bounds.Width-2, want)
	}
}

// Without a caret before the keyboard left, the same Shift-click extends from
// 0: there is no original anchor to keep.
func TestFirstShiftClickBackWithoutACaretStartsAtZero(t *testing.T) {
	fixture := newShiftReturnFixture(t, 0)
	fixture.focusElsewhere(t)
	fixture.shiftClick(t, fixture.bounds.X+fixture.bounds.Width-2)
	if got, want := fixture.path.Selection(), (text.Range{Start: 0, End: 8}); got != want {
		t.Fatalf("the Shift-click that entered the field selected %+v, want the start extended to the click: %+v", got, want)
	}
}

// The entry itself still selects the whole value on a plain press, so the
// Shift-click behavior does not take the feature away.
func TestAPlainPressBackSelectsTheWholeValue(t *testing.T) {
	fixture := newShiftReturnFixture(t, 4)
	fixture.focusElsewhere(t)
	x, y := fixture.bounds.X+80, fixture.bounds.Y+fixture.bounds.Height/2
	for _, kind := range []platform.PointerEventKind{platform.PointerDown, platform.PointerUp} {
		if _, err := fixture.painter.pointerEvent(platform.PointerEvent{
			Kind: kind, X: x, Y: y, Button: gfx.PointerButtonPrimary, ClickCount: 1,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := fixture.path.Selection(), (text.Range{Start: 0, End: 8}); got != want {
		t.Fatalf("the plain press that entered the field selected %+v, want the whole value %+v", got, want)
	}
}
