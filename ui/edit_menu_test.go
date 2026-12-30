package ui_test

import (
	"errors"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

func (d *pageDriver) secondaryClick(Label string) {
	d.t.Helper()
	x, y := center(d.hit(Label).Bounds)
	if err := d.driver.Press(x, y, gfx.PointerButtonSecondary); err != nil {
		d.t.Fatal(err)
	}
	if err := d.driver.Release(x, y, gfx.PointerButtonSecondary); err != nil {
		d.t.Fatal(err)
	}
}

// menuItem finds a row of the open menu by its name.
func (d *pageDriver) menuItem(Label string) (gfx.Hit, bool) {
	for _, hit := range d.driver.Snapshot().Hits {
		if hit.Role == gfx.RoleMenuItem && hit.Label == Label {
			return hit, true
		}
	}
	return gfx.Hit{}, false
}

// openCanvasMenus is openPage for a page that keeps its text menus its own, drawn
// in the window: the platform's is shown otherwise.
func openCanvasMenus(t *testing.T, View func()) *pageDriver {
	t.Helper()
	return openPageWith(t, ui.PageConfig{View: View, CanvasMenus: true}, app.Config{})
}

// A TextField opens the standard edit menu on a secondary press: it takes the
// keyboard, Copy and Cut act on the selection, Paste folds the clipboard into one
// line at the caret, and Select All selects the value.
func TestTextFieldEditMenu(t *testing.T) {
	var name, other ui.Field
	editor := text.NewEditor("hello world")
	name.Bind(editor)
	d := openCanvasMenus(t, func() {
		ui.Column().Pad(16).Gap(8).Children(func() {
			ui.TextField(&name, "Name", "")
			ui.TextField(&other, "Other", "")
		})
	})
	d.click("Other")
	d.secondaryClick("Name")
	for _, label := range []string{"Cut", "Copy", "Paste", "Select All"} {
		if _, ok := d.menuItem(label); !ok {
			t.Fatalf("the edit menu has no %s", label)
		}
	}
	if hit, _ := d.menuItem("Copy"); !hit.Disabled {
		t.Fatal("Copy is enabled with nothing selected")
	}
	d.click("Select All")
	if sel := editor.Selection(); sel != (text.Range{Start: 0, End: 11}) {
		t.Fatalf("selection after Select All = %v", sel)
	}
	if got := d.Focused(); got != "Name" {
		t.Fatalf("focus after the menu closed = %q, want the field", got)
	}

	d.secondaryClick("Name")
	d.click("Copy")
	if got := d.driver.Clipboard(); got != "hello world" {
		t.Fatalf("clipboard after Copy = %q", got)
	}
	d.secondaryClick("Name")
	d.click("Cut")
	if name.Text() != "" || d.driver.Clipboard() != "hello world" {
		t.Fatalf("after Cut: text %q, clipboard %q", name.Text(), d.driver.Clipboard())
	}

	d.driver.SetClipboard("a\r\nb\tc")
	d.secondaryClick("Name")
	d.click("Paste")
	if got := name.Text(); got != "a b c" {
		t.Fatalf("Paste into a single line = %q", got)
	}
	if !editor.CanUndo() {
		t.Fatal("Paste is not an edit the field can undo")
	}
}

// A TextArea keeps the lines it pastes.
func TestTextAreaEditMenuKeepsLines(t *testing.T) {
	var notes ui.Field
	d := openCanvasMenus(t, func() {
		ui.TextArea(&notes, "Notes", "").Height(120)
	})
	d.driver.SetClipboard("one\ntwo")
	d.secondaryClick("Notes")
	d.click("Paste")
	if got := notes.Text(); got != "one\ntwo" {
		t.Fatalf("Paste into a text area = %q", got)
	}
}

// A secret field offers no way out for its text, and a read-only one none in.
func TestEditMenuHonoursSecretAndReadOnly(t *testing.T) {
	var password, token ui.Field
	password.Secure = true
	password.SetText("hunter2")
	token.SetText("abc")
	d := openCanvasMenus(t, func() {
		ui.Column().Pad(16).Gap(8).Children(func() {
			ui.TextField(&password, "Password", "")
			ui.TextField(&token, "Token", "").ReadOnly(true)
		})
	})
	d.secondaryClick("Password")
	for _, label := range []string{"Cut", "Copy"} {
		if _, ok := d.menuItem(label); ok {
			t.Fatalf("a secret field offers %s", label)
		}
	}
	if _, ok := d.menuItem("Paste"); !ok {
		t.Fatal("a secret field cannot be pasted into")
	}
	d.key(gfx.KeyEscape)

	d.driver.SetClipboard("zzz")
	d.secondaryClick("Token")
	for _, label := range []string{"Cut", "Paste"} {
		if hit, ok := d.menuItem(label); !ok || !hit.Disabled {
			t.Fatalf("%s of a read-only field = %+v, %v; want disabled", label, hit, ok)
		}
	}
	if hit, _ := d.menuItem("Select All"); hit.Disabled {
		t.Fatal("Select All of a read-only field is disabled")
	}
	d.click("Paste")
	if token.Text() != "abc" {
		t.Fatalf("a read-only field took a paste: %q", token.Text())
	}
}

// A page names the words in its own language, and a field with a menu of its
// own opts out.
func TestEditMenuLabelsAndOptOut(t *testing.T) {
	var plain, own ui.Field
	d := openPageWith(t, ui.PageConfig{
		EditMenu: &ui.EditMenuLabels{Paste: "粘贴"}, CanvasMenus: true,
		View: func() {
			ui.Column().Pad(16).Gap(8).Children(func() {
				ui.TextField(&plain, "Plain", "")
				box := ui.TextField(&own, "Own", "", ui.WithoutEditMenu())
				ui.ContextMenu(box, func(menu *ui.MenuItems) { menu.Item("Mine") })
			})
		},
	}, app.Config{})
	d.secondaryClick("Plain")
	if _, ok := d.menuItem("粘贴"); !ok {
		t.Fatal("the page's Paste label is not used")
	}
	if _, ok := d.menuItem("Cut"); !ok {
		t.Fatal("a label the page leaves empty is not English")
	}
	d.key(gfx.KeyEscape)
	d.secondaryClick("Own")
	if _, ok := d.menuItem("Mine"); !ok {
		t.Fatal("the field's own menu is not shown")
	}
	if _, ok := d.menuItem("Cut"); ok {
		t.Fatal("an opted-out field has the edit menu")
	}
}

// A field in a Dialog has its menu over the dialog, where it can be reached.
func TestEditMenuOverADialog(t *testing.T) {
	var name ui.Field
	d := openCanvasMenus(t, func() {
		dialog := ui.Dialog(ui.DialogSpec{Title: "Host", Scope: gfx.Item(900), DismissID: gfx.Item(901), CloseID: gfx.Item(902)})
		dialog.Body(func() { ui.TextField(&name, "Name", "") })
	})
	d.driver.SetClipboard("db1")
	d.secondaryClick("Name")
	d.click("Paste")
	if name.Text() != "db1" {
		t.Fatalf("Paste in a dialog's field = %q", name.Text())
	}
	if d.Focused() != "Name" {
		t.Fatalf("the keyboard is on %q after the menu closed", d.Focused())
	}
}

// denseFields is a form of forty text fields, with or without the edit menu.
type denseFields struct {
	fields [40]ui.Field
	plain  bool
}

func (m *denseFields) page() {
	ui.Column().Fill().Pad(12).Gap(6).Children(func() {
		for i := range m.fields {
			if m.plain {
				ui.TextField(&m.fields[i], "Field", "", ui.WithID(gfx.Item(100+i)), ui.WithoutEditMenu())
			} else {
				ui.TextField(&m.fields[i], "Field", "", ui.WithID(gfx.Item(100+i)))
			}
		}
	})
}

func BenchmarkPageTextFieldsEditMenu(b *testing.B) {
	for _, plain := range []bool{false, true} {
		name := "menu"
		if plain {
			name = "none"
		}
		b.Run(name, func(b *testing.B) {
			m := &denseFields{plain: plain}
			page, canvas := ui.NewPage(ui.PageConfig{Theme: &pageTheme}), benchCanvas()
			b.ReportAllocs()
			for b.Loop() {
				drawPage(page, canvas, m.page)
			}
		})
	}
}

// The keyboard goes to the field the menu was opened on, also in a Dialog that
// had it on another control.
func TestEditMenuTakesTheKeyboardInADialog(t *testing.T) {
	var name ui.Field
	name.SetText("abc")
	d := openCanvasMenus(t, func() {
		dialog := ui.Dialog(ui.DialogSpec{Title: "Host", Scope: gfx.Item(900), DismissID: gfx.Item(901), CloseID: gfx.Item(902)})
		dialog.Body(func() {
			ui.Button("First")
			ui.TextField(&name, "Name", "")
		})
	})
	if d.Focused() == "Name" {
		t.Skip("the dialog starts on the field")
	}
	d.secondaryClick("Name")
	d.click("Select All")
	if d.Focused() != "Name" {
		t.Fatalf("the keyboard is on %q after the menu closed, want the field", d.Focused())
	}
}

// By default a text field's menu is the system's, not the page's: the window is
// asked for it with the page's words, a field with a ContextMenu of its own keeps
// that menu, and the choice acts on the field.
func TestTextFieldMenuIsTheSystemsByDefault(t *testing.T) {
	var name, own ui.Field
	words := &ui.EditMenuLabels{Paste: "粘贴"}
	d := openPageWith(t, ui.PageConfig{EditMenu: words, View: func() {
		ui.Column().Pad(16).Gap(8).Children(func() {
			ui.TextField(&name, "Name", "")
			box := ui.TextField(&own, "Own", "", ui.WithoutEditMenu())
			ui.ContextMenu(box, func(menu *ui.MenuItems) { menu.Item("Mine") })
		})
	}}, app.Config{})
	d.secondaryClick("Name")
	items := d.driver.TextMenu()
	if len(items) == 0 {
		t.Fatal("a secondary press opened no system menu")
	}
	for _, item := range items {
		if item.Command == app.TextMenuPaste && item.Title != "粘贴" {
			t.Fatalf("Paste is %q, want the page's words", item.Title)
		}
	}
	if d.has("Cut") {
		t.Fatal("the page drew a menu of its own beside the system's")
	}
	words.Paste = "貼上"
	d.driver.DismissTextMenu()
	d.secondaryClick("Name")
	for _, item := range d.driver.TextMenu() {
		if item.Command == app.TextMenuPaste && item.Title != "貼上" {
			t.Fatalf("Paste is %q after the page changed its words", item.Title)
		}
	}
	d.driver.SetClipboard("db1")
	if err := d.driver.ChooseTextMenu(app.TextMenuPaste); err != nil {
		t.Fatal(err)
	}
	if name.Text() != "db1" || d.Focused() != "Name" {
		t.Fatalf("after Paste: text %q, keyboard on %q", name.Text(), d.Focused())
	}
	d.secondaryClick("Own")
	if d.driver.TextMenu() != nil || !d.has("Mine") {
		t.Fatalf("a field with its own menu: system menu %v, own menu shown %v", d.driver.TextMenu() != nil, d.has("Mine"))
	}
}

// A read-only field has no editor for the system's menu to act on, so it keeps
// the page's, with the copy it still offers.
func TestReadOnlyFieldKeepsThePagesMenuBesideTheSystems(t *testing.T) {
	var token ui.Field
	token.SetText("abc")
	d := openPage(t, func() { ui.TextField(&token, "Token", "").ReadOnly(true) })
	d.secondaryClick("Token")
	if d.driver.TextMenu() != nil {
		t.Fatal("the system's menu opened for a field it has no editor for")
	}
	if _, ok := d.menuItem("Copy"); !ok {
		t.Fatal("a read-only field has no menu to copy from")
	}
}

type deferredMenuClipboard struct {
	testClipboard
	read  func(string, error)
	write func(error)
	value string
}

func (c *deferredMenuClipboard) ClipboardText() (string, error) {
	return "", errors.New("unexpected synchronous read")
}

func (c *deferredMenuClipboard) SetClipboardText(string) error {
	return errors.New("unexpected synchronous write")
}

func (c *deferredMenuClipboard) ClipboardTextAsync(done func(string, error)) error {
	c.read = done
	return nil
}

func (c *deferredMenuClipboard) SetClipboardTextAsync(value string, done func(error)) error {
	c.value, c.write = value, done
	return nil
}

func TestAsyncEditorMenuRequiresTheOriginalEdit(t *testing.T) {
	editor := text.NewEditor("hello world")
	var field, other ui.Field
	field.Bind(editor)
	var clipboard deferredMenuClipboard
	var clipboardError error
	page := ui.NewPage(ui.PageConfig{
		View: func() {
			ui.Column().Pad(16).Gap(8).Children(func() {
				ui.TextField(&field, "Name", "")
				ui.TextField(&other, "Other", "")
			})
		},
		OnClipboardError: func(err error) { clipboardError = err },
	})
	host := ui.Host{Clipboard: &clipboard}
	page.Attach(&host)
	driver, err := app.NewDriver(app.Config{
		Width: 440, Height: 240, Paint: host.Paint, TextInput: host.TextInput,
		OnKey: host.OnKey, OnPointer: host.OnPointer, OnShortcut: host.OnShortcut,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	d := &pageDriver{t: t, driver: driver}
	selectName := func() {
		editor.SetSelection(text.Range{End: 5})
		d.secondaryClick("Name")
	}
	selectName()
	d.click("Cut")
	if clipboard.value != "hello" || clipboard.write == nil || editor.String() != "hello world" {
		t.Fatal("cut modified the editor before the clipboard write")
	}
	denied := errors.New("clipboard denied")
	clipboard.write(denied)
	if editor.String() != "hello world" || !errors.Is(clipboardError, denied) {
		t.Fatal("denied cut changed the editor or failed to report the error")
	}
	selectName()
	d.click("Paste")
	if clipboard.read == nil {
		t.Fatal("paste did not start an asynchronous read")
	}
	editor.Paste("changed")
	editor.Undo()
	editor.SetSelection(text.Range{End: 5})
	clipboard.read("stale", nil)
	if editor.String() != "hello world" {
		t.Fatalf("paste overwrote the restored selection: %q", editor.String())
	}
	selectName()
	d.click("Paste")
	editor.SetSelection(text.Range{Start: 5, End: 6})
	editor.SetSelection(text.Range{End: 5})
	clipboard.read("stale", nil)
	if editor.String() != "hello world" {
		t.Fatalf("paste overwrote after selection moved away and back: %q", editor.String())
	}
	selectName()
	d.click("Paste")
	d.click("Other")
	clipboard.read("stale", nil)
	if editor.String() != "hello world" {
		t.Fatalf("paste overwrote after focus changed: %q", editor.String())
	}
	selectName()
	d.click("Paste")
	clipboard.read("a\nb", nil)
	if editor.String() != "a b world" || d.Focused() != "Name" {
		t.Fatalf("paste got %q and focus on %q", editor.String(), d.Focused())
	}
}

func BenchmarkDeferredEditorMenuEdit(b *testing.B) {
	editor := text.NewEditor("value")
	b.ReportAllocs()
	for b.Loop() {
		edit := editor.BeginDeferredEdit()
		if !edit.Take(editor) {
			b.Fatal("edit ticket unexpectedly expired")
		}
	}
}
