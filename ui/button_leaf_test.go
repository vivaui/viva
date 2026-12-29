package ui_test

import (
	"reflect"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
	"github.com/vivaui/viva/ui"
)

func TestButtonLeavesMatchFullPainter(t *testing.T) {
	for _, theme := range []gfx.Theme{gfx.LightTheme(), gfx.DarkTheme()} {
		a, b := newMemoPageWith(ui.PageConfig{Theme: &theme}), newMemoPageWith(ui.PageConfig{Theme: &theme})
		draw := func(m *memoPage, full bool, step int) {
			m.draw(func() {
				ui.Column().Size(130, 212).Clip().Disabled(step%5 == 4).Children(func() {
					for i := range 10 {
						btn := ui.Button([]string{"Save", "Open", "حفظ", "This label is too long to fit"}[i%4]).Width(86).Height(29).Shrink(0)
						if full {
							btn.Opacity(1)
						}
						switch i {
						case 2, 3:
							btn.Primary()
						case 4:
							btn.Outline()
						case 5:
							btn.Link()
						case 6:
							btn.Danger().Small()
						case 7:
							btn.Disabled(true)
						case 8:
							btn.TextStart()
						}
					}
				})
			})
		}
		for step := range 16 {
			for _, m := range []*memoPage{a, b} {
				if hits := m.Surface.Hits(); len(hits) > 1 {
					id := hits[step%len(hits)].ID
					var pressed gfx.ID
					if step%2 == 0 {
						pressed = id
					}
					m.Surface.SetInteraction(id, pressed, id, step%3 == 0)
				}
				draw(m, m == b, step)
			}
			if !reflect.DeepEqual(a.output(), b.output()) || !reflect.DeepEqual(a.Surface.Shadows(), b.Surface.Shadows()) {
				t.Fatalf("button output changed at step %d", step)
			}
		}
	}
}

func TestLeafButtonsStillResolveCustomRecipes(t *testing.T) {
	calls := 0
	m := newMemoPageWith(ui.PageConfig{Styles: &ui.Styles{Button: func(_ gfx.Theme, _ style.ButtonVariant, _ gfx.State) style.ButtonLook {
		calls++
		return style.ButtonLook{}
	}}})
	m.draw(func() {
		ui.Row().Children(func() {
			for range 6 {
				ui.Button("Save")
			}
		})
	})
	if calls != 12 {
		t.Fatalf("expected six layout and six paint calls, got %d", calls)
	}
}

func TestControlLeavesMatchScopedPainter(t *testing.T) {
	for _, theme := range []gfx.Theme{gfx.LightTheme(), gfx.DarkTheme()} {
		a, b := newMemoPageWith(ui.PageConfig{Theme: &theme}), newMemoPageWith(ui.PageConfig{Theme: &theme})
		var checked, on bool
		var tab string
		labels := []string{"One", "Two", "Three"}
		for step := range 24 {
			checked, on, tab = step%2 == 0, step%3 == 1, labels[step%len(labels)]
			for _, m := range []*memoPage{a, b} {
				if hits := m.Surface.Hits(); len(hits) > 0 {
					id := hits[step%len(hits)].ID
					var pressed gfx.ID
					if step%2 == 0 {
						pressed = id
					}
					m.Surface.SetInteraction(id, pressed, id, step%3 == 0)
				}
				m.draw(func() {
					scope := func(box ui.Box) {
						if m == b {
							box.Opacity(1)
						}
					}
					ui.Column().Size(260, 190).Clip().Disabled(step%5 == 1).Children(func() {
						scope(ui.Switch(&on, "Power"))
						scope(ui.Checkbox(&checked, "Enabled").Disabled(step%7 == 1))
						scope(ui.Tabs(&tab, labels, func(label string) string { return label }))
						scope(ui.Text("Details").Hit(gfx.Item(888), "More"))
					})
				})
			}
			if !reflect.DeepEqual(a.output(), b.output()) || !reflect.DeepEqual(a.Surface.Shadows(), b.Surface.Shadows()) || !reflect.DeepEqual(a.Surface.Triangles(), b.Surface.Triangles()) {
				t.Fatalf("control output changed at step %d", step)
			}
		}
	}
}
