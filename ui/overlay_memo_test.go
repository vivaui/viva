package ui_test

import (
	"testing"

	"github.com/vivaui/viva/ui"
)

// An Overlay's rectangle is the page's: it does not move with the Memo that
// declares it. A Memo that moved is declared again, and the overlay stays where
// a page that declared everything would put it.
func TestMemoOverlayStaysAtThePageRectangleWhenItsScopeMoves(t *testing.T) {
	prefix, runs := false, 0
	declare := func() {
		ui.Column().Children(func() {
			if prefix {
				ui.Text("Before").Height(30).Shrink(0)
			}
			ui.Memo(func() {
				runs++
				ui.Text("Body").Height(20).Shrink(0)
				ui.Overlay(ui.OverlaySpec{Band: ui.LayerPaneChrome, Bounds: ui.Rect{X: 40, Y: 60, Width: 100, Height: 50}}).
					Children(func() { ui.Text("Overlay") })
			})
		})
	}
	mp := newMemoPage()
	mp.draw(declare)
	mp.draw(declare)
	if runs != 1 {
		t.Fatal("a scope holding an overlay was not retained while it stayed put")
	}
	prefix = true
	mp.draw(declare)
	if runs != 2 {
		t.Fatal("a moved scope holding an overlay was copied to where it is now")
	}
	fresh := newMemoPage()
	fresh.draw(declare)
	assertScrollPaint(t, mp, fresh)
}
