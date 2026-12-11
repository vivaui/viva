package ui_test

import (
	"runtime"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// One Action, offered by a button, a menu item and a shortcut, runs the same
// thing; a disabled action answers none of them.
func TestActionButtonMenuItemAndShortcutRunOneThing(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var enabled ui.Var[bool]
	enabled.Set(true)
	runs := 0
	save := ui.Action{Label: "Save", Key: ui.ActionKey{Key: "f2"}, Enabled: &enabled, Run: func() { runs++ }}
	open := false
	d := openPage(t, func() {
		ui.Column().Children(func() {
			anchor := ui.Button("More")
			if anchor.Clicked() {
				open = true
			}
			ui.Menu(anchor, &open, func(m *ui.MenuItems) { m.Action(save) })
			ui.ActionButton(save)
			ui.Actions(save)
		})
	})
	d.key(gfx.KeyF2)
	if runs != 1 {
		t.Fatal("the shortcut did not run the action")
	}
	d.click("Save")
	if runs != 2 {
		t.Fatal("the button did not run the action")
	}
	d.click("More")
	d.click("Save") // the menu item is in front of the button
	if runs != 3 {
		t.Fatal("the menu item did not run the action")
	}
	enabled.Set(false)
	d.repaint()
	d.key(gfx.KeyF2)
	d.click("Save")
	if runs != 3 {
		t.Fatal("a disabled action answered")
	}
	enabled.Set(true)
	d.repaint()
	d.key(gfx.KeyF2)
	if runs != 4 {
		t.Fatal("an action that was enabled again did not answer")
	}
}

// Two actions that take the same shortcut in one place are reported when the
// paint has declared them, not left to overwrite each other at run time.
func TestActionsWithOneShortcutInOnePlaceAreReported(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	first := ui.Action{Label: "Save", Key: ui.ActionKey{Key: "f2"}, Run: func() {}}
	second := ui.Action{Label: "Save all", Key: ui.ActionKey{Key: "f2"}, Run: func() {}}
	mp := newMemoPage()
	defer func() {
		if r := recover(); r == nil || !strings.Contains(r.(string), "same shortcut") {
			t.Fatalf("recover() = %v", r)
		}
	}()
	mp.draw(func() { ui.Actions(first, second) })
}

// Two actions that take the same shortcut page-wide, one in the page and one
// in a scope, are reported when the paint has declared them: the page's
// shortcuts are walked outermost first, and the first keeps the chord.
func TestActionsWithOneShortcutInTwoScopesAreReported(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	save := ui.Action{Label: "Save", Key: ui.ActionKey{Key: "f2"}, Run: func() {}}
	mp := newMemoPage()
	defer func() {
		if r := recover(); r == nil || !strings.Contains(r.(string), "same shortcut") {
			t.Fatalf("recover() = %v", r)
		}
	}()
	mp.draw(func() {
		ui.Actions(save)
		ui.Memo(func() { ui.Actions(save) })
	})
}

// While an overlay is open no page-wide shortcut fires: two actions with one
// shortcut in a modal's body are not reported.
func TestActionsWithOneShortcutInAnOpenModalAreNotReported(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	open := true
	save := ui.Action{Label: "Save", Key: ui.ActionKey{Key: "f2"}, Run: func() {}}
	saveAll := ui.Action{Label: "Save all", Key: ui.ActionKey{Key: "f2"}, Run: func() {}}
	mp := newMemoPage()
	mp.draw(func() {
		ui.Modal(&open, "Settings", ui.ModalSpec{}, func() { ui.Actions(save, saveAll) }, nil)
	})
}
