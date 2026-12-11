package ui_test

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// comboInputID is the ID of the search input of the Combobox named Label: the
// trigger and the input carry the same label, and the input is the one with the
// combobox role.
func comboInputID(t *testing.T, Surface *gfx.Canvas, Label string) gfx.ID {
	t.Helper()
	for _, hit := range Surface.Hits() {
		if hit.Label == Label && hit.Role == gfx.RoleCombobox && !hit.IsLabel {
			return hit.ID
		}
	}
	t.Fatalf("no combobox input labeled %q", Label)
	return gfx.ID{}
}

func TestMemoComboboxRetainsNativeQueryAndModelUpdates(t *testing.T) {
	value, runs := "", 0
	view := func() {
		ui.Memo(func() {
			runs++
			ui.Combobox(&value, []string{"Berlin", "London", "Tokyo"}, nil, "City").Width(240)
		})
	}
	mp := newMemoPage()
	defer mp.page.Close()
	for range 4 {
		mp.draw(view)
	}
	id := comboInputID(t, mp.Surface, "City")
	input := mp.page.TextInput(app.TextInputContext{ID: id})
	if runs != 1 || input == nil || input.Editor == nil {
		t.Fatal("a retained closed Combobox lost its native editor or redeclared")
	}
	input.Editor.Insert("ber")
	mp.draw(view)
	if runs != 2 {
		t.Fatal("typing in the native query did not invalidate its declaration")
	}
	mp.page.Key(gfx.KeyEvent{Target: id, Key: gfx.KeyDown})
	mp.draw(view)
	mp.page.Key(gfx.KeyEvent{Target: id, Key: gfx.KeyEnter})
	mp.draw(view)
	if value != "Berlin" {
		t.Fatal("a retained Combobox lost keyboard filtering and selection")
	}
	value = "Tokyo"
	mp.draw(view)
	for _, hit := range mp.Surface.Hits() {
		if hit.ID == id && hit.Role == gfx.RoleCombobox && hit.Value != "Tokyo" {
			t.Fatal("a programmatic model update replayed the old Combobox value")
		}
	}
}

func TestMemoComboboxDoesNotHideModelWritesAfterDeclaration(t *testing.T) {
	value, runs, write := "alpha", 0, false
	view := func() {
		ui.Memo(func() {
			runs++
			ui.Combobox(&value, []string{"alpha", "beta"}, nil, "Choice")
			if write {
				value, write = "beta", false
			}
		})
	}
	mp := newMemoPage()
	defer mp.page.Close()
	mp.draw(view)
	write = true
	// A native query change reruns the owner before it writes the model.
	id := comboInputID(t, mp.Surface, "Choice")
	input := mp.page.TextInput(app.TextInputContext{ID: id})
	input.Editor.Insert("a")
	mp.draw(view)
	before := runs
	mp.draw(view)
	if value != "beta" || runs != before+1 {
		t.Fatal("capturing options after the view hid a late model write")
	}
}

func TestMemoComboboxFilteringCreationAndCompositionParity(t *testing.T) {
	for _, check := range []bool{false, true} {
		t.Run(map[bool]string{false: "Retained", true: "Check"}[check], func(t *testing.T) {
			m := &groupModel{groups: []string{"prod", "staging"}}
			d := openPageWith(t, ui.PageConfig{MemoCheck: check, View: func() {
				ui.Memo(func() { m.page() })
			}}, app.Config{})
			for range 3 {
				d.repaint()
			}
			d.click("Group")
			d.typeText("dev")
			d.key(gfx.KeyEnter)
			d.repaint()
			if len(m.created) != 1 || m.created[0] != "dev" || m.group != "dev" {
				t.Fatal("a retained Combobox lost or repeated a created choice")
			}
			d.click("Group")
			if err := d.driver.Compose("ni"); err != nil {
				t.Fatal(err)
			}
			d.key(gfx.KeyEnter)
			if len(m.created) != 1 {
				t.Fatal("composition Enter created a choice")
			}
			d.key(gfx.KeyEscape)
			d.click("Clear Group")
			if m.group != "" {
				t.Fatal("a retained clear command did not clear the model")
			}
		})
	}
}

// The open list is declared on its own: its caller is declared once, and the
// list's focus trap and Escape registration are there on every paint.
func TestMemoComboboxOpenListIsDeclaredWithoutItsCaller(t *testing.T) {
	value, runs := "", 0
	var state *ui.ComboState
	view := func() {
		ui.Memo(func() {
			runs++
			state = ui.Combobox(&value, []string{"alpha", "beta"}, nil, "Choice").
				InitiallyOpen(true).ComboState()
		})
	}
	mp := newMemoPage()
	defer mp.page.Close()
	for range 4 {
		mp.draw(view)
		if !mp.page.Overlay() || mp.Surface.TrappedFocusScope().IsZero() || mp.Surface.EscapeTarget().IsZero() {
			t.Fatal("an open Combobox lost its popup focus or Escape registration")
		}
	}
	if runs != 1 || state == nil {
		t.Fatalf("an open list declared its caller again: %d runs", runs)
	}
	options := 0
	for _, hit := range mp.Surface.Hits() {
		if hit.Role == gfx.RoleOption && !hit.IsLabel {
			options++
		}
	}
	if options != 2 {
		t.Fatalf("an open list kept by its caller shows %d rows", options)
	}
}

// A caller that is kept has no field of its own in the paint: the list hangs
// under the field as the caller last painted it, at the field's own size, not
// under the part that kept the caller's place.
func TestMemoComboboxOpenListIsPlacedFromTheField(t *testing.T) {
	value, runs := "", 0
	view := func() {
		ui.Memo(func() {
			runs++
			ui.Column().Pad(24).Items(ui.Start).Children(func() {
				ui.Combobox(&value, []string{"alpha", "beta"}, nil, "Choice").Width(240).InitiallyOpen(true)
			})
		})
	}
	mp := newMemoPage()
	defer mp.page.Close()
	mp.draw(view)
	mp.draw(view)
	if runs != 1 {
		t.Fatalf("an open list declared its caller again: %d runs", runs)
	}
	var field, list gfx.Hit
	rows := 0
	for _, hit := range mp.Surface.Hits() {
		switch {
		case hit.Label == "Choice" && hit.Role == gfx.RoleButton && !hit.Backdrop && !hit.IsLabel:
			field = hit
		case hit.Role == gfx.RoleListBox:
			list = hit
		case hit.Role == gfx.RoleOption && !hit.IsLabel:
			rows++
		}
	}
	if field.ID.IsZero() || list.Bounds.Width <= 0 || rows != 2 {
		t.Fatalf("the kept caller shows its field %v, its list %v and %d rows", !field.ID.IsZero(), list.Bounds.Width > 0, rows)
	}
	bottom := field.Bounds.Y + field.Bounds.Height
	if list.Bounds.Width != field.Bounds.Width || list.Bounds.Y < bottom || list.Bounds.Y > bottom+16 {
		t.Fatalf("the list at %v does not hang under the field %v", list.Bounds, field.Bounds)
	}
}

func TestMemoComboboxUnmountRemovesItsEditorAndKeepsChoice(t *testing.T) {
	show, value := true, "beta"
	view := func() {
		if show {
			ui.Memo(func() {
				ui.Combobox(&value, []string{"alpha", "beta"}, nil, "Choice")
			})
		}
	}
	mp := newMemoPage()
	for range 3 {
		mp.draw(view)
	}
	id := comboInputID(t, mp.Surface, "Choice")
	show = false
	mp.draw(view)
	if value != "beta" || mp.page.TextInput(app.TextInputContext{ID: id}) != nil ||
		mp.page.Key(gfx.KeyEvent{Target: id, Key: gfx.KeyDown}).Handled {
		t.Fatal("unmounting a Combobox kept its native input or erased its model choice")
	}
	show = true
	mp.draw(view)
	mp.page.Close()
	if mp.page.TextInput(app.TextInputContext{ID: comboInputID(t, mp.Surface, "Choice")}) != nil {
		t.Fatal("closing the page kept a Combobox's editor")
	}
}

func TestMemoComboboxKeepsPlainKeysInItsEditor(t *testing.T) {
	m := &comboModel{}
	d := openPage(t, func() {
		ui.Memo(func() { m.page() })
	})
	for range 3 {
		d.repaint()
	}
	d.click("Time zone")
	d.key(gfx.KeyEscape)
	d.key(gfx.KeyF2)
	if m.saves != 0 {
		t.Fatal("a retained Combobox leaked an editor key to the page shortcut")
	}
}

func BenchmarkMemoClosedCombobox(b *testing.B) {
	value := "beta"
	view := func() {
		ui.Memo(func() {
			ui.Combobox(&value, []string{"alpha", "beta", "gamma"}, nil, "Choice")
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
