package app

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/text"
)

func shiftPointer(t *testing.T, fixture *handledCaretFixture, kind platform.PointerEventKind, x float32, clicks int) {
	t.Helper()
	if _, err := fixture.painter.pointerEvent(platform.PointerEvent{
		Kind: kind, X: x, Y: 10, Button: gfx.PointerButtonPrimary, ClickCount: clicks,
		Modifiers: gfx.ModifierShift,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestShiftClickExtendsTextFieldSelection(t *testing.T) {
	for _, events := range []bool{false, true} {
		provider := "editor"
		if events {
			provider = "events"
		}
		t.Run(provider, func(t *testing.T) {
			fixture := newHandledCaretFixture(t, events)
			fixture.pointer(t, platform.PointerDown, 10, 1)
			fixture.pointer(t, platform.PointerUp, 10, 1)
			if got := fixture.editor.Selection(); got != (text.Range{Start: 1, End: 1}) {
				t.Fatalf("click = %+v, want caret 1", got)
			}
			shiftPointer(t, fixture, platform.PointerDown, 40, 1)
			shiftPointer(t, fixture, platform.PointerUp, 40, 1)
			if got := fixture.editor.Selection(); got != (text.Range{Start: 1, End: 4}) {
				t.Fatalf("shift-click from a collapsed caret = %+v, want 1..4", got)
			}
			// A Shift-click inside the selection moves the caret end and keeps
			// the anchor.
			shiftPointer(t, fixture, platform.PointerDown, 30, 1)
			shiftPointer(t, fixture, platform.PointerUp, 30, 1)
			if got := fixture.editor.Selection(); got != (text.Range{Start: 1, End: 3}) {
				t.Fatalf("shift-click back inside the selection = %+v, want 1..3", got)
			}
			// A Shift-click before the anchor selects backwards; its anchor is
			// the fixed end (1), not the caret that just moved.
			shiftPointer(t, fixture, platform.PointerDown, 0, 1)
			shiftPointer(t, fixture, platform.PointerUp, 0, 1)
			if got, caret := fixture.editor.Selection(), fixture.editor.Caret(); got != (text.Range{Start: 0, End: 1}) || caret != 0 {
				t.Fatalf("shift-click before the anchor = %+v caret %d, want 0..1 caret 0", got, caret)
			}
			shiftPointer(t, fixture, platform.PointerDown, 60, 1)
			shiftPointer(t, fixture, platform.PointerUp, 60, 1)
			if got := fixture.editor.Selection(); got != (text.Range{Start: 1, End: 6}) {
				t.Fatalf("shift-click after a backwards selection = %+v, want 1..6", got)
			}
			if fixture.editor.String() != "ab cd\nef" || fixture.editor.CanUndo() {
				t.Fatal("shift-click changed the text or its history")
			}
		})
	}
}

func TestShiftClickDragKeepsTheOriginalAnchor(t *testing.T) {
	for _, events := range []bool{false, true} {
		provider := "editor"
		if events {
			provider = "events"
		}
		t.Run(provider, func(t *testing.T) {
			fixture := newHandledCaretFixture(t, events)
			fixture.pointer(t, platform.PointerDown, 20, 1)
			fixture.pointer(t, platform.PointerUp, 20, 1)
			shiftPointer(t, fixture, platform.PointerDown, 50, 1)
			if got := fixture.editor.Selection(); got != (text.Range{Start: 2, End: 5}) {
				t.Fatalf("shift press = %+v, want 2..5", got)
			}
			fixture.pointer(t, platform.PointerMove, 80, 1)
			if got := fixture.editor.Selection(); got != (text.Range{Start: 2, End: 8}) {
				t.Fatalf("shift drag = %+v, want 2..8", got)
			}
			fixture.pointer(t, platform.PointerUp, 80, 1)
			if got := fixture.editor.Selection(); got != (text.Range{Start: 2, End: 8}) {
				t.Fatalf("shift drag release = %+v, want 2..8", got)
			}
		})
	}
}

func TestShiftClickAfterAReversedDragKeepsItsAnchor(t *testing.T) {
	for _, events := range []bool{false, true} {
		provider := "editor"
		if events {
			provider = "events"
		}
		t.Run(provider, func(t *testing.T) {
			fixture := newHandledCaretFixture(t, events)
			fixture.pointer(t, platform.PointerDown, 70, 1)
			fixture.pointer(t, platform.PointerMove, 20, 1)
			fixture.pointer(t, platform.PointerUp, 20, 1)
			if got, caret := fixture.editor.Selection(), fixture.editor.Caret(); got != (text.Range{Start: 2, End: 7}) || caret != 2 {
				t.Fatalf("backwards drag = %+v caret %d, want 2..7 caret 2", got, caret)
			}
			shiftPointer(t, fixture, platform.PointerDown, 10, 1)
			shiftPointer(t, fixture, platform.PointerUp, 10, 1)
			if got := fixture.editor.Selection(); got != (text.Range{Start: 1, End: 7}) {
				t.Fatalf("shift-click after a backwards drag = %+v, want 1..7", got)
			}
		})
	}
}
