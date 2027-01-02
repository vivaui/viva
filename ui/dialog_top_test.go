package ui_test

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// A Dialog with a Top stays there while its body grows, and inside the frame.
func TestDialogTopKeepsItsPlace(t *testing.T) {
	for _, body := range []float32{40, 200, 5000} {
		var frame gfx.Rect
		d := openPage(t, func() {
			frame = ui.PageBounds()
			dialog := ui.Dialog(ui.DialogSpec{Title: "Find", Bare: true, Width: 300, Top: 30, Scope: gfx.Item(7), CloseID: gfx.Item(8)})
			dialog.Body(func() { ui.Column().Height(body).FillWidth().Shrink(1).Hit(ui.ID(), "body") })
		})
		for _, hit := range d.driver.Snapshot().Hits {
			if hit.Label != "body" {
				continue
			}
			want := gfx.Rect{X: (frame.Width - 300) / 2, Y: 30, Width: 300, Height: min(body, frame.Height-30-16)}
			if hit.Bounds != want {
				t.Errorf("a body of %v is at %+v, want %+v", body, hit.Bounds, want)
			}
		}
	}
}
