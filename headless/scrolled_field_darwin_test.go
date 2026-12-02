//go:build darwin && vivahead

package headless

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
)

// A field that scrolls its own line keeps the end of the line in view: the glyphs run up
// to the field's edge. The platform rasterizes a label only within its box, so a line
// drawn in a box no wider than the field left its end blank.
func TestHeadlessScreenshotDrawsTheEndOfAScrolledFieldLine(t *testing.T) {
	const scale = 2
	theme := gfx.DarkTheme()
	bounds := gfx.Rect{X: 20, Y: 20, Width: 265, Height: 36}
	value := strings.Repeat("14.66.40.17", 7)
	var scroll base.InputScroll
	session, err := Open(app.Config{
		Title: "scrolled field", Width: 320, Height: 80, ClearColor: app.Color{Alpha: 1},
		Paint: func(canvas *gfx.Canvas, _ gfx.Size) {
			components.PaintInput(canvas, theme, bounds, components.InputSnapshot{
				ID: gfx.Item(1), Label: "Address", Value: value,
				Caret: len(value), HideEditorText: true, Scroll: &scroll,
			})
		},
	}, nil, Options{Scale: scale})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	picture, err := session.Image()
	if err != nil {
		t.Fatal(err)
	}
	// The glyphs sit between the field's border and its last visible column; the band
	// leaves out the border rows.
	top := int(bounds.Y+8) * scale
	bottom := int(bounds.Y+bounds.Height-8) * scale
	left := int(bounds.X) * scale
	right := int(bounds.X+bounds.Width) * scale
	last := -1
	for x := left; x < right; x++ {
		if column(picture, x, top, bottom) {
			last = x
		}
	}
	if quarter := (right - left) / 4; last < right-quarter {
		t.Fatalf("the glyphs end at device column %d, more than a quarter of the field (%d device pixels) short of its edge %d: the end of the scrolled line is blank", last, quarter, right)
	}
}
