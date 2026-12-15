package ui_test

import (
	"testing"

	"github.com/vivaui/viva/ui"
)

// A TextField bound to a string writes what is typed into it, shows what the
// program puts in it, and reports the user's edit, not the program's, as Changed.
func TestTextFieldBindsAString(t *testing.T) {
	name, changes := "Ada", 0
	d := openPage(t, func() {
		ui.Column().Pad(16).Gap(8).Children(func() {
			if ui.TextField(&name, "Name", "").Width(240).Changed() {
				changes++
			}
		})
	})
	if d.hit("Name").Value != "Ada" {
		t.Fatalf("the field shows %q, not the string", d.hit("Name").Value)
	}
	d.click("Name")
	d.typeText("!")
	if name != "Ada!" || changes != 1 {
		t.Fatalf("name %q, changes %d", name, changes)
	}
	name = "Grace"
	d.repaint()
	if d.hit("Name").Value != "Grace" || changes != 1 {
		t.Fatalf("the program's value: shown %q, changes %d", d.hit("Name").Value, changes)
	}
	d.typeText("?") // the caret went to the end of the program's text
	if name != "Grace?" {
		t.Fatalf("typed after the program's change: %q", name)
	}
}

// A field that ignores preedit until composition ends still hears about the
// commit when the committed text matches the last preedit: Changed must report
// the committed text on the first paint after the input method ends composition.
func TestTextFieldChangedReportsCompositionCommitOfSameText(t *testing.T) {
	for _, test := range []struct {
		name   string
		commit func(*pageDriver) error
	}{
		{"unmark", func(d *pageDriver) error { return d.driver.Compose("") }},
		{"insert", func(d *pageDriver) error { return d.driver.Type("HOME") }},
	} {
		t.Run(test.name, func(t *testing.T) {
			var field ui.Field
			var changes []string
			d := openPage(t, func() {
				ui.Column().Pad(16).Children(func() {
					if ui.TextField(&field, "Name", "").Width(240).Changed() {
						changes = append(changes, field.Text())
					}
				})
			})
			field.SetText("唤醒电脑")
			d.repaint()
			d.click("Name")
			field.Select(4, 4)
			if err := d.driver.Compose("HOME"); err != nil {
				t.Fatal(err)
			}
			if len(changes) != 1 || changes[0] != "唤醒电脑HOME" {
				t.Fatalf("preedit changes = %q, want the visible preedit reported", changes)
			}
			if err := test.commit(d); err != nil {
				t.Fatal(err)
			}
			if len(changes) != 2 || changes[1] != "唤醒电脑HOME" {
				t.Fatalf("commit changes = %q, want the unchanged preedit reported as committed", changes)
			}
			d.repaint()
			if len(changes) != 2 {
				t.Fatalf("a repaint reported the commit again: %q", changes)
			}
		})
	}
}

// A field bound to a string keeps its editor while a Memo copies it.
func TestTextFieldStringInAMemoKeepsItsEditor(t *testing.T) {
	name, version := "", uint64(1)
	d := openPage(t, func() {
		ui.Column().Pad(16).Gap(8).Children(func() {
			ui.Button("Other")
			ui.MemoOn(version, func() { ui.TextField(&name, "Name", "").Width(240) })
		})
	})
	d.click("Name")
	d.typeText("ab")
	d.click("Other") // the field is no longer focused: the Memo copies it
	d.repaint()
	d.repaint()
	d.click("Name")
	d.typeText("c")
	if name != "abc" {
		t.Fatalf("the copied field lost its editor: %q", name)
	}
}

// Secure masks a field bound to a string as Field.Secure does.
func TestTextFieldSecure(t *testing.T) {
	password := "hunter2"
	d := openPage(t, func() {
		ui.TextField(&password, "Password", "").Width(240).Secure()
	})
	hit := d.hit("Password")
	if !hit.Secure || hit.Value != "" {
		t.Fatalf("secure=%v value=%q", hit.Secure, hit.Value)
	}
}

func BenchmarkTextFieldString(b *testing.B) {
	name := "Ada Lovelace"
	page, canvas := ui.NewPage(ui.PageConfig{Theme: &pageTheme}), benchCanvas()
	view := func() {
		ui.Column().Pad(16).Children(func() { ui.TextField(&name, "Name", "").Width(240) })
	}
	b.ReportAllocs()
	for b.Loop() {
		drawPage(page, canvas, view)
	}
}
