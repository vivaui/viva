package codeeditor_test

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/codeeditor"
	"github.com/vivaui/viva/ui/desktop"
	"github.com/vivaui/viva/window"
)

func menuDriver(t testing.TB, doc *text.Editor, menu *codeeditor.Menu) *app.Driver {
	t.Helper()
	editor := codeeditor.New(doc)
	editor.Text = func(window.TextInputContext) *window.TextInput { return &window.TextInput{Editor: doc} }
	page := ui.NewPage(ui.PageConfig{View: func() {
		editor.Snapshot.ReadOnly = menu.ReadOnly
		box := codeeditor.View("Source", editor).Fill()
		menu.Declare(box, &editor.Code, doc)
	}})
	d, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 600, Height: 440}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	return d
}

func menuRow(t testing.TB, d *app.Driver, label string) gfx.Hit {
	t.Helper()
	for _, h := range d.Snapshot().Hits {
		if h.Role == gfx.RoleMenuItem && h.Label == label {
			return h
		}
	}
	t.Fatalf("missing menu item %s", label)
	return gfx.Hit{}
}

func TestCodeMenuCommands(t *testing.T) {
	const original = "α\nβ\nend"
	doc := text.NewEditor(original)
	doc.SetCode(text.CodeOptions{LineComment: "//", HardTabs: true})
	doc.SetSelection(text.Range{Start: 3, End: 0})
	d := menuDriver(t, doc, &codeeditor.Menu{})
	open := func() {
		t.Helper()
		if err := d.ClickButton(58, 10, gfx.PointerButtonSecondary); err != nil {
			t.Fatal(err)
		}
		if len(d.TextMenu()) != 0 {
			t.Fatal("native menu also opened")
		}
	}
	choose := func(label, want string) {
		t.Helper()
		h := menuRow(t, d, label)
		if h.Disabled {
			t.Fatalf("disabled %s", label)
		}
		if err := d.Click(h.Bounds.X+15, h.Bounds.Y+h.Bounds.Height/2); err != nil {
			t.Fatal(err)
		}
		if doc.String() != want {
			t.Fatalf("%s: got %q want %q", label, doc.String(), want)
		}
		if d.Snapshot().Focused.IsZero() || d.Snapshot().Editor == nil {
			t.Fatalf("lost focus after %s", label)
		}
	}
	open()
	if doc.Caret() != 0 || doc.Selection().End != 3 || !menuRow(t, d, "Undo").Disabled {
		t.Fatal("opening changed selection or history")
	}
	choose("Toggle Line Comment", "// α\n// β\nend")
	open()
	choose("Undo", original)
	open()
	choose("Redo", "// α\n// β\nend")
	open()
	choose("Toggle Line Comment", original)
	open()
	choose("Indent", "\tα\n\tβ\nend")
	open()
	choose("Outdent", original)
	open()
	choose("Copy", original)
	if d.Clipboard() != "α\nβ" {
		t.Fatalf("clipboard = %q", d.Clipboard())
	}
	open()
	choose("Cut", "\nend")
	open()
	choose("Paste", original)
	open()
	choose("Select All", original)
	if doc.Selection() != (text.Range{End: doc.RuneCount()}) {
		t.Fatal("Select All")
	}
}

func TestCodeMenuReadOnlyAndKeyboard(t *testing.T) {
	doc := text.NewEditor("abc\ndef")
	doc.SetSelection(text.Range{End: 1})
	menu := &codeeditor.Menu{ReadOnly: true}
	d := menuDriver(t, doc, menu)
	if err := d.ClickButton(120, 40, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	if doc.Selection().Start != doc.Selection().End || doc.Caret() < 4 {
		t.Fatal("secondary press outside selection did not move caret")
	}
	for _, label := range []string{"Cut", "Paste", "Indent", "Outdent", "Undo", "Redo", "Toggle Line Comment"} {
		if !menuRow(t, d, label).Disabled {
			t.Fatalf("%s enabled in read-only view", label)
		}
	}
	if err := d.Key(gfx.KeyEscape, 0); err != nil {
		t.Fatal(err)
	}
	menu.ReadOnly = false
	if err := d.Key(gfx.KeyF10, gfx.ModifierShift); err != nil {
		t.Fatal(err)
	}
	if !menuRow(t, d, "Toggle Line Comment").Disabled {
		t.Fatal("no comment token")
	}
	if err := d.Key(gfx.KeyDown, 0); err != nil {
		t.Fatal(err)
	}
	if d.Snapshot().Focused != menuRow(t, d, "Paste").ID {
		t.Fatal("Down did not skip disabled items")
	}
	d.SetClipboard("!")
	if err := d.Key(gfx.KeyEnter, 0); err != nil {
		t.Fatal(err)
	}
	if doc.String() != "abc\ndef!" {
		t.Fatalf("keyboard paste = %q", doc.String())
	}
}

func BenchmarkCodeMenuClosed(b *testing.B) {
	d := menuDriver(b, text.NewEditor(source), &codeeditor.Menu{})
	b.ReportAllocs()
	for b.Loop() {
		if err := d.Paint(); err != nil {
			b.Fatal(err)
		}
	}
}

func TestCodeMenuPreservesComposition(t *testing.T) {
	doc := text.NewEditor("abc")
	doc.SetCode(text.CodeOptions{LineComment: "#"})
	doc.SetMarkedText("拼", text.Range{End: 1})
	sel := doc.Selection()
	d := menuDriver(t, doc, &codeeditor.Menu{})
	if err := d.ClickButton(40, 12, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"Cut", "Copy", "Paste", "Select All", "Indent", "Outdent", "Toggle Line Comment"} {
		if !menuRow(t, d, label).Disabled {
			t.Fatalf("%s enabled during composition", label)
		}
	}
	if _, ok := doc.Composition(); !ok || doc.Selection() != sel {
		t.Fatal("secondary press disturbed marked text")
	}
}
