//go:build darwin || windows || linux

package app

import (
	"testing"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
)

func TestDriverCutPreflightDoesNotCopyOrDeleteRefusedSelection(t *testing.T) {
	editor := text.NewEditor("abc")
	allowed, reentrant, checks, copies := false, false, 0, 0
	var driver *Driver
	config := Config{Title: "cut preflight", Width: 300, Height: 120}
	config.Paint = func(canvas *gfx.Canvas, _ gfx.Size) {
		components.PaintInput(canvas, gfx.LightTheme(), gfx.Rect{X: 10, Y: 10, Width: 220, Height: 30}, components.InputSnapshot{
			ID: gfx.Item(1), Label: "Editor", Value: editor.String(), PlatformEditing: canvas.Focused() == gfx.Item(1),
		})
	}
	config.TextInput = func(TextInputContext) *TextInput {
		return &TextInput{Editor: editor, CopyOverride: true,
			CopyText: func() string { copies++; return "bc" },
			CanCut: func() bool {
				checks++
				if reentrant {
					if err := driver.Resize(301, 120); err != nil {
						t.Fatal(err)
					}
				}
				return allowed
			},
		}
	}
	var err error
	driver, err = NewDriver(config, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	if err := driver.Click(50, 25); err != nil {
		t.Fatal(err)
	}
	if err := driver.SelectText(1, 3); err != nil {
		t.Fatal(err)
	}
	driver.SetClipboard("sentinel")
	if handled, err := driver.ShortcutChord(gfx.ModifierMeta, 'x'); !handled || err != nil {
		t.Fatalf("refused Cut: handled=%v err=%v", handled, err)
	}
	if editor.String() != "abc" || editor.Selection() != (text.Range{Start: 1, End: 3}) ||
		driver.Clipboard() != "sentinel" || checks != 1 || copies != 0 {
		t.Fatalf("refused Cut: text=%q selection=%+v clipboard=%q checks=%d copies=%d",
			editor.String(), editor.Selection(), driver.Clipboard(), checks, copies)
	}
	if handled, err := driver.ShortcutChord(gfx.ModifierMeta, 'c'); !handled || err != nil {
		t.Fatalf("Copy: handled=%v err=%v", handled, err)
	}
	if editor.String() != "abc" || driver.Clipboard() != "bc" || checks != 1 || copies != 1 {
		t.Fatalf("Copy suppressed: text=%q clipboard=%q checks=%d copies=%d", editor.String(), driver.Clipboard(), checks, copies)
	}
	allowed = true
	driver.SetClipboard("sentinel")
	if handled, err := driver.ShortcutChord(gfx.ModifierMeta, 'x'); !handled || err != nil {
		t.Fatalf("safe Cut: handled=%v err=%v", handled, err)
	}
	if editor.String() != "a" || editor.Selection() != (text.Range{Start: 1, End: 1}) ||
		driver.Clipboard() != "bc" || checks != 2 || copies != 2 {
		t.Fatalf("safe Cut: text=%q selection=%+v clipboard=%q checks=%d copies=%d",
			editor.String(), editor.Selection(), driver.Clipboard(), checks, copies)
	}
	editor.SetSelection(text.Range{Start: 0, End: 1})
	if err := driver.Resize(300, 120); err != nil {
		t.Fatal(err)
	}
	reentrant = true
	driver.SetClipboard("sentinel")
	if handled, err := driver.ShortcutChord(gfx.ModifierMeta, 'x'); !handled || err != nil {
		t.Fatalf("reentrant Cut: handled=%v err=%v", handled, err)
	}
	if editor.String() != "a" || editor.Selection() != (text.Range{Start: 0, End: 1}) ||
		driver.Clipboard() != "sentinel" || copies != 2 {
		t.Fatalf("reentrant Cut: text=%q selection=%+v clipboard=%q copies=%d",
			editor.String(), editor.Selection(), driver.Clipboard(), copies)
	}
	reentrant = false
	if err := driver.Compose("ni"); err != nil {
		t.Fatal(err)
	}
	composition := editor.String()
	if _, active := editor.Composition(); !active {
		t.Fatal("expected an active IME composition")
	}
	driver.SetClipboard("sentinel")
	beforeChecks := checks
	if handled, err := driver.ShortcutChord(gfx.ModifierMeta, 'x'); !handled || err != nil {
		t.Fatalf("IME Cut: handled=%v err=%v", handled, err)
	}
	if editor.String() != composition || driver.Clipboard() != "sentinel" || checks != beforeChecks || copies != 2 {
		t.Fatalf("IME Cut: text=%q clipboard=%q checks=%d copies=%d", editor.String(), driver.Clipboard(), checks, copies)
	}
}
