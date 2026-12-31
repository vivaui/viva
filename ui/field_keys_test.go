package ui_test

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// A TextField's OnKey claims navigation keys while the field has the keyboard,
// leaves typing to the field, and refusal leaves the key to the page.
func TestTextFieldOnKeyClaimsKeysAndCanRefuse(t *testing.T) {
	var query ui.Field
	var seen []gfx.Key
	submitted := false
	d := openPage(t, func() {
		field := ui.TextField(&query, "Search", "")
		if field.Submitted() {
			submitted = true
		}
		field.OnKey(func(event gfx.KeyEvent) gfx.EventResult {
			seen = append(seen, event.Key)
			if event.Key == gfx.KeyDown {
				return gfx.EventResult{Handled: true}
			}
			return gfx.EventResult{} // Up and Enter are not the field's
		})
	})
	d.click("Search")
	d.typeText("ab")
	d.key(gfx.KeyDown)
	d.key(gfx.KeyUp)
	d.key(gfx.KeyEnter)
	if query.Text() != "ab" {
		t.Fatalf("typing reached %q, want the field to keep its text", query.Text())
	}
	want := []gfx.Key{gfx.KeyDown, gfx.KeyUp, gfx.KeyEnter}
	if len(seen) != len(want) {
		t.Fatalf("the handler saw %v, want %v", seen, want)
	}
	for i := range want {
		if seen[i] != want[i] {
			t.Fatalf("the handler saw %v, want %v", seen, want)
		}
	}
	if !submitted {
		t.Fatal("refusing Enter was not left to the page, so Submitted never fired")
	}
}

func TestTextFieldOnKeyNeedsATextField(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("OnKey on a container did not panic")
		}
	}()
	openPage(t, func() {
		ui.Column().OnKey(func(gfx.KeyEvent) gfx.EventResult { return gfx.EventResult{} })
	})
}

func TestTextAreaOnKeyPreservesEditing(t *testing.T) {
	var field ui.Field
	var claimed int
	routeEnter := false
	d := openPage(t, func() {
		ui.TextArea(&field, "Draft", "").Height(120).EnterRouting(routeEnter).OnKey(func(event gfx.KeyEvent) gfx.EventResult {
			if event.Key == gfx.KeyUp || event.Key == gfx.KeyEnter {
				claimed++
				return gfx.EventResult{Handled: true}
			}
			return gfx.EventResult{}
		})
	})
	d.click("Draft")
	d.typeText("a")
	d.key(gfx.KeyEnter)
	d.typeText("b")
	d.key(gfx.KeyUp)
	if field.Text() != "a\nb" || claimed != 1 || field.GetEditor().Caret() != 3 {
		t.Fatalf("claimed Up: %q, caret %d, claimed %d", field.Text(), field.GetEditor().Caret(), claimed)
	}
	field.Select(1, 1)
	routeEnter = true
	d.repaint()
	d.key(gfx.KeyDown)
	d.key(gfx.KeyEnter)
	if field.GetEditor().Caret() != 3 || field.Text() != "a\nb" || claimed != 2 {
		t.Fatalf("unclaimed Down and routed Enter: %q, caret %d, claimed %d", field.Text(), field.GetEditor().Caret(), claimed)
	}
}

// PaintLine draws the value of a single-line field in place of its label, and is left
// out for the placeholder and for a password.
func TestTextFieldPaintLine(t *testing.T) {
	var query ui.Field
	var painted []string
	query.PaintLine = func(canvas *gfx.Canvas, value string, bounds gfx.Rect, style gfx.TextStyle) {
		painted = append(painted, value)
		canvas.Label(value, bounds, style)
	}
	d := openPage(t, func() { ui.TextField(&query, "Search", "Type here") })
	d.click("Search")
	if len(painted) > 0 {
		t.Fatalf("the painter was given %q for an empty field", painted)
	}
	d.typeText("ab")
	if len(painted) == 0 || painted[len(painted)-1] != "ab" {
		t.Fatalf("the painter was given %q, want the value", painted)
	}
	painted, query.Secure = nil, true
	d.typeText("c")
	if len(painted) > 0 {
		t.Fatalf("the painter was given the password %q", painted)
	}
}

// A value longer than its field shows its start until the field has the keyboard, and
// follows the caret from then on.
func TestTextFieldRestsAtItsStart(t *testing.T) {
	var long, other ui.Field
	long.SetText("the quick brown fox jumps over the lazy dog")
	var left float32
	long.PaintLine = func(canvas *gfx.Canvas, value string, bounds gfx.Rect, style gfx.TextStyle) { left = bounds.X }
	d := openPage(t, func() {
		ui.TextField(&long, "Long", "").Width(80)
		ui.TextField(&other, "Other", "").Width(80)
	})
	start := left
	d.click("Long")
	d.key(gfx.KeyEnd)
	if left >= start {
		t.Fatalf("the line starts at %v with the caret at its end, want it left of %v", left, start)
	}
	d.click("Other")
	if left != start {
		t.Fatalf("the line starts at %v without the keyboard, want %v", left, start)
	}
}
