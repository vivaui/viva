package ui_test

import (
	"bytes"
	"image"
	"image/png"
	"path/filepath"
	"testing"

	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

func pastedPNG(t *testing.T) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := png.Encode(&out, image.NewNRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func (d *pageDriver) paste() {
	d.t.Helper()
	if handled, err := d.driver.Shortcut('v'); err != nil || !handled {
		d.t.Fatalf("paste: handled=%v err=%v", handled, err)
	}
}

// OnPaste sees every paste into a TextArea before the field does: a paste it
// takes leaves the field as it was and paints the page again, text it leaves
// pastes as usual, and a clipboard of no text is offered as nothing. A cut is
// not a paste.
func TestTextAreaOnPasteTakesOrLeavesThePaste(t *testing.T) {
	var notes ui.Field
	editor := text.NewEditor("")
	notes.Bind(editor)
	var offered []string
	attached := ""
	take := true
	d := openPage(t, func(c ui.C) {
		ui.Column(c).Pad(16).Gap(8).Children(func() {
			ui.TextArea(c, &notes, "Notes", "").Height(120).OnPaste(func(value string) bool {
				offered = append(offered, value)
				if take {
					attached = value
				}
				return take
			})
			if attached != "" {
				ui.Button(c, "Attached "+attached)
			}
		})
	})
	d.click("Notes")

	d.driver.SetClipboardFiles([]string{filepath.Join(t.TempDir(), "report.txt")})
	d.paste()
	if notes.Text() != "" || len(offered) != 1 || offered[0] != "report.txt" {
		t.Fatalf("a paste the handler took: text %q, offered %q", notes.Text(), offered)
	}
	if !d.has("Attached report.txt") {
		t.Fatal("the page did not paint again after the handler took the paste")
	}

	if err := d.driver.SetClipboardImage(pastedPNG(t)); err != nil {
		t.Fatal(err)
	}
	d.paste()
	if notes.Text() != "" || len(offered) != 2 || offered[1] != "" {
		t.Fatalf("a paste of a picture: text %q, offered %q", notes.Text(), offered)
	}

	take = false
	d.driver.SetClipboard("one\ntwo")
	d.paste()
	if notes.Text() != "one\ntwo" || len(offered) != 3 || offered[2] != "one\ntwo" {
		t.Fatalf("a paste the handler left: text %q, offered %q", notes.Text(), offered)
	}
	if !editor.CanUndo() {
		t.Fatal("the paste the handler left is not an edit the field can undo")
	}

	editor.SetSelection(text.Range{Start: 0, End: 3})
	d.repaint()
	if handled, err := d.driver.Shortcut('x'); err != nil || !handled {
		t.Fatalf("cut: handled=%v err=%v", handled, err)
	}
	if notes.Text() != "\ntwo" || len(offered) != 3 {
		t.Fatalf("a cut: text %q, offered %q", notes.Text(), offered)
	}
}

// A single-line field's handler sees the text the paste would insert, its lines
// folded into one, as the system hands a single-line field its paste.
func TestTextFieldOnPasteSeesTheTextTheFieldWouldTake(t *testing.T) {
	var name ui.Field
	offered := ""
	d := openPage(t, func(c ui.C) {
		ui.TextField(c, &name, "Name", "").OnPaste(func(value string) bool {
			offered = value
			return false
		})
	})
	d.click("Name")
	d.driver.SetClipboard("a\nb")
	d.paste()
	if offered != "a b" || name.Text() != "a b" {
		t.Fatalf("offered %q, field %q", offered, name.Text())
	}
}

// The edit menu's Paste is offered to the handler too.
func TestEditMenuPasteIsOfferedToOnPaste(t *testing.T) {
	var notes ui.Field
	var offered []string
	d := openCanvasMenus(t, func(c ui.C) {
		ui.TextArea(c, &notes, "Notes", "").Height(120).OnPaste(func(value string) bool {
			offered = append(offered, value)
			return true
		})
	})
	d.driver.SetClipboardFiles([]string{filepath.Join(t.TempDir(), "plan.md")})
	d.secondaryClick("Notes")
	d.click("Paste")
	if notes.Text() != "" || len(offered) != 1 || offered[0] != "plan.md" {
		t.Fatalf("the edit menu's Paste: text %q, offered %q", notes.Text(), offered)
	}
}

// OnPaste is for a TextField or a TextArea, with a handler.
func TestOnPasteNeedsATextFieldAndAHandler(t *testing.T) {
	for name, view := range map[string]func(ui.C){
		"container": func(c ui.C) { ui.Column(c).OnPaste(func(string) bool { return false }) },
		"no handler": func(c ui.C) {
			var field ui.Field
			ui.TextField(c, &field, "Name", "").OnPaste(nil)
		},
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("OnPaste did not panic")
				}
			}()
			openPage(t, view)
		})
	}
}
