package ui_test

import (
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestMemoMenuOpensAndMovesWithItsRetainedAnchor(t *testing.T) {
	open, top, runs := false, float32(0), 0
	view := func() {
		ui.Slot().Height(top)
		ui.Memo(func() {
			runs++
			anchor := ui.Button("More")
			ui.Menu(anchor, &open, func(menu *ui.MenuItems) {
				menu.Item("Rename")
				menu.Item("Delete")
			})
		})
	}
	mp := newMemoPage()
	defer mp.page.Close()
	for range 3 {
		mp.draw(view)
	}
	open = true
	for _, next := range []float32{0, 60, 20} {
		top = next
		mp.draw(view)
		var anchor, menu gfx.Rect
		for _, hit := range mp.Surface.Hits() {
			if hit.Label == "More" {
				anchor = hit.Bounds
			}
			if hit.Role == gfx.RoleMenu {
				menu = hit.Bounds
			}
		}
		if menu.Width == 0 || menu.Y != anchor.Y+anchor.Height+4 {
			t.Fatalf("runs=%d anchor=%v menu=%v", runs, anchor, menu)
		}
	}
}

func TestMemoMenuAndContextMenuPreserveNativeInput(t *testing.T) {
	for _, check := range []bool{false, true} {
		for _, context := range []bool{false, true} {
			name := map[bool]string{false: "Retained", true: "Check"}[check] + "/" +
				map[bool]string{false: "Menu", true: "Context"}[context]
			t.Run(name, func(t *testing.T) {
				m := &menuModel{locked: true}
				d := openPageWith(t, ui.PageConfig{MemoCheck: check, View: func() {
					ui.Memo(func() {
						target := ui.Button("More")
						body := func(menu *ui.MenuItems) {
							menu.Item("Unavailable").Disabled(true)
							if menu.Item("Rename").Clicked() {
								m.renamed++
							}
							menu.Sub("Move", func(child *ui.MenuItems) {
								if child.Item("Staging").Clicked() {
									m.copied++
								}
							})
						}
						if context {
							ui.ContextMenu(target, body)
						} else {
							if target.Clicked() {
								m.open = !m.open
							}
							ui.Menu(target, &m.open, body)
						}
					})
				}}, app.Config{})
				for range 3 {
					d.repaint()
				}
				if context {
					d.secondaryClick("More")
				} else {
					d.click("More")
				}
				d.key(gfx.KeyDown)
				if d.Focused() != "Rename" {
					t.Fatal("a retained menu did not skip its disabled row")
				}
				d.key(gfx.KeyDown)
				d.key(gfx.KeyRight)
				if d.Focused() != "Staging" {
					t.Fatal("a retained menu did not open and focus its submenu")
				}
				d.key(gfx.KeyEnter)
				if m.copied != 1 || d.has("Rename") || d.has("Staging") {
					t.Fatal("a retained submenu did not activate once and close the chain")
				}
				if err := d.driver.Advance(300 * time.Millisecond); err != nil {
					t.Fatal(err)
				}
				if d.Focused() != "More" {
					t.Fatal("closing a retained menu did not return focus")
				}
			})
		}
	}
}

func TestMemoContextMenuKeyboardUsesMovedTargetGeometry(t *testing.T) {
	top, runs := float32(0), 0
	d := openPage(t, func() {
		ui.Slot().Height(top)
		ui.Memo(func() {
			runs++
			target := ui.Button("Target")
			ui.ContextMenu(target, func(menu *ui.MenuItems) { menu.Item("Rename") })
		})
	})
	for range 3 {
		d.repaint()
	}
	top = 100
	d.repaint()
	if runs != 1 {
		t.Fatal("moving a context-menu target redeclared its caller")
	}
	d.click("Target")
	if err := d.driver.Key(gfx.KeyF10, gfx.ModifierShift); err != nil {
		t.Fatal(err)
	}
	target, menu := d.hit("Target").Bounds, d.hit("Rename").Bounds
	if menu.Y < target.Y+target.Height {
		t.Fatal("Shift+F10 anchored the menu to an old frame's target position")
	}
	d.key(gfx.KeyTab)
	if !d.has("Rename") {
		t.Fatal("Tab closed a retained context menu")
	}
	d.key(gfx.KeyEscape)
	if d.has("Rename") {
		t.Fatal("Escape did not close a retained context menu")
	}
}

func TestMemoContextMenuAtKeepsExternalOpenState(t *testing.T) {
	open, chosen := false, 0
	view := func() {
		ui.Memo(func() {
			target := ui.Button("Target")
			ui.ContextMenuAt(target, &open, gfx.Point{X: 160, Y: 80}, func(menu *ui.MenuItems) {
				if menu.Item("Rename").Clicked() {
					chosen++
				}
			})
		})
	}
	d := openPage(t, view)
	for range 3 {
		d.repaint()
	}
	open = true
	d.repaint()
	d.click("Rename")
	if open || chosen != 1 {
		t.Fatal("a retained ContextMenuAt lost external dismissal state or its action")
	}
}

func TestMemoMenuRemovalRetiresItsContentAndContextTarget(t *testing.T) {
	show, open, value := true, true, ""
	view := func() {
		if show {
			ui.Memo(func() {
				target := ui.Button("Target")
				ui.ContextMenu(target, func(menu *ui.MenuItems) { menu.Item("Context action") })
				ui.Menu(target, &open, func(menu *ui.MenuItems) {
					menu.WidthRange(240, 240)
					menu.ContentPage(48, func(_ ui.Rect) {
						ui.TextField(&value, "Name", "").Width(200)
					})
				})
			})
		}
	}
	mp := newMemoPage()
	for range 3 {
		mp.draw(view)
	}
	field := embeddedHitID(t, mp.Surface, "Name")
	target := embeddedHitID(t, mp.Surface, "Target")
	show = false
	mp.draw(view)
	if mp.page.Overlay() || mp.page.TextInput(app.TextInputContext{ID: field}) != nil {
		t.Fatal("removing a menu caller retained its overlay or native editor")
	}
	if mp.page.Key(gfx.KeyEvent{Target: target, Key: gfx.KeyF10, Modifiers: gfx.ModifierShift}).Handled {
		t.Fatal("removing a caller retained its context-menu keyboard target")
	}
	mp.page.Close()
	if mp.page.Key(gfx.KeyEvent{Target: target, Key: gfx.KeyF10, Modifiers: gfx.ModifierShift}).Handled {
		t.Fatal("closing the page retained a context-menu target")
	}
}
