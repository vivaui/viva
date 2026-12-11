package ui_test

import (
	"strconv"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// The control with the focus keeps it while it is scrolled out of view, as on
// every desktop: the wheel moves the view, not the focus, and a key still goes
// to the control.
func TestFocusStaysOnAControlScrolledOutOfView(t *testing.T) {
	for _, form := range []struct {
		name string
		rows func(n int, pressed *int)
	}{
		{"plain", func(n int, pressed *int) {
			for i := 0; i < n; i++ {
				ui.KeyInt(i)
				if ui.Button("Item " + strconv.Itoa(i)).Height(30).Clicked() {
					*pressed = i
				}
			}
		}},
		{"lazy each", nil},
	} {
		t.Run(form.name, func(t *testing.T) {
			pressed := -1
			items := lazyItems(2000)
			var area ui.Box
			view := func() {
				ui.Column().Fill().Children(func() {
					if form.rows != nil {
						area = ui.Scroll().Size(300, 300).Children(func() { form.rows(2000, &pressed) })
						return
					}
					area = ui.Scroll().Lazy().Size(300, 300).Children(func() {
						ui.Each(items, lazyKey, func(item lazyItem) {
							if ui.Button(item.Label).Height(30).Clicked() {
								pressed = item.ID
							}
						})
					})
				})
			}
			d := openPage(t, view)
			hit := d.hit("Item 3")
			if err := d.driver.Click(hit.Bounds.X+5, hit.Bounds.Y+5); err != nil {
				t.Fatal(err)
			}
			focused := d.driver.Snapshot().Focused
			if focused.IsZero() {
				t.Fatal("the button did not take the focus")
			}
			pressed = -1
			area.ScrollState().ScrollTo(area.ScrollState().Max())
			d.repaint()
			d.repaint()
			if got := d.driver.Snapshot().Focused; got != focused {
				t.Fatalf("the focus moved from %v to %v when its control scrolled out of view", focused, got)
			}
			for _, hit := range d.driver.Snapshot().Hits {
				if hit.ID == focused && hit.Bounds.Width*hit.Bounds.Height != 0 {
					t.Fatalf("the focused control out of view takes the pointer at %v", hit.Bounds)
				}
			}
			if err := d.driver.Key(gfx.KeyEnter, 0); err != nil {
				t.Fatal(err)
			}
			if pressed != 3 {
				t.Fatalf("Enter went to %d, not to the focused control out of view", pressed)
			}
		})
	}
}
