package ui_test

import (
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// panel is the opaque surface of the popover a page has open, as the pointer sees it.
func panel(t *testing.T, d *pageDriver) gfx.Rect {
	t.Helper()
	for i, hit := range d.driver.Snapshot().Hits {
		if hit.Block && !hit.Backdrop {
			return d.driver.Snapshot().Hits[i].Bounds
		}
	}
	t.Fatal("no panel is open")
	return gfx.Rect{}
}

// A Popover that matches its anchor's width lines up with it on both edges, and keeps
// lined up as the anchor changes width: the panel takes the width of the layout that
// places it, never the one before it.
func TestAPopoverMatchesItsAnchorsWidth(t *testing.T) {
	open := true
	fieldWidth := float32(200)
	var field ui.Box
	d := openPage(t, func() {
		// In from the window's edge, where a panel is not shifted to stay inside it.
		ui.Row().Children(func() {
			ui.Slot().Width(40)
			field = ui.Row().Width(fieldWidth).Height(32)
		})
		ui.Popover(field, &open, ui.PopoverSpec{MatchAnchorWidth: true}, func() {
			ui.Text("Panel")
		})
	})
	for _, next := range []float32{200, 340, 120} {
		if next != fieldWidth {
			fieldWidth = next
			d.repaint()
		}
		anchor, surface := field.Rect(), panel(t, d)
		if surface.X != anchor.X || surface.X+surface.Width != anchor.X+anchor.Width {
			t.Fatalf("field %v and panel %v do not line up on both edges", anchor, surface)
		}
	}
}

// A Popover that does not match its anchor keeps the width it was given, under an
// anchor as wide or wider than it.
func TestAPopoverKeepsItsOwnWidthUnlessItMatchesItsAnchor(t *testing.T) {
	open := true
	var field ui.Box
	d := openPage(t, func() {
		ui.Row().Children(func() {
			ui.Slot().Width(40)
			field = ui.Row().Width(400).Height(32)
		})
		ui.Popover(field, &open, ui.PopoverSpec{Width: 160}, func() {
			ui.Text("Panel")
		})
	})
	if surface := panel(t, d); surface.Width != 160 {
		t.Fatalf("a panel of width 160 came out %v under a field %v wide", surface, field.Rect().Width)
	}
}

// A panel that matches its anchor's width costs what a fixed one does: the anchor is
// laid out before the popup is placed, so its width is a read, not a second pass.
func BenchmarkPagePopoverMatchingAnchorWidth(b *testing.B) {
	open := true
	page, canvas := ui.NewPage(ui.PageConfig{Theme: &pageTheme}), benchCanvas()
	var now time.Duration // the presence runs on a clock, as in a window
	canvas.SetClock(func() time.Duration { return now })
	view := func() {
		ui.Column().Pad(16).Children(func() {
			more := ui.Button("More")
			ui.Popover(more, &open, ui.PopoverSpec{MatchAnchorWidth: true}, func() {
				ui.Button("Rename")
				ui.Button("Delete")
			})
		})
	}
	b.ReportAllocs()
	for b.Loop() {
		now += 16 * time.Millisecond
		drawPage(page, canvas, view)
	}
}
