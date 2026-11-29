//go:build darwin || windows || linux

package app

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
)

func TestTextMenuCutPreflightDisablesUnsafeSelectionWithoutDisablingCopy(t *testing.T) {
	editor := text.NewEditor("abc")
	allowed, checks := false, 0
	config := Config{Title: "cut menu preflight", Width: 300, Height: 120, TextMenu: &TextMenuLabels{}}
	config.Paint = func(canvas *gfx.Canvas, _ gfx.Size) {
		canvas.HitWithOptions(gfx.Item(1), gfx.Rect{X: 10, Y: 10, Width: 220, Height: 30}, "field", gfx.HitOptions{Role: gfx.RoleTextField})
	}
	config.TextInput = func(TextInputContext) *TextInput {
		return &TextInput{Editor: editor, CanCut: func() bool { checks++; return allowed }}
	}
	driver, err := NewDriver(config, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	if err := driver.Click(20, 20); err != nil {
		t.Fatal(err)
	}
	if err := driver.SelectText(0, 3); err != nil {
		t.Fatal(err)
	}
	driver.SetClipboard("sentinel")
	if err := driver.Press(20, 20, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	cut, cutFound := textMenuItem(driver.TextMenu(), TextMenuCut)
	copyItem, copyFound := textMenuItem(driver.TextMenu(), TextMenuCopy)
	if !cutFound || !cut.Disabled || !copyFound || copyItem.Disabled || checks != 1 {
		t.Fatalf("unsafe selection menu: Cut=%+v Copy=%+v checks=%d", cut, copyItem, checks)
	}
	if err := driver.ChooseTextMenu(TextMenuCut); err == nil {
		t.Fatal("disabled Cut was chosen")
	}
	if editor.String() != "abc" || editor.Selection() != (text.Range{Start: 0, End: 3}) || driver.Clipboard() != "sentinel" {
		t.Fatalf("refused Cut: text=%q selection=%+v clipboard=%q", editor.String(), editor.Selection(), driver.Clipboard())
	}
	if err := driver.ChooseTextMenu(TextMenuCopy); err != nil {
		t.Fatal(err)
	}
	if driver.Clipboard() != "abc" || checks != 1 {
		t.Fatalf("Copy was affected: clipboard=%q checks=%d", driver.Clipboard(), checks)
	}
	allowed = true
	driver.SetClipboard("sentinel")
	if err := driver.Press(20, 20, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	if cut, _ := textMenuItem(driver.TextMenu(), TextMenuCut); cut.Disabled {
		t.Fatalf("safe Cut is disabled: %+v", cut)
	}
	if err := driver.ChooseTextMenu(TextMenuCut); err != nil {
		t.Fatal(err)
	}
	if editor.String() != "" || driver.Clipboard() != "abc" {
		t.Fatalf("safe Cut: text=%q clipboard=%q", editor.String(), driver.Clipboard())
	}
}
