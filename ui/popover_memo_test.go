package ui_test

import (
	"reflect"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestMemoPopoverOpensMovesAndUpdatesItsIndependentEditor(t *testing.T) {
	open, runs, bodyRuns := false, 0, 0
	top := float32(0)
	var field ui.Field
	field.SetText("Before")
	view := func() {
		ui.Slot().Height(top)
		ui.Memo(func() {
			runs++
			target := ui.Button("More")
			ui.Popover(target, &open, ui.PopoverSpec{Instant: true, Align: ui.Start, Title: "Edit"}, func() {
				bodyRuns++
				ui.TextField(&field, "Name", "")
			})
		})
	}
	mp := newMemoPage()
	defer mp.page.Close()
	for range 3 {
		mp.draw(view)
	}
	open = true
	for range 3 {
		mp.draw(view)
	}
	if runs != 4 {
		t.Fatalf("an open Popover's caller was not declared with it: runs %d", runs)
	}
	name := embeddedHitID(t, mp.Surface, "Name")
	top = 80
	mp.draw(view)
	for _, hit := range mp.Surface.Hits() {
		if hit.ID == name && hit.Bounds.Y <= top {
			t.Fatal("a retained Popover did not follow its anchor")
		}
	}
	field.SetText("After")
	mp.draw(view)
	found := false
	for _, text := range mp.Surface.Texts() {
		found = found || text.Value == "After"
	}
	if !found {
		t.Fatal("updating the detached editor did not update the Popover")
	}
	open = false
	mp.draw(view)
	if mp.page.Overlay() || mp.page.TextInput(app.TextInputContext{ID: name}) != nil {
		t.Fatal("closing Popover retained its panel or native editor")
	}
}

func TestMemoPopoverFocusAndDismissalParity(t *testing.T) {
	for _, check := range []bool{false, true} {
		t.Run(map[bool]string{false: "Retained", true: "Check"}[check], func(t *testing.T) {
			open, value := false, ""
			var initial gfx.ID
			d := openPageWith(t, ui.PageConfig{MemoCheck: check, View: func() {
				ui.MemoOn(initial, func() {
					target := ui.Button("More")
					if target.Clicked() {
						open = !open
					}
					ui.Popover(target, &open, ui.PopoverSpec{Instant: true, InitialFocusID: initial}, func() {
						entry := ui.TextField(&value, "Name", "")
						initial = entry.N().ID
						ui.Button("Other")
					})
				})
			}}, app.Config{})
			d.click("More")
			d.click("Name")
			d.typeText("typed")
			if value != "typed" {
				t.Fatal("the retained Popover lost native editor input")
			}
			d.key(gfx.KeyTab)
			if d.Focused() != "Other" {
				t.Fatal("the retained Popover lost body Tab order")
			}
			d.key(gfx.KeyEscape)
			if open || d.Focused() != "More" {
				t.Fatal("Escape did not dismiss Popover and return focus")
			}
			d.click("More")
			d.click("More")
			if open || d.has("Name") {
				t.Fatal("pressing the anchor did not close the retained Popover")
			}
		})
	}
}

func TestMemoPopoverPaintMatchesOrdinaryDeclaration(t *testing.T) {
	open, value := true, ""
	body := func() {
		target := ui.Button("More")
		ui.Popover(target, &open, ui.PopoverSpec{
			Instant: true, Align: ui.Start, Title: "Edit", Description: "Details", Width: 240,
		}, func() {
			ui.TextField(&value, "Name", "").Width(200)
			ui.Button("Save")
		})
	}
	fresh := newMemoPage()
	defer fresh.page.Close()
	fresh.draw(body)
	retained := newMemoPage()
	defer retained.page.Close()
	for range 3 {
		retained.draw(func() { ui.Memo(func() { body() }) })
	}
	got, want := retained.output(), fresh.output()
	// Memo introduces its own identity namespace, but not a different surface.
	for _, output := range []*painted{&got, &want} {
		for i := range output.Hits {
			output.Hits[i].ID, output.Hits[i].Scope = gfx.ID{}, gfx.ID{}
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal("the retained Popover changed its surface or body layout")
	}
}

func TestRetainedPopoverKeepsNestedMenuAboveItsPanel(t *testing.T) {
	open, menuOpen := true, true
	layer := uint16(40)
	runs := 0
	view := func() {
		ui.PopupLayer(layer)
		ui.Memo(func() {
			runs++
			target := ui.Button("More")
			ui.Popover(target, &open, ui.PopoverSpec{Instant: true, Title: "Panel"}, func() {
				menuTarget := ui.Button("Actions")
				ui.Menu(menuTarget, &menuOpen, func(menu *ui.MenuItems) { menu.Item("Rename") })
			})
		})
	}
	mp := newMemoPage()
	defer mp.page.Close()
	for _, next := range []uint16{40, 40, 80, 80} {
		layer = next
		mp.draw(view)
		var panel, menu uint16
		for _, text := range mp.Surface.Texts() {
			if text.Value == "Panel" {
				panel = text.Layer
			}
			if text.Value == "Rename" {
				menu = text.Layer
			}
		}
		if panel == 0 || menu <= panel {
			t.Fatal("retaining Popover opened its nested menu under the panel")
		}
	}
}

func TestOrdinaryPopoverDoesNotCreateRetainedRoots(t *testing.T) {
	open := true
	mp := newMemoPage()
	defer mp.page.Close()
	view := func() {
		target := ui.Button("More")
		ui.Popover(target, &open, ui.PopoverSpec{Instant: true}, func() { ui.Text("Content") })
	}
	for range 3 {
		mp.draw(view)
	}
	if len(mp.page.GetMemos()) != 0 {
		t.Fatal("an ordinary Popover created retained declarations without Memo")
	}
	if allocs := testing.AllocsPerRun(100, func() { mp.draw(view) }); allocs != 0 {
		t.Fatalf("a warm ordinary Popover allocated %v times", allocs)
	}
}

func BenchmarkMemoPopover(b *testing.B) {
	open := true
	view := func() {
		ui.Memo(func() {
			target := ui.Button("More")
			ui.Popover(target, &open, ui.PopoverSpec{Instant: true}, func() {
				ui.Text("Content")
				ui.Button("Save")
			})
		})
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
}
