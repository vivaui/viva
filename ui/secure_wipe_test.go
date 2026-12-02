package ui_test

import (
	"testing"

	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/window"
)

// editorOf is the editor the page gives the platform for the field labeled label.
func (d *pageDriver) editorOf(label string) *text.Editor {
	d.t.Helper()
	input := d.page.TextInput(window.TextInputContext{ID: d.hit(label).ID})
	if input == nil || input.Editor == nil {
		d.t.Fatalf("the page gives %q no editor", label)
	}
	return input.Editor
}

// A Secure field bound to a string leaves nothing of what was typed in its editor
// once it is gone: closing the dialog it is in wipes the editor, text and undo
// alike. A field that is not Secure keeps its editor's text as before.
func TestSecureFieldIsWipedWhenItGoes(t *testing.T) {
	const secret = "test-key-not-real"
	for _, secure := range []bool{true, false} {
		var m struct {
			open bool
			key  string
		}
		m.open = true
		d := openPage(t, func(c ui.C) {
			if !m.open {
				return
			}
			field := ui.TextField(c, &m.key, "Key", "")
			if secure {
				field.Secure()
			}
		})
		d.click("Key")
		d.typeText(secret)
		editor := d.editorOf("Key")
		if editor.String() != secret || m.key != secret {
			t.Fatalf("secure=%v: typed %q, the model holds %q", secure, editor.String(), m.key)
		}
		m.open = false
		d.repaint()
		d.repaint()
		left := editor.String()
		switch {
		case secure && (left != "" || editor.CanUndo() || editor.CanRedo()):
			t.Errorf("the closed secure field's editor holds %q, can undo %v, can redo %v", left, editor.CanUndo(), editor.CanRedo())
		case !secure && left != secret:
			t.Errorf("the closed plain field's editor holds %q, want its text kept", left)
		}
	}
}

// The program clearing the string of a Secure field, as a dialog that forgets the
// key does, clears the field too: no undo brings the secret back.
func TestSecureFieldClearedByTheProgramHasNoUndo(t *testing.T) {
	const secret = "test-key-not-real"
	var key string
	d := openPage(t, func(c ui.C) {
		ui.TextField(c, &key, "Key", "").Secure()
	})
	d.click("Key")
	d.typeText(secret)
	key = ""
	d.repaint()
	editor := d.editorOf("Key")
	if editor.String() != "" {
		t.Fatalf("the field holds %q after the program cleared it", editor.String())
	}
	if editor.Undo(); editor.String() != "" {
		t.Errorf("undo brought back %q", editor.String())
	}
	d.repaint()
	if key != "" {
		t.Errorf("the model holds %q after an undo of the cleared field", key)
	}
}
