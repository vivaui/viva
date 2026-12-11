package ui_test

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestMemoMenuAtOwnsItsPageContentAndNativeEditor(t *testing.T) {
	open, value := true, ""
	d := openPage(t, func() {
		ui.Memo(func() {
			ui.MenuAt(&open, ui.Rect{X: 40, Y: 40, Width: 100, Height: 24}, func(menu *ui.MenuItems) {
				menu.WidthRange(240, 240)
				menu.Item("Rename")
				menu.ContentPage(48, func(_ ui.Rect) {
					ui.TextField(&value, "Name", "").Width(200)
				})
				menu.Item("Delete")
			})
		})
	})
	for range 4 {
		d.repaint()
	}
	id := d.hit("Name").ID
	d.click("Name")
	d.typeText("typed")
	if value != "typed" || !open {
		t.Fatal("retained MenuAt lost its page editor or treated it as a menu item")
	}
	open = false
	d.repaint()
	if d.has("Name") || d.page.TextInput(app.TextInputContext{ID: id}) != nil {
		t.Fatal("closing MenuAt retained its page content or native editor")
	}
}

func TestMemoMenuAtPageContentGetsIndependentIdentities(t *testing.T) {
	open := true
	first, last := "", ""
	view := func() {
		ui.Memo(func() {
			ui.Key("first")
			ui.MenuAt(&open, ui.Rect{X: 40, Y: 40}, func(menu *ui.MenuItems) {
				menu.ContentPage(48, func(_ ui.Rect) {
					ui.TextField(&first, "First", "")
				})
			})
			ui.Key("last")
			ui.MenuAt(&open, ui.Rect{X: 320, Y: 40}, func(menu *ui.MenuItems) {
				menu.ContentPage(48, func(_ ui.Rect) {
					ui.TextField(&last, "Last", "")
				})
			})
		})
	}
	mp := newMemoPage()
	defer mp.page.Close()
	for range 4 {
		mp.draw(view)
		firstID := embeddedHitID(t, mp.Surface, "First")
		lastID := embeddedHitID(t, mp.Surface, "Last")
		if firstID == lastID {
			t.Fatal("independent MenuAt roots gave page controls the same identity")
		}
		for _, id := range []gfx.ID{firstID, lastID} {
			if mp.page.TextInput(app.TextInputContext{ID: id}) == nil {
				t.Fatal("retaining independent MenuAt roots lost a native editor")
			}
		}
	}
}
