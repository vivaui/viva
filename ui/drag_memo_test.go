package ui_test

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

func TestMemoDragWindowDropAndCancelParity(t *testing.T) {
	for _, check := range []bool{false, true} {
		t.Run(map[bool]string{false: "Retained", true: "Check"}[check], func(t *testing.T) {
			m := newDragModel(true)
			d := openPageWith(t, ui.PageConfig{MemoCheck: check, View: func() {
				ui.MemoOn(m.hidden, func() { m.page() })
			}}, app.Config{})
			for range 4 {
				d.repaint()
			}
			source, target := d.hit("Source"), d.hit("Target")
			sx, sy := center(source.Bounds)
			tx, ty := center(target.Bounds)
			if err := d.driver.Press(sx, sy, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			if err := d.driver.Move(tx, ty); err != nil {
				t.Fatal(err)
			}
			if err := d.driver.Release(tx, ty, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			if m.dropped != 1 || m.clicked != 0 {
				t.Fatal("a retained drag did not drop once without clicking")
			}
			if err := d.driver.Press(sx, sy, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			if err := d.driver.Move(tx, ty); err != nil {
				t.Fatal(err)
			}
			d.key(gfx.KeyEscape)
			if err := d.driver.Release(sx, sy, gfx.PointerButtonPrimary); err != nil {
				t.Fatal(err)
			}
			if m.dropped != 1 || m.clicked != 0 || m.state.Dragging() {
				t.Fatal("cancelling a retained drag leaked a drop, click or capture")
			}
		})
	}
}
