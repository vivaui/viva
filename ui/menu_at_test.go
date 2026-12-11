package ui_test

import (
	"testing"

	"github.com/vivaui/viva/ui"
)

// A menu opened against a rectangle of the application's own surface opens
// below it, flips above it at the bottom of the window, and works as a Menu.
func TestMenuAtOpensAgainstARectangle(t *testing.T) {
	open, renamed := true, false
	anchor := ui.Rect{X: 40, Y: 40, Width: 80, Height: 24}
	d := openPage(t, func(c ui.C) {
		ui.Text(c, "surface")
		ui.MenuAt(c, &open, anchor, func(menu *ui.MenuItems) {
			if menu.Item("Rename").Clicked() {
				renamed = true
			}
			menu.Item("Delete")
		})
	})
	if item := d.hit("Rename"); item.Bounds.Y < anchor.Y+anchor.Height {
		t.Fatalf("a menu under room opened at %v, over its anchor %v", item.Bounds, anchor)
	}

	anchor.Y = 450 // the window is 480 tall: no room below
	d.repaint()
	if item := d.hit("Delete"); item.Bounds.Y+item.Bounds.Height > anchor.Y {
		t.Fatalf("a menu at the bottom opened at %v, not above its anchor %v", item.Bounds, anchor)
	}
	d.click("Rename")
	if !renamed || open {
		t.Fatalf("choosing an item: renamed %v, still open %v", renamed, open)
	}
}

// Align(End) lines a menu's right edge up with its anchor's: the menu of a
// trigger at a panel's right end opens to the anchor's left, under the pointer,
// where the default (Start) would run it off the anchor's right edge.
func TestMenuAlignEndHangsOffTheAnchorRight(t *testing.T) {
	anchor := ui.Rect{X: 200, Y: 40, Width: 40, Height: 24}
	view := func(align func(*ui.MenuItems)) func(ui.C) {
		open := true
		return func(c ui.C) {
			ui.Text(c, "surface")
			ui.MenuAt(c, &open, anchor, func(menu *ui.MenuItems) {
				align(menu)
				menu.Item("Rename")
				menu.Item("Delete")
			})
		}
	}
	start := openPage(t, view(func(*ui.MenuItems) {})).hit("Rename")
	if start.Bounds.X < anchor.X {
		t.Fatalf("a default menu opened at %v, left of its anchor %v", start.Bounds, anchor)
	}
	end := openPage(t, view(func(menu *ui.MenuItems) { menu.Align(ui.End) })).hit("Rename")
	if end.Bounds.X >= anchor.X {
		t.Fatalf("a menu aligned to the end at %v did not open to the left of its anchor %v", end.Bounds, anchor)
	}
	if end.Bounds.X+end.Bounds.Width > anchor.X+anchor.Width+0.5 {
		t.Fatalf("a menu aligned to the end at %v runs past the anchor's right edge %v", end.Bounds, anchor)
	}
}
