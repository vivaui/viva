package main

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func TestCustomButtonActivation(t *testing.T) {
	m := &model{}
	page := ui.NewPage(ui.PageConfig{View: m.page})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 320, Height: 180}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)

	var button gfx.Hit
	for _, hit := range driver.Snapshot().Hits {
		if hit.Role == gfx.RoleButton && hit.Label == "Add one" {
			button = hit
			break
		}
	}
	if button.ID.IsZero() {
		t.Fatal("no button named Add one")
	}
	if err := driver.Key(gfx.KeyTab, 0); err != nil {
		t.Fatal(err)
	}
	if driver.Snapshot().Focused != button.ID {
		t.Fatal("Tab did not focus Add one")
	}
	for i, key := range []gfx.Key{gfx.KeyEnter, gfx.KeySpace} {
		if err := driver.Key(key, 0); err != nil {
			t.Fatal(err)
		}
		if want := i + 1; m.count != want {
			t.Fatalf("after %v, count = %d, want %d", key, m.count, want)
		}
	}
	b := button.Bounds
	if err := driver.Click(b.X+b.Width/2, b.Y+b.Height/2); err != nil {
		t.Fatal(err)
	}
	if m.count != 3 {
		t.Fatalf("after the pointer click, count = %d, want 3", m.count)
	}
}
