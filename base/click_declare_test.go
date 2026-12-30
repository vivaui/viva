package base

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

// clickPage paints view once with id pressed, as the runtime does before a
// release, and reports whether the click would go to the declaration alone.
func clickPage(t *testing.T, view func(), label string) bool {
	t.Helper()
	page := NewPage(PageConfig{View: view})
	canvas := new(gfx.Canvas)
	size := Size{Width: 400, Height: 300}
	paint := func(pressed gfx.ID) {
		canvas.Reset()
		canvas.SetInteraction(pressed, pressed, gfx.ID{}, false)
		canvas.BeginFrame()
		page.Paint(canvas, size)
		canvas.EndFrame()
	}
	paint(gfx.ID{})
	for _, hit := range canvas.Hits() {
		if hit.Label == label {
			id := hit.ID
			paint(id)
			return canvas.ClickNeedsOnlyDeclaration(id)
		}
	}
	t.Fatalf("no control %q", label)
	return false
}

// A click skips layout and painting only where nothing painted can want it.
func TestClickGoesToTheDeclarationAloneOnlyWhenNoPainterWantsIt(t *testing.T) {
	var list ListState
	for name, test := range map[string]struct {
		view func()
		want bool
	}{
		"button":               {func() { Button("Go").Clicked() }, true},
		"button beside a list": {func() { Button("Go").Clicked(); List(&list, 50, func(r ListRow) { Text("row") }).Fill() }, true},
		"application drawing":  {func() { Button("Go").Clicked(); Row().Size(10, 10).Draw(func(*DrawContext) {}) }, false},
		"painter asks for any click": {func() {
			Button("Go").Clicked()
			Row().Size(10, 10).Draw(func(d *DrawContext) { d.Canvas.ClickTarget() })
		}, false},
	} {
		if got := clickPage(t, test.view, "Go"); got != test.want {
			t.Errorf("%s: declaration alone = %v, want %v", name, got, test.want)
		}
	}
}
