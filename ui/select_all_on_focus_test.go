package ui_test

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

// A TextField declared with ui.SelectAllOnFocus marks the hit the runtime places
// the pointer and the keyboard from, so a press that enters it selects the whole
// value before the field is painted. A field declared without the option keeps
// the ordinary caret, and the press after the entry places the caret again.
func TestPageTextFieldSelectAllOnFocus(t *testing.T) {
	var path, plain ui.Field
	path.SetText("/var/log/app.log")
	plain.SetText("127.0.0.1")
	d := openPage(t, func() {
		ui.Column().Pad(16).Gap(8).Children(func() {
			ui.TextField(&path, "Path", "", ui.WithID(gfx.Item(1)), ui.SelectAllOnFocus())
			ui.TextField(&plain, "Plain", "", ui.WithID(gfx.Item(2)))
		})
	})
	if hit := d.hit("Path"); !hit.SelectAllOnFocus {
		t.Fatalf("the path hit = %+v, want SelectAllOnFocus", hit)
	}
	if hit := d.hit("Plain"); hit.SelectAllOnFocus {
		t.Fatalf("an ordinary field's hit = %+v, want no SelectAllOnFocus", hit)
	}

	pathEditor, plainEditor := path.GetEditor(), plain.GetEditor()
	whole := text.Range{Start: 0, End: pathEditor.RuneCount()}
	d.click("Path")
	if got := pathEditor.Selection(); got != whole {
		t.Fatalf("the press that entered the path field selected %+v, want the whole value %+v", got, whole)
	}

	// The press in the field that already has the keyboard places the caret, as
	// it does in an ordinary field.
	d.click("Path")
	if got := pathEditor.Selection(); got == whole || got.Start != got.End {
		t.Fatalf("a press in the focused path field selected %+v, want the caret it placed", got)
	}

	d.click("Plain")
	if got := plainEditor.Selection(); got.Start != got.End || got == (text.Range{}) {
		t.Fatalf("an ordinary field's press selected %+v, want the caret it placed", got)
	}

	// Tab moves the keyboard out and back: the field that takes it again
	// selects its whole value again, with no press at all.
	d.key(gfx.KeyTab)
	d.key(gfx.KeyTab)
	if got := pathEditor.Selection(); got != whole {
		t.Fatalf("the field the keyboard entered again selected %+v, want the whole value %+v", got, whole)
	}
}
