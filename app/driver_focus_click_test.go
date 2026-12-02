//go:build darwin || windows || linux

package app

import (
	"testing"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
)

// Pressing a one-line field that does not have the focus puts the caret where the press
// landed, as pressing it again would: the platform editor is installed for the previous
// owner when the press arrives, so the runtime places the focusing press itself.
func TestDriverFocusingPressPlacesTheCaretInAOneLineField(t *testing.T) {
	theme := gfx.LightTheme()
	editors := [2]*text.Editor{text.NewEditor("first"), text.NewEditor("127.0.0.1")}
	bounds := [2]gfx.Rect{{X: 10, Y: 10, Width: 260, Height: 36}, {X: 10, Y: 70, Width: 260, Height: 36}}
	config := Config{Title: "fields", Width: 300, Height: 140}
	config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
		for i, editor := range editors {
			value := editor.String()
			caret := byteOffset(value, editor.Caret())
			components.PaintInput(canvas, theme, bounds[i], components.InputSnapshot{
				ID: gfx.Item(i + 1), Label: "Field", Value: value, HideEditorText: true, Caret: caret, ShowCaret: true,
			})
		}
	}
	config.TextInput = func(context TextInputContext) *TextInput {
		for i := range editors {
			if context.ID == gfx.Item(i+1) {
				return &TextInput{Editor: editors[i]}
			}
		}
		return nil
	}
	driver, err := NewDriver(config, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()

	if err := driver.Click(bounds[0].X+20, bounds[0].Y+18); err != nil {
		t.Fatal(err)
	}
	editors[1].MoveTo(len([]rune(editors[1].String())), false)
	// Press the middle of the second field's text: the caret goes there, not to the end.
	width := (&gfx.Canvas{}).TextWidthWeight("127.", gfx.DefaultMetrics().FontSizeM, gfx.WeightRegular)
	if err := driver.Click(bounds[1].X+11+width, bounds[1].Y+18); err != nil {
		t.Fatal(err)
	}
	if got := editors[1].Selection(); got != (text.Range{Start: 4, End: 4}) {
		t.Fatalf("a press in the middle of an unfocused field left the selection at %+v, want a caret at 4", got)
	}
}
