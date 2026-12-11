package ui_test

import (
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestMemoMenuAtOpensAndClosesWithoutDeclaringItsCaller(t *testing.T) {
	open, show := false, true
	parentRuns, bodyRuns := 0, 0
	anchor := ui.Rect{X: 80, Y: 80, Width: 100, Height: 24}
	view := func() {
		if show {
			ui.Memo(func() {
				parentRuns++
				ui.Text("Page")
				ui.MenuAt(&open, anchor, func(menu *ui.MenuItems) {
					bodyRuns++
					menu.Item("Rename")
					menu.Item("Delete")
				})
			})
		}
	}
	mp := newMemoPage()
	for range 3 {
		mp.draw(view)
	}
	if parentRuns != 1 || bodyRuns != 0 {
		t.Fatal("a closed MenuAt ran its body or redeclared its caller")
	}
	open = true
	for range 3 {
		mp.draw(view)
	}
	if bodyRuns != 3 || !mp.page.Overlay() {
		t.Fatal("opening MenuAt did not declare its menu in each paint")
	}
	for _, hit := range mp.Surface.Hits() {
		if hit.Label == "Rename" && hit.Bounds.Y < anchor.Y+anchor.Height {
			t.Fatal("retaining MenuAt changed its rectangle anchor")
		}
	}
	open = false
	mp.draw(view)
	if mp.page.Overlay() {
		t.Fatal("closing MenuAt retained its overlay")
	}
	open = true
	mp.draw(view)
	show = false
	mp.draw(view)
	if mp.page.Overlay() {
		t.Fatal("removing the caller retained MenuAt")
	}
	for _, hit := range mp.Surface.Hits() {
		if hit.Role == gfx.RoleMenuItem {
			t.Fatal("an unmounted MenuAt retained its hits")
		}
	}
	mp.page.Close()
}

func TestMemoMenuAtKeyboardPointerAndDismissalParity(t *testing.T) {
	for _, check := range []bool{false, true} {
		for _, command := range []string{"Click", "Enter", "Escape", "Tab", "Outside"} {
			t.Run(map[bool]string{false: "Retained", true: "Check"}[check]+"/"+command, func(t *testing.T) {
				open, chosen := false, 0
				d := openPageWith(t, ui.PageConfig{MemoCheck: check, View: func() {
					if ui.Button("Launch").Clicked() {
						open = true
					}
					ui.Memo(func() {
						ui.MenuAt(&open, ui.Rect{X: 80, Y: 80, Width: 100, Height: 24}, func(menu *ui.MenuItems) {
							menu.Item("Unavailable").Disabled(true)
							if menu.Item("Rename").Clicked() {
								chosen++
							}
							menu.Item("Delete")
						})
					})
				}}, app.Config{})
				for range 3 {
					d.repaint()
				}
				d.click("Launch")
				if !open || !d.has("Rename") {
					t.Fatal("a retained MenuAt did not open")
				}
				d.key(gfx.KeyDown)
				if d.Focused() != "Rename" {
					t.Fatal("MenuAt did not skip its disabled row")
				}
				switch command {
				case "Click":
					d.click("Rename")
				case "Enter":
					d.key(gfx.KeyEnter)
				case "Escape":
					d.key(gfx.KeyEscape)
				case "Tab":
					d.key(gfx.KeyTab)
				case "Outside":
					if err := d.driver.Click(5, 400); err != nil {
						t.Fatal(err)
					}
				}
				want := 0
				if command == "Click" || command == "Enter" {
					want = 1
				}
				if open || chosen != want || d.has("Rename") {
					t.Fatalf("open=%v chosen=%d want=%d", open, chosen, want)
				}
			})
		}
	}
}

func TestMemoMenuAtSubmenusAndTypeaheadKeepTheirState(t *testing.T) {
	open, chosen := true, ""
	d := openPage(t, func() {
		ui.Memo(func() {
			ui.MenuAt(&open, ui.Rect{X: 40, Y: 40, Width: 100, Height: 24}, func(menu *ui.MenuItems) {
				menu.Item("Rename")
				menu.Sub("Move", func(child *ui.MenuItems) {
					child.Item("Production")
					if child.Item("Staging").Clicked() {
						chosen = "Staging"
					}
				})
				menu.Item("Delete")
			})
		})
	})
	for range 4 {
		d.repaint()
	}
	if _, err := d.driver.ShortcutChord(0, 'm'); err != nil {
		t.Fatal(err)
	}
	if d.Focused() != "Move" {
		t.Fatal("retained MenuAt lost label typeahead")
	}
	d.key(gfx.KeyRight)
	if d.Focused() != "Production" {
		t.Fatal("retained MenuAt did not focus its submenu")
	}
	d.key(gfx.KeyDown)
	d.key(gfx.KeyEnter)
	if open || chosen != "Staging" {
		t.Fatal("choosing a submenu item did not close the whole retained chain")
	}
	open = true
	d.repaint()
	if d.has("Production") {
		t.Fatal("reopening retained MenuAt kept its old submenu")
	}
	d.rest("Move", 150*time.Millisecond)
	if !d.has("Production") {
		t.Fatal("retained MenuAt lost delayed pointer submenu opening")
	}
	d.key(gfx.KeyEscape)
	if open || d.has("Production") {
		t.Fatal("Escape did not close the retained submenu chain")
	}
}

// The same page row, with the value covering what it shows, is not a difference.
func TestMemoCheckAcceptsMenuPageRowChangesTheValueCovers(t *testing.T) {
	open, label := true, "Before"
	view := func() {
		ui.MemoOn(label, func() {
			ui.MenuAt(&open, ui.Rect{X: 40, Y: 40}, func(menu *ui.MenuItems) {
				menu.ContentPage(48, func(_ ui.Rect) { ui.Text(label) })
			})
		})
	}
	mp := newMemoPageWith(ui.PageConfig{MemoCheck: true})
	defer func() {
		if message := recover(); message != nil {
			t.Fatalf("a Menu page row the value covers was reported: %v", message)
		}
	}()
	for _, next := range []string{"Before", "After", "After"} {
		label = next
		mp.draw(view)
	}
}

func TestOrdinaryMenuAtDoesNotCreateRetainedRoots(t *testing.T) {
	open := true
	view := func() {
		ui.MenuAt(&open, ui.Rect{X: 40, Y: 40}, func(menu *ui.MenuItems) { menu.Item("Rename") })
	}
	mp := newMemoPage()
	defer mp.page.Close()
	for range 4 {
		mp.draw(view)
	}
	if len(mp.page.GetMemos()) != 0 {
		t.Fatal("ordinary MenuAt created retained roots without Memo")
	}
}

func BenchmarkMemoMenuAt(b *testing.B) {
	for _, retained := range []bool{false, true} {
		b.Run(map[bool]string{false: "Declared", true: "Retained"}[retained], func(b *testing.B) {
			open := true
			body := func() {
				ui.MenuAt(&open, ui.Rect{X: 40, Y: 40}, func(menu *ui.MenuItems) {
					menu.Item("Rename")
					menu.Item("Delete")
				})
			}
			view := body
			if retained {
				view = func() { ui.Memo(func() { body() }) }
			}
			mp := newMemoPage()
			defer mp.page.Close()
			for range 4 {
				mp.draw(view)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				mp.draw(view)
			}
		})
	}
}
