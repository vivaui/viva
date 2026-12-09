package components

import (
	"testing"

	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/gfx"
)

// A single-line input group that paints its own text must scroll it, as the
// standalone Input does: the caret at the end of a value wider than the control
// stays inside the control, and the platform is told the same offset.
func TestInputGroupScrollsALongSecureValueToKeepTheCaretInView(t *testing.T) {
	const cell = 10
	theme := gfx.LightTheme()
	bounds := gfx.Rect{X: 0, Y: 0, Width: 100, Height: 32}
	value := "0123456789abcdefghij" // 20 cells, twice the field
	scroll := new(base.InputScroll)

	canvas := fixedWidth(cell)
	layout := PaintInputGroup(canvas, theme, bounds, InputGroupSnapshot{
		ID: gfx.Item(1), Label: "Password", Value: value, Secure: true,
		Focused: true, HideEditorText: true, ShowCaret: true,
		Caret: len(value), Scroll: scroll,
	})
	caret, ok := caretRect(canvas, theme.Foreground)
	if !ok {
		t.Fatal("the group painted no caret")
	}
	if caret.Bounds.X < layout.Control.X || caret.Bounds.X+caret.Bounds.Width > layout.Control.X+layout.Control.Width {
		t.Fatalf("caret at %+v is outside the control %+v", caret.Bounds, layout.Control)
	}
	if scroll.Offset() == 0 {
		t.Fatal("the caret at the end of a long value did not scroll the line")
	}
	if got := hitTextAt(canvas, 0).Scroll; got != scroll.Offset() {
		t.Fatalf("the platform is told the line is scrolled by %v, want %v", got, scroll.Offset())
	}
}

// Selection and reveal use the same scrolled line: the visible selection stays
// inside the control, and the platform's hit geometry follows it.
func TestInputGroupScrollsSelectionAndReveal(t *testing.T) {
	const cell = 10
	theme := gfx.LightTheme()
	bounds := gfx.Rect{X: 0, Y: 0, Width: 100, Height: 32}
	value := "0123456789abcdefghij"
	selectionColor, _ := selectionColors(theme)
	for _, secure := range []bool{true, false} {
		name := "revealed"
		if secure {
			name = "secure"
		}
		t.Run(name, func(t *testing.T) {
			scroll := new(base.InputScroll)
			canvas := fixedWidth(cell)
			layout := PaintInputGroup(canvas, theme, bounds, InputGroupSnapshot{
				ID: gfx.Item(1), Label: "Password", Value: value, Secure: secure,
				Focused: true, HideEditorText: true,
				SelectionStart: 10, SelectionEnd: 15, Caret: 15, Scroll: scroll,
			})
			if scroll.Offset() == 0 {
				t.Fatal("a selection at the end of a long value did not scroll the line")
			}
			if got := hitTextAt(canvas, 0).Scroll; got != scroll.Offset() {
				t.Fatalf("the platform is told the line is scrolled by %v, want %v", got, scroll.Offset())
			}
			selection := false
			for _, rectangle := range canvas.Rectangles() {
				if rectangle.Color != selectionColor || rectangle.Bounds.Width <= 0 {
					continue
				}
				selection = true
				if rectangle.Bounds.X < layout.Control.X || rectangle.Bounds.X+rectangle.Bounds.Width > layout.Control.X+layout.Control.Width {
					t.Fatalf("selection at %+v is outside the control %+v", rectangle.Bounds, layout.Control)
				}
			}
			if !selection {
				t.Fatal("the group painted no selection")
			}
		})
	}
}
