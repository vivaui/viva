package ui_test

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestMemoModalChangesOpenStateWithoutDeclaringItsParent(t *testing.T) {
	open, show := false, true
	parentRuns, bodyRuns := 0, 0
	value := ""
	view := func() {
		if show {
			ui.Memo(func() {
				parentRuns++
				ui.Text("Page")
				ui.Modal(&open, "Edit", ui.ModalSpec{}, func() {
					bodyRuns++
					ui.TextField(&value, "Name", "")
				}, func() {
					ui.Button("Cancel")
					ui.Button("Save")
				})
			})
		}
	}
	mp := newMemoPage()
	for range 3 {
		mp.draw(view)
	}
	open = true
	for range 4 {
		mp.draw(view)
	}
	name := embeddedHitID(t, mp.Surface, "Name")
	var cancel, save gfx.Rect
	for _, hit := range mp.Surface.Hits() {
		switch hit.Label {
		case "Cancel":
			cancel = hit.Bounds
		case "Save":
			save = hit.Bounds
		}
	}
	if cancel.Width <= 0 || save.Width <= 0 || cancel.Y != save.Y || save.X <= cancel.X {
		t.Fatal("retaining a modal lost its horizontal footer layout")
	}
	open = false
	mp.draw(view)
	for _, hit := range mp.Surface.Hits() {
		if hit.ID == name {
			t.Fatal("a closed retained modal kept its text field hit")
		}
	}
	if result := mp.page.Key(gfx.KeyEvent{Target: name, Text: "x"}); result.Handled {
		t.Fatal("a closed retained modal still handled its old editor")
	}
	open = true
	mp.draw(view)
	if bodyRuns < 2 {
		t.Fatal("reopening a modal did not declare its contents again")
	}
	show = false
	mp.draw(view)
	mp.page.Close()
}

func TestMemoModalFocusTrapAndReturnParity(t *testing.T) {
	for _, check := range []bool{false, true} {
		t.Run(map[bool]string{false: "Retained", true: "Check"}[check], func(t *testing.T) {
			open := false
			value := ""
			d := openPageWith(t, ui.PageConfig{MemoCheck: check, View: func() {
				ui.Memo(func() {
					if ui.Button("Launch").Clicked() {
						open = true
					}
					ui.Modal(&open, "Edit", ui.ModalSpec{}, func() {
						ui.TextField(&value, "Name", "")
					}, func() {
						if ui.Button("Cancel").Clicked() {
							open = false
						}
						ui.Button("Save")
					})
				})
			}}, app.Config{})
			for range 3 {
				d.repaint()
			}
			d.click("Launch")
			if !open || d.Focused() != "Name" {
				t.Fatal("a retained modal did not focus its first body control")
			}
			d.typeText("name")
			if value != "name" {
				t.Fatal("a retained modal lost native text input")
			}
			for range 8 {
				d.key(gfx.KeyTab)
				if d.Focused() == "Launch" || d.Focused() == "" {
					t.Fatal("Tab escaped the retained modal's focus trap")
				}
			}
			d.key(gfx.KeyEscape)
			if open || d.Focused() != "Launch" {
				t.Fatal("Escape did not close the retained modal and return focus")
			}
			d.click("Launch")
			d.click("Cancel")
			if open || d.Focused() != "Launch" {
				t.Fatal("a retained footer command did not close and return focus")
			}
		})
	}
}

func TestOrdinaryModalDoesNotAllocateRetainedDeclarationRoots(t *testing.T) {
	open := true
	mp := newMemoPage()
	view := func() {
		ui.Modal(&open, "Plain", ui.ModalSpec{}, func() { ui.Text("Body") }, nil)
	}
	for range 3 {
		mp.draw(view)
	}
	if len(mp.page.GetMemos()) != 0 {
		t.Fatal("an ordinary modal created retained declarations without Memo")
	}
	if allocs := testing.AllocsPerRun(100, func() { mp.draw(view) }); allocs != 0 {
		t.Fatalf("a warm ordinary modal allocated %v times", allocs)
	}
	mp.page.Close()
}
