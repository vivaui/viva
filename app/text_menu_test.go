package app

import (
	"errors"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
)

// textMenuDriver is a window with one text field (and a button apart from it)
// that asks for the system's text menu.
func textMenuDriver(t testing.TB, editor *text.Editor, secure, handled bool, labels *TextMenuLabels) *Driver {
	t.Helper()
	config := Config{Title: "text menu", Width: 300, Height: 120, TextMenu: labels}
	config.Paint = func(canvas *gfx.Canvas, _ gfx.Size) {
		canvas.HitWithOptions(gfx.Item(1), gfx.Rect{X: 10, Y: 10, Width: 220, Height: 30}, "field", gfx.HitOptions{
			Role: gfx.RoleTextField, Secure: secure,
		})
		canvas.Hit(gfx.Item(2), gfx.Rect{X: 10, Y: 60, Width: 80, Height: 30})
	}
	config.TextInput = func(TextInputContext) *TextInput { return &TextInput{Editor: editor} }
	if handled {
		config.OnPointer = func(event gfx.PointerEvent) gfx.EventResult {
			return gfx.EventResult{Handled: event.Button == gfx.PointerButtonSecondary}
		}
	}
	driver, err := NewDriver(config, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	return driver
}

func textMenuItem(items []TextMenuItem, command TextMenuCommand) (TextMenuItem, bool) {
	for _, item := range items {
		if item.Command == command {
			return item, true
		}
	}
	return TextMenuItem{}, false
}

// A secondary press on a text field opens the system's menu for it, and the field
// takes the keyboard as it does under a primary press. Each command does what the
// chord of the same name does.
func TestTextMenuCommandsActOnTheField(t *testing.T) {
	editor := text.NewEditor("hello world")
	driver := textMenuDriver(t, editor, false, false, &TextMenuLabels{Paste: "粘贴"})
	if err := driver.Press(20, 20, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	items := driver.TextMenu()
	if len(items) == 0 {
		t.Fatal("a secondary press on a text field opened no menu")
	}
	if paste, _ := textMenuItem(items, TextMenuPaste); paste.Title != "粘贴" {
		t.Fatalf("Paste is %q, want the words the window gave", paste.Title)
	}
	if cut, _ := textMenuItem(items, TextMenuCut); cut.Title != "Cut" || !cut.Disabled {
		t.Fatalf("Cut = %+v, want English and off with nothing selected", cut)
	}
	if err := driver.ChooseTextMenu(TextMenuCut); err == nil {
		t.Fatal("Cut was chosen while it is off")
	}
	if err := driver.ChooseTextMenu(TextMenuSelectAll); err != nil {
		t.Fatal(err)
	}
	if driver.TextMenu() != nil {
		t.Fatal("the menu stayed open after a choice")
	}
	if selection := editor.Selection(); selection != (text.Range{Start: 0, End: 11}) {
		t.Fatalf("selection after Select All = %v", selection)
	}
	if err := driver.Press(20, 20, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	if err := driver.ChooseTextMenu(TextMenuCut); err != nil {
		t.Fatal(err)
	}
	if editor.String() != "" || driver.Clipboard() != "hello world" {
		t.Fatalf("after Cut: %q, clipboard %q", editor.String(), driver.Clipboard())
	}
	driver.SetClipboard("a\r\nb")
	if err := driver.Press(20, 20, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	if err := driver.ChooseTextMenu(TextMenuPaste); err != nil {
		t.Fatal(err)
	}
	if editor.String() != "a b" {
		t.Fatalf("Paste into a single line = %q", editor.String())
	}
	if driver.painter.focus.Focused() != gfx.Item(1) {
		t.Fatal("the field does not have the keyboard after its menu")
	}
}

// A secret never leaves through the menu, as it does not through the keyboard.
func TestTextMenuOfASecretOffersNoWayOut(t *testing.T) {
	editor := text.NewEditor("hunter2")
	driver := textMenuDriver(t, editor, true, false, &TextMenuLabels{})
	if err := driver.Press(20, 20, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	if handled, err := driver.Shortcut('a'); !handled || err != nil {
		t.Fatalf("select all: handled=%v err=%v", handled, err)
	}
	if err := driver.Press(20, 20, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	for _, command := range []TextMenuCommand{TextMenuCut, TextMenuCopy} {
		if item, _ := textMenuItem(driver.TextMenu(), command); !item.Disabled {
			t.Fatalf("command %d of a secret is on: %+v", command, item)
		}
	}
	if item, _ := textMenuItem(driver.TextMenu(), TextMenuPaste); item.Disabled {
		t.Fatal("Paste of a secret is off")
	}
}

// No menu opens off a text field, when the application took the press (its own
// menu), or when the window asked for none.
func TestTextMenuOpensOnlyWhereNobodyElseTookThePress(t *testing.T) {
	for _, test := range []struct {
		name    string
		x, y    float32
		handled bool
		labels  *TextMenuLabels
	}{
		{"away from the field", 20, 70, false, &TextMenuLabels{}},
		{"the application took the press", 20, 20, true, &TextMenuLabels{}},
		{"the window asked for none", 20, 20, false, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			driver := textMenuDriver(t, text.NewEditor("x"), false, test.handled, test.labels)
			if err := driver.Press(test.x, test.y, gfx.PointerButtonSecondary); err != nil {
				t.Fatal(err)
			}
			if driver.TextMenu() != nil {
				t.Fatal("a text menu opened")
			}
		})
	}
}

func TestTextMenuPasteReadFailurePreservesSelectionAndAllowsRetry(t *testing.T) {
	editor := text.NewEditor("keep")
	driver := textMenuDriver(t, editor, false, false, &TextMenuLabels{})
	open := func() {
		t.Helper()
		if err := driver.Press(20, 20, gfx.PointerButtonSecondary); err != nil {
			t.Fatal(err)
		}
	}
	open()
	if err := driver.ChooseTextMenu(TextMenuSelectAll); err != nil {
		t.Fatal(err)
	}
	before := editor.Selection()
	read := driver.painter.clipboardReader
	driver.painter.clipboardReader = func() (string, error) { return "", errors.New("clipboard busy") }
	open()
	if err := driver.ChooseTextMenu(TextMenuPaste); err != nil {
		t.Fatalf("clipboard error escaped to the window: %v", err)
	}
	if editor.String() != "keep" || editor.Selection() != before || driver.Snapshot().Focused != gfx.Item(1) {
		t.Fatalf("failed paste changed text, selection or focus: %q, %v, %v", editor.String(), editor.Selection(), driver.Snapshot().Focused)
	}
	driver.painter.clipboardReader = read
	driver.SetClipboard("永中测试123")
	open()
	if err := driver.ChooseTextMenu(TextMenuPaste); err != nil || editor.String() != "永中测试123" {
		t.Fatalf("retry = %q, %v", editor.String(), err)
	}
}

func BenchmarkTextMenuPaste(b *testing.B) {
	editor := text.NewEditor("replace")
	driver := textMenuDriver(b, editor, false, false, &TextMenuLabels{})
	driver.SetClipboard("永中测试123")
	b.ReportAllocs()
	for b.Loop() {
		if err := driver.Press(20, 20, gfx.PointerButtonSecondary); err != nil {
			b.Fatal(err)
		}
		if err := driver.ChooseTextMenu(TextMenuSelectAll); err != nil {
			b.Fatal(err)
		}
		if err := driver.Press(20, 20, gfx.PointerButtonSecondary); err != nil {
			b.Fatal(err)
		}
		if err := driver.ChooseTextMenu(TextMenuPaste); err != nil {
			b.Fatal(err)
		}
	}
}

func TestDriverNoTextMenuAllocationOnMove(t *testing.T) {
	d := textMenuDriver(t, text.NewEditor("field"), false, false, &TextMenuLabels{})
	if err := d.Move(40, 70); err != nil {
		t.Fatal(err)
	}
	if allocs := testing.AllocsPerRun(100, func() {
		if err := d.Move(40, 70); err != nil {
			t.Fatal(err)
		}
	}); allocs != 0 {
		t.Fatalf("move allocated %g times without a menu", allocs)
	}
	if err := d.Press(20, 20, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	if err := d.Move(21, 20); err != nil {
		t.Fatal(err)
	}
	if len(d.TextMenu()) == 0 {
		t.Fatal("a later move discarded the requested menu")
	}
	d.DismissTextMenu()
	if d.TextMenu() != nil {
		t.Fatal("dismissed menu remains open")
	}
}
