package ui_test

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// TextArea passes the element's LineHeight and PlaceholderColor through to its
// rows: the value keeps the foreground, the placeholder takes the chosen ink,
// and each wrapped row advances by the requested line height.
func TestTextAreaLineHeightAndPlaceholderColor(t *testing.T) {
	var notes ui.Field
	notes.SetText("one\ntwo")
	promptInk := gfx.Color{Red: 0.2, Green: 0.3, Blue: 0.4, Alpha: 1}
	var empty ui.Field
	d := openPageWith(t, ui.PageConfig{View: func() {
		ui.Column().Pad(16).Gap(8).Children(func() {
			ui.TextArea(&notes, "Notes", "").Width(300).Height(120).LineHeight(31)
			ui.TextArea(&empty, "Prompt", "Ask anything").Width(300).Height(80).PlaceholderColor(promptInk)
		})
	}}, app.Config{})
	var first, second, placeholder gfx.Text
	for _, tx := range d.driver.Snapshot().Texts {
		switch tx.Value {
		case "one":
			first = tx
		case "two":
			second = tx
		case "Ask anything":
			placeholder = tx
		}
	}
	if first.Value == "" || second.Value == "" {
		t.Fatalf("rows not painted: %q %q", first.Value, second.Value)
	}
	if got := second.Bounds.Y - first.Bounds.Y; got != 31 {
		t.Errorf("row advance = %v, want the LineHeight 31", got)
	}
	if placeholder.Value == "" {
		t.Fatal("placeholder not painted")
	}
	if got := placeholder.Style.Color; got != promptInk {
		t.Errorf("placeholder color = %+v, want %+v", got, promptInk)
	}
}
