package ui_test

import (
	"runtime"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

// A click is repainted by the runtime, so a Var its handler sets asks for no
// frame of its own; one set outside a click still does.
func TestVarSetByAClickCostsNoExtraPaint(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	declared := func(tracked bool, act func(*app.Driver, gfx.Rect)) (int, *ui.Var[int], *app.Driver) {
		var count ui.Var[int]
		plain, views := 0, 0
		driver, err := app.NewDriver(desktop.Configure(ui.NewPage(ui.PageConfig{View: func() {
			views++
			if ui.Button("Add").Clicked() {
				if tracked {
					count.Set(count.Get() + 1)
				} else {
					plain++
				}
			}
			if tracked {
				ui.Textf("Count %d", count.Get())
			} else {
				ui.Textf("Count %d", plain)
			}
		}}), app.Config{Width: 200, Height: 100}), nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { driver.Close() })
		var button gfx.Rect
		for _, hit := range driver.Snapshot().Hits {
			if hit.Label == "Add" {
				button = hit.Bounds
			}
		}
		views = 0
		act(driver, button)
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
		shown := false
		for _, text := range driver.Snapshot().Texts {
			shown = shown || text.Value == "Count 1"
		}
		if !shown {
			t.Fatalf("tracked=%v: the change is not on screen", tracked)
		}
		return views, &count, driver
	}
	for name, act := range map[string]func(*app.Driver, gfx.Rect){
		"pointer": func(d *app.Driver, r gfx.Rect) {
			if err := d.Click(r.X+r.Width/2, r.Y+r.Height/2); err != nil {
				t.Fatal(err)
			}
		},
		"keyboard": func(d *app.Driver, _ gfx.Rect) {
			for _, key := range []gfx.Key{gfx.KeyTab, gfx.KeyEnter} {
				if err := d.Key(key, 0); err != nil {
					t.Fatal(err)
				}
			}
		},
	} {
		plain, _, _ := declared(false, act)
		tracked, count, driver := declared(true, act)
		if tracked != plain {
			t.Errorf("%s: the page was declared %d times with a Var and %d with a field", name, tracked, plain)
		}
		count.Set(7)
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
		shown := false
		for _, text := range driver.Snapshot().Texts {
			shown = shown || text.Value == "Count 7"
		}
		if !shown {
			t.Errorf("%s: a Var set outside a click asked for no paint", name)
		}
	}
}
