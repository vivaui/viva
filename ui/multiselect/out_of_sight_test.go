package multiselect_test

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
	"github.com/vivaui/viva/ui/multiselect"
)

// A picker's popup hangs off its field. A page that scrolls under it (ScrollAt
// is the page's own offset) carries the popup with the field while any of the
// field is in sight, and closes it, as a press outside does, once none of it is.
func TestPickerPopupFollowsItsFieldAndClosesOutOfSight(t *testing.T) {
	state := &base.MultiSelectState{AllowCreate: true}
	state.SetOptions([]base.MultiSelectOption{{Value: "dev", Label: "Development"}, {Value: "ops", Label: "Operations"}})
	picker := multiselect.New(state)
	var tree gfx.Tree
	feature := tree.Feature("tags")
	opts := tree.Sub(feature, tree.Name("options"))
	rem := tree.Sub(feature, tree.Name("removes"))
	offset := float32(0)
	var box, area ui.Box
	page := ui.NewPage(ui.PageConfig{Tree: &tree, View: func() {
		ui.Column().Fill().Children(func() {
			ui.Slot().Height(60)
			area = ui.ScrollAt(offset).Grow(1).FillWidth().Children(func() {
				ui.Column().FillWidth().Pad(16).Items(ui.Start).Children(func() {
					box = picker.View(multiselect.Spec{Label: "Tags", Placeholder: "Add a tag", Options: opts, Removes: rem}).Width(260)
					for range 60 {
						ui.Slot().Height(40).Shrink(0)
					}
				})
			})
		})
	}})
	invalidator := new(app.Invalidator)
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 480, Height: 480, Invalidator: invalidator}), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	repaint := func() {
		t.Helper()
		invalidator.Invalidate()
		if err := driver.Pump(); err != nil {
			t.Fatal(err)
		}
	}
	repaint()
	field := box.Rect()
	if err := driver.Click(field.X+field.Width-10, field.Y+field.Height/2); err != nil {
		t.Fatal(err)
	}
	repaint()
	rows := func() (rows int, backdrop bool) {
		for _, hit := range driver.Snapshot().Hits {
			switch {
			case hit.Backdrop:
				backdrop = true
			case hit.Role == gfx.RoleOption && !hit.IsLabel:
				rows++
			}
		}
		return rows, backdrop
	}
	if !state.Open {
		t.Fatal("the trigger did not open the popup")
	}
	if got, backdrop := rows(); got != 2 || !backdrop {
		t.Fatalf("the open popup shows %d rows over backdrop %v, want 2 over one", got, backdrop)
	}

	// Half hidden: the popup stays open and moves with its field.
	offset = field.Y + field.Height - area.Rect().Y - field.Height/2
	repaint()
	if !state.Open {
		t.Fatal("half hidden, the popup closed instead of following its field")
	}
	if got, backdrop := rows(); got != 2 || !backdrop {
		t.Fatalf("half hidden, the popup shows %d rows over backdrop %v, want 2 over one", got, backdrop)
	}

	// Out of sight: the popup closes and leaves no rows or backdrop behind.
	offset = field.Y + field.Height - area.Rect().Y + 1
	repaint()
	if state.Open {
		t.Fatalf("the field at %v is out of sight and its popup is still open", box.Rect())
	}
	if got, backdrop := rows(); got != 0 || backdrop {
		t.Fatalf("the field at %v is out of sight and the popup still shows %d rows over backdrop %v", box.Rect(), got, backdrop)
	}
	if got := state.Values(); len(got) != 0 {
		t.Fatalf("the popup chose %v on its way out", got)
	}

	// Back in view, the popup stays closed until the trigger is pressed again.
	offset = 0
	repaint()
	if state.Open {
		t.Fatal("the popup came back with its field")
	}
	if err := driver.Click(box.Rect().X+box.Rect().Width-10, box.Rect().Y+box.Rect().Height/2); err != nil {
		t.Fatal(err)
	}
	repaint()
	if !state.Open {
		t.Fatal("a press on the trigger did not reopen the popup")
	}
}
