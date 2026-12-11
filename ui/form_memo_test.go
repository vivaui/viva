package ui_test

import (
	"reflect"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

func TestMemoFormRetainsLabelAndObservesValidation(t *testing.T) {
	var state ui.FormFieldState
	email, runs := "", 0
	part := func() {
		runs++
		ui.FormField(&state, "Work email").Width(240).Children(func() {
			ui.TextField(&email, "Email", "").FillWidth()
		})
	}
	view := func() { ui.Memo(part) }
	mp := newMemoPage()
	mp.draw(view)
	want := mp.output()
	for range 4 {
		mp.draw(view)
		if !reflect.DeepEqual(mp.output(), want) {
			t.Fatal("a retained form changed its layout or label forwarding")
		}
	}
	if runs != 1 {
		t.Fatal("an unchanged form redeclared")
	}
	state.Error, state.Invalid = "Invalid address", true
	mp.draw(view)
	if runs != 2 {
		t.Fatal("a form's validation change did not invalidate its cached scope")
	}
	cached := mp.output()
	fresh := newMemoPage()
	fresh.draw(view)
	if !reflect.DeepEqual(cached, fresh.output()) {
		t.Fatal("a changed form differed from a fresh declaration")
	}
	mp.draw(view)
	if allocs := testing.AllocsPerRun(100, func() { mp.draw(view) }); allocs != 0 {
		t.Fatalf("retaining a form allocated %v times", allocs)
	}
	mp.page.Close()
}

func TestMemoFormTitleStillFocusesAndEditsItsControl(t *testing.T) {
	for _, check := range []bool{false, true} {
		t.Run(map[bool]string{false: "Retained", true: "Check"}[check], func(t *testing.T) {
			var state ui.FormFieldState
			email := ""
			d := openPageWith(t, ui.PageConfig{MemoCheck: check, View: func() {
				ui.Memo(func() {
					ui.FormField(&state, "Work email").Width(240).Children(func() {
						ui.TextField(&email, "Email", "").FillWidth()
					})
				})
			}}, app.Config{})
			for range 3 {
				d.repaint()
			}
			var title ui.Rect
			for _, hit := range d.driver.Snapshot().Hits {
				if hit.IsLabel && hit.Label == "Work email" {
					title = hit.Bounds
				}
			}
			if title.Width <= 0 {
				t.Fatal("a cached form title lost its label semantics")
			}
			if err := d.driver.Click(title.X+2, title.Y+title.Height/2); err != nil {
				t.Fatal(err)
			}
			d.typeText("a@b.c")
			if d.Focused() != "Email" || email != "a@b.c" {
				t.Fatal("a retained form's title no longer focused its editable control")
			}
		})
	}
}
