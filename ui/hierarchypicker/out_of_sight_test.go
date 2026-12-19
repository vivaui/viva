package hierarchypicker_test

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
	"github.com/vivaui/viva/ui/hierarchypicker"
)

func TestPickerMenuClosesWhenItsTriggerIsScrolledOutOfSight(t *testing.T) {
	state := hierarchypicker.NewState([]string{"School", "School/Class A", "Office"})
	picker := hierarchypicker.New(state)
	var tree gfx.Tree
	feature := tree.Feature("group-sight")
	options := tree.Sub(feature, tree.Name("options"))
	offset := float32(0)
	var box ui.Box
	view := func() {
		ui.Column().Fill().Children(func() {
			ui.Slot().Height(60)
			ui.ScrollAt(offset).Grow(1).FillWidth().Children(func() {
				ui.Column().FillWidth().Pad(16).Items(ui.Start).Children(func() {
					box = picker.View(hierarchypicker.Spec{
						Label: "Group", Placeholder: "Select a group", OptionIDs: options,
						DismissID: feature.ID(tree.Name("dismiss")), Scope: feature.ID(tree.Name("scope")),
					}).Width(260)
					for range 80 {
						ui.Slot().Height(40).Shrink(0)
					}
				})
			})
		})
	}
	page := ui.NewPage(ui.PageConfig{Tree: &tree, View: view})
	inv := new(app.Invalidator)
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 480, Height: 480, Invalidator: inv}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	paint := func() {
		t.Helper()
		inv.Invalidate()
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
	}
	hasOption := func() bool {
		for _, hit := range driver.Snapshot().Hits {
			if hit.ID == options.At(0) && !hit.IsLabel {
				return true
			}
		}
		return false
	}
	paint()
	trigger := box.Rect()
	if err := driver.Click(trigger.X+trigger.Width/2, trigger.Y+trigger.Height/2); err != nil {
		t.Fatal(err)
	}
	paint()
	if !state.Open || !hasOption() {
		t.Fatalf("a press on the trigger opened=%v option=%v", state.Open, hasOption())
	}
	// Half hidden: the menu stays open.
	trigger = box.Rect()
	offset = trigger.Y + trigger.Height - 60 - trigger.Height/2
	paint()
	if !state.Open || !hasOption() {
		t.Fatalf("half hidden, open=%v option=%v, want open", state.Open, hasOption())
	}
	// Wholly out of sight: the menu closes through the caller's Open state.
	trigger = box.Rect()
	offset += trigger.Y + trigger.Height - 60 + 1
	paint()
	if state.Open || hasOption() {
		t.Fatalf("the trigger is out of sight and the menu stays open=%v option=%v", state.Open, hasOption())
	}
	offset = 0
	paint()
	if state.Open || hasOption() {
		t.Fatal("the menu came back with its trigger")
	}
	trigger = box.Rect()
	if err := driver.Click(trigger.X+trigger.Width/2, trigger.Y+trigger.Height/2); err != nil {
		t.Fatal(err)
	}
	paint()
	if !state.Open || !hasOption() {
		t.Fatalf("a press on the trigger did not reopen the menu: open=%v option=%v", state.Open, hasOption())
	}
}

func BenchmarkHierarchyPickerAnchorOutOfSight(b *testing.B) {
	state := hierarchypicker.NewState([]string{"School", "School/Class A", "School/Class B", "Office"})
	picker := hierarchypicker.New(state)
	var tree gfx.Tree
	feature := tree.Feature("group")
	opts := tree.Sub(feature, tree.Name("options"))
	offset := float32(160)
	view := func() {
		ui.Column().Fill().Children(func() {
			ui.ScrollAt(offset).Height(120).FillWidth().Children(func() {
				ui.Column().FillWidth().Children(func() {
					picker.View(hierarchypicker.Spec{
						Label: "Group", Placeholder: "Select a group", OptionIDs: opts,
						DismissID: feature.ID(tree.Name("dismiss")), Scope: feature.ID(tree.Name("scope")),
					}).Width(260)
					ui.Slot().Height(160).Shrink(0)
				})
			})
		})
	}
	page := ui.NewPage(ui.PageConfig{Tree: &tree, View: view})
	canvas := &gfx.Canvas{}
	canvas.SetMeasurer(func(value string, size, weight float32) float32 { return float32(len(value)) * size / 2 })
	state.Open = true
	drawPickerPage(page, canvas, view)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		state.Open = true
		drawPickerPage(page, canvas, view)
	}
}
