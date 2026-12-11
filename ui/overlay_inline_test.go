package ui_test

import (
	"runtime"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// An overlay's content is the caller's: a scope that declares an overlay while
// it shows is declared in every paint, as the root is, and one whose overlay is
// closed is kept. Nothing is kept of the caller's functions for that, so the
// content may be written inline: a steady paint with an open overlay of each
// kind allocates nothing.
func TestOverlaysKeepTheirCallerOnlyWhileClosedAndKeepNoFunctions(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	kinds := []struct {
		name    string
		overlay func(open *bool, label string)
	}{
		{"Modal", func(open *bool, label string) {
			ui.Modal(open, "Edit", ui.ModalSpec{}, func() { ui.Text(label) }, func() { ui.Button("Save") })
		}},
		{"Drawer", func(open *bool, label string) {
			ui.Drawer(open, "Panel", ui.DrawerSpec{Size: 300}, func() { ui.Text(label) }, func() { ui.Button("Done") })
		}},
		{"Popover", func(open *bool, label string) {
			ui.Popover(ui.Button("More"), open, ui.PopoverSpec{Instant: true}, func() { ui.Text(label) })
		}},
		{"MenuAt", func(open *bool, label string) {
			ui.MenuAt(open, ui.Rect{X: 40, Y: 40, Width: 80, Height: 24}, func(menu *ui.MenuItems) { menu.Item(label) })
		}},
		{"Dialog", func(open *bool, label string) {
			if *open {
				ui.Dialog(ui.DialogSpec{Title: "Review", Scope: gfx.Item(900)}).Body(func() { ui.Text(label) })
			}
		}},
	}
	for _, kind := range kinds {
		t.Run(kind.name, func(t *testing.T) {
			open, runs := false, 0
			label := "Content of " + kind.name
			view := func() {
				// A Dialog is declared or not by its caller, which reads open
				// itself; the others hold open and are told it by their route.
				caller := false
				if kind.name == "Dialog" {
					caller = open
				}
				ui.MemoOn(caller, func() {
					runs++
					ui.Text("Page")
					kind.overlay(&open, label)
				})
			}
			mp := newMemoPage()
			defer mp.page.Close()
			for range 3 {
				mp.draw(view)
			}
			if runs != 1 {
				t.Fatalf("a closed %s declared its caller %d times in 3 paints", kind.name, runs)
			}
			open = true
			for range 3 {
				mp.draw(view)
			}
			if runs != 4 || !mp.shows(label) {
				t.Fatalf("an open %s: caller declared %d times, content shown %v", kind.name, runs, mp.shows(label))
			}
			if allocs := testing.AllocsPerRun(50, func() { mp.draw(view) }); allocs != 0 {
				t.Fatalf("a steady paint with an open %s and inline content allocated %v times", kind.name, allocs)
			}
			open = false
			mp.draw(view)
			closed := runs
			for range 3 {
				mp.draw(view)
			}
			if runs != closed || mp.shows(label) {
				t.Fatalf("a %s closed again: caller declared %d more times, content shown %v", kind.name, runs-closed, mp.shows(label))
			}
		})
	}
}

// shows reports whether the last paint drew text.
func (mp *memoPage) shows(text string) bool {
	for _, t := range mp.Surface.Texts() {
		if t.Value == text {
			return true
		}
	}
	return false
}
