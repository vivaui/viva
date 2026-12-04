package ui_test

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// foldModel is a window whose sidebar folds away and comes back by a Shortcut, a
// mouse button's Shortcut, a button clicked or pressed with Enter, and a press on a
// pad. Beside the sidebar is a Container whose query the fold answers the other
// way, so the paint that delivers each of them finds the answer wrong and is done
// again before the pass ends.
type foldModel struct {
	hidden bool
	wide   bool // the Container's query, as the last paint answered it
	// How many times each handler ran, and the work the button deferred.
	shortcuts, backs, clicks, afters, presses int
}

func (m *foldModel) page(c ui.C) {
	if ui.Shortcut(c, ui.Primary, "b") {
		m.shortcuts++
		m.hidden = !m.hidden
	}
	if ui.Shortcut(c, 0, "mouse_back") {
		m.backs++
		m.hidden = !m.hidden
	}
	ui.Column(c).Fill().Children(func() {
		ui.Row(c).Pad(8).Gap(8).Children(func() {
			if ui.Button(c, "Fold").Clicked() {
				m.clicks++
				m.hidden = !m.hidden
				c.After(func() { m.afters++ })
			}
			pad := ui.ID(c)
			ui.Column(c).Size(60, 30).Hit(pad, "Pad")
			if event, ok := c.Canvas().PointerOn(pad); ok && event.Kind == gfx.PointerDown && event.Button == gfx.PointerButtonPrimary {
				m.presses++
				m.hidden = !m.hidden
			}
		})
		ui.Row(c).FillWidth().Grow(1).Children(func() {
			if !m.hidden {
				ui.Column(c).Width(200).FillHeight()
			}
			ui.Container(c).Grow(1).FillHeight().Children(func() {
				m.wide = c.AtLeast(ui.Width(400))
				ui.Text(c, "Page")
			})
		})
	})
}

// A paint done again within one pass, because a Container's query got another
// answer than the layout gives, reads the event of the pass as delivered: each
// shortcut, click, key and press runs its handler once, and what a handler
// deferred runs once.
func TestAPaintDoneAgainDeliversTheEventOnce(t *testing.T) {
	m := &foldModel{}
	d := openPage(t, m.page)
	if m.hidden || m.wide {
		t.Fatalf("the window opens with the sidebar hidden %v and the page wide %v; want it shown and the page narrow", m.hidden, m.wide)
	}
	fold := func(what string, count *int, act func()) {
		t.Helper()
		before, hidden := *count, m.hidden
		act()
		if *count != before+1 {
			t.Fatalf("%s ran its handler %d times, want once", what, *count-before)
		}
		if m.hidden == hidden {
			t.Fatalf("%s left the sidebar hidden %v", what, m.hidden)
		}
		if m.wide != m.hidden {
			t.Fatalf("after %s the page is wide %v with the sidebar hidden %v: the query did not follow", what, m.wide, m.hidden)
		}
	}

	// Enter first, while nothing else has taken the focus: Tab gives it to the button.
	d.key(gfx.KeyTab)
	if got := d.Focused(); got != "Fold" {
		t.Fatalf("Tab focused %q, want the button", got)
	}
	fold("Enter on the button", &m.clicks, func() { d.key(gfx.KeyEnter) })
	if m.afters != 1 {
		t.Fatalf("Enter's deferred work ran %d times, want once", m.afters)
	}
	fold("a click", &m.clicks, func() { d.click("Fold") })
	if m.afters != 2 {
		t.Fatalf("after a click the deferred work has run %d times, want twice in all", m.afters)
	}

	shortcut := func() {
		if _, err := d.driver.ShortcutChord(ui.Primary, 'b'); err != nil {
			t.Fatal(err)
		}
	}
	fold("a Shortcut", &m.shortcuts, shortcut)
	fold("a Shortcut again", &m.shortcuts, shortcut)
	fold("a mouse button's Shortcut", &m.backs, func() { d.press("Pad", gfx.PointerButtonBack) })
	fold("a press on the pad", &m.presses, func() { d.press("Pad", gfx.PointerButtonPrimary) })
}
