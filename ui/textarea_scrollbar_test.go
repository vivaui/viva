package ui_test

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestTextAreaScrollbar(t *testing.T) {
	var notes ui.Field
	notes.SetText(strings.Repeat("wrapped line ", 160))
	notes.Select(0, 0)
	show := true
	d := openPage(t, func() {
		if show {
			ui.TextArea(&notes, "Notes", "", ui.ShowScrollbar()).Size(200, 110)
		} else {
			ui.TextArea(&notes, "Notes", "").Size(200, 110)
		}
	})
	bar := d.hit("Vertical scrollbar")
	layout := notes.GetArea()
	x, y := bar.Bounds.X+bar.Bounds.Width/2, bar.Bounds.Y+5
	if bar.Bounds.Width <= 0 || x < layout.Content.X+layout.Content.Width {
		t.Fatalf("bar %v overlaps text %v or has the wrong width", bar.Bounds, layout.Content)
	}
	if err := d.driver.Press(x, y, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	bottom := bar.Bounds.Y + bar.Bounds.Height
	if err := d.driver.Move(x, bottom); err != nil {
		t.Fatal(err)
	}
	if err := d.driver.Release(x, bottom, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if layout.Scroll <= 0 {
		t.Fatal("dragging the thumb did not scroll the wrapped rows")
	}
	before := layout.Scroll
	if err := d.driver.Scroll(gfx.ScrollEvent{X: x, Y: y, DeltaY: -12, Precise: true}); err != nil {
		t.Fatal(err)
	}
	if layout.Scroll != before-12 {
		t.Fatalf("wheel over the bar moved the rows from %v to %v", before, layout.Scroll)
	}
	show = false
	d.repaint()
	if d.has("Vertical scrollbar") || layout.Wheel(gfx.ScrollEvent{X: x, Y: y, DeltaY: -12}) {
		t.Fatal("removing the bar left a hit or wheel target")
	}
	show = true
	notes.SetText("one line")
	d.repaint()
	if d.has("Vertical scrollbar") || layout.Scroll != 0 {
		t.Fatal("a short value kept the bar or its old offset")
	}
}

func TestTextAreaScrollbarUsesTheDeclaredLayout(t *testing.T) {
	var notes ui.Field
	notes.SetText(strings.Repeat("line\n", 50))
	replace := false
	d := openPage(t, func() {
		ui.TextArea(&notes, "Notes", "", ui.ShowScrollbar()).Size(200, 100)
		if replace {
			// A drawer selected another item after declaring this frame's editor.
			notes = ui.Field{}
			notes.SetText("another item")
			replace = false
		}
	})
	d.hit("Vertical scrollbar")
	replace = true
	d.repaint()
	d.repaint()
	if d.has("Vertical scrollbar") || d.hit("Notes").Value != "another item" {
		t.Fatal("the replacement inherited the first editor's scrollbar")
	}
}

func TestTextAreaScrollbarFollowsFieldState(t *testing.T) {
	var notes ui.Field
	notes.SetText(strings.Repeat("line\n", 30))
	disabled := false
	d := openPage(t, func() {
		ui.TextArea(&notes, "Notes", "", ui.ShowCount(), ui.ShowScrollbar()).
			Size(240, 130).ReadOnly(true).Disabled(disabled)
	})
	bar := d.hit("Vertical scrollbar").Bounds
	text := notes.GetArea().Content
	if bar.Y != text.Y || bar.Height != text.Height {
		t.Fatalf("track %v should cover the rows %v, leaving out the count", bar, text)
	}
	disabled = true
	d.repaint()
	if d.has("Vertical scrollbar") {
		t.Fatal("a disabled field kept its draggable bar")
	}
}

func TestTextAreaScrollbarIgnoresPlaceholder(t *testing.T) {
	var notes ui.Field
	long := strings.Repeat("line\n", 30)
	d := openPage(t, func() {
		ui.TextArea(&notes, "Notes", long, ui.ShowScrollbar()).Size(200, 100)
	})
	checkEmpty := func() {
		t.Helper()
		layout := notes.GetArea()
		if d.has("Vertical scrollbar") || layout.Wheel(gfx.ScrollEvent{
			X: layout.Content.X + 1, Y: layout.Content.Y + 1, DeltaY: 12, Precise: true,
		}) || layout.Scroll != 0 {
			t.Fatal("placeholder rows became scrollable")
		}
	}
	checkEmpty()
	notes.SetText(long)
	d.repaint()
	d.hit("Vertical scrollbar")
	notes.SetText("")
	d.repaint()
	checkEmpty()
}
