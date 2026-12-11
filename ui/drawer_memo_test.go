package ui_test

import (
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestMemoDrawerUpdatesOnlyItsDetachedContents(t *testing.T) {
	open := false
	parentRuns, bodyRuns := 0, 0
	value := ""
	view := func() {
		ui.Memo(func() {
			parentRuns++
			ui.Text("Page")
			ui.Drawer(&open, "Panel", ui.DrawerSpec{Size: 300}, func() {
				bodyRuns++
				ui.TextField(&value, "Name", "")
			}, func() { ui.Button("Done") })
		})
	}
	mp := newMemoPage()
	for range 3 {
		mp.draw(view)
	}
	open = true
	for range 4 {
		mp.draw(view)
	}
	value = "programmatic"
	mp.draw(view)
	name := embeddedHitID(t, mp.Surface, "Name")
	open = false
	mp.draw(view)
	if result := mp.page.Key(gfx.KeyEvent{Target: name, Text: "x"}); result.Handled {
		t.Fatal("a closed drawer retained its old editor route")
	}
	mp.page.Close()
}

func TestMemoDrawerWindowDismissalAndNonModalParity(t *testing.T) {
	for _, nonModal := range []bool{false, true} {
		t.Run(map[bool]string{false: "Modal", true: "NonModal"}[nonModal], func(t *testing.T) {
			m := &drawerModel{title: "Panel", nonModal: nonModal}
			d := openPage(t, func() { ui.Memo(func() { m.page() }) })
			d.click("Open")
			if err := d.driver.Advance(time.Second); err != nil {
				t.Fatal(err)
			}
			if d.page.Overlay() == nonModal {
				t.Fatal("a retained drawer changed its modal boundary")
			}
			if nonModal {
				if d.Focused() == "Name" {
					t.Fatal("a retained non-modal drawer stole the page's keyboard")
				}
				if _, err := d.driver.ShortcutChord(ui.Primary, 's'); err != nil {
					t.Fatal(err)
				}
				if m.saves != 1 {
					t.Fatal("a retained non-modal drawer blocked the page shortcut")
				}
			} else if d.Focused() != "Name" {
				t.Fatal("a retained modal drawer did not focus its body")
			}
			d.click("Done")
			if m.open {
				t.Fatal("a retained drawer footer did not dismiss its panel")
			}
		})
	}
}

func TestMemoOverlayRestoresCrossComponentDeclarationOrder(t *testing.T) {
	for _, modalLast := range []bool{false, true} {
		t.Run(map[bool]string{false: "DrawerLast", true: "ModalLast"}[modalLast], func(t *testing.T) {
			modal, drawer := true, true
			view := func() {
				ui.Memo(func() {
					showModal := func() {
						ui.Modal(&modal, "Modal", ui.ModalSpec{}, func() { ui.Button("Modal button") }, nil)
					}
					showDrawer := func() {
						ui.Drawer(&drawer, "Drawer", ui.DrawerSpec{Size: 300}, func() { ui.Button("Drawer button") }, nil)
					}
					if modalLast {
						showDrawer()
						showModal()
					} else {
						showModal()
						showDrawer()
					}
				})
			}
			mp := newMemoPage()
			firstLabel := ""
			for range 4 {
				mp.draw(view)
				lastLabel := ""
				for _, hit := range mp.Surface.Hits() {
					if hit.Label == "Modal button" || hit.Label == "Drawer button" {
						lastLabel = hit.Label
					}
				}
				if firstLabel == "" {
					firstLabel = lastLabel
				} else if lastLabel != firstLabel {
					t.Fatal("retaining the caller reordered its modal and drawer roots")
				}
			}
			if firstLabel == "" {
				t.Fatal("the overlay fixture exposed no content buttons")
			}
			mp.page.Close()
		})
	}
}

func TestMemoDrawerCheckModeKeepsFooterGeometry(t *testing.T) {
	m := &drawerModel{title: "Panel", open: true}
	d := openPageWith(t, ui.PageConfig{MemoCheck: true, View: func() {
		ui.Memo(func() { m.page() })
	}}, app.Config{})
	for range 3 {
		d.repaint()
	}
	d.click("Done")
	if m.open {
		t.Fatal("a checked drawer could not close from its footer")
	}
}
