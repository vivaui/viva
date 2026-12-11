package ui_test

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

// A grouped list in a ScrollArea keeps the current group's header, with its
// collapse button, at the top while the wheel scrolls through the group. The
// button works while held, a press on the header does not reach the row under it,
// and Tab still reaches the header before the group's rows.
func TestStickyGroupHeaderWorksWhileHeldInAScrollArea(t *testing.T) {
	collapsed := [3]bool{}
	labels := [3]string{"Group A", "Group B", "Group C"}
	rowPressed := ""
	view := func() {
		ui.Scroll().Fill().Children(func() {
			for g := range labels {
				ui.Column().FillWidth().Children(func() {
					ui.Row().Sticky().FillWidth().Background(pageTheme.Card).Pad(4).Children(func() {
						ui.Text(labels[g]).Grow(1)
						if ui.Button("Collapse " + labels[g]).Clicked() {
							collapsed[g] = !collapsed[g]
						}
					})
					if collapsed[g] {
						return
					}
					for r := range 8 {
						if ui.Button(labels[g] + " row " + string(rune('1'+r))).FillWidth().Clicked() {
							rowPressed = labels[g]
						}
					}
				})
			}
		})
	}
	page := ui.NewPage(ui.PageConfig{View: view, Theme: &pageTheme})
	driver, err := app.NewDriver(desktop.Configure(page, app.Config{Width: 360, Height: 240}), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer driver.Close()
	hit := func(label string) gfx.Hit {
		t.Helper()
		for _, hit := range driver.Snapshot().Hits {
			if hit.Label == label {
				return hit
			}
		}
		t.Fatalf("no %q on the page", label)
		return gfx.Hit{}
	}
	top := hit("Collapse Group A").Bounds.Y
	if err := driver.Scroll(gfx.ScrollEvent{X: 100, Y: 120, DeltaY: 120, Precise: true}); err != nil {
		t.Fatal(err)
	}
	held := hit("Collapse Group A").Bounds
	if held.Y != top {
		t.Fatalf("after scrolling into group A its header button is at %v, want held at %v", held.Y, top)
	}
	// The press lands on the header; the row scrolled under it stays untouched.
	if err := driver.Click(held.X+held.Width/2, held.Y+held.Height/2); err != nil {
		t.Fatal(err)
	}
	if !collapsed[0] || rowPressed != "" {
		t.Fatalf("a click on the held header collapsed=%t and pressed a row of %q", collapsed[0], rowPressed)
	}
	// Collapsing the group shortens it to its header, which scrolls away with it,
	// and the next group's header takes the top: no stale position survives.
	for _, hit := range driver.Snapshot().Hits {
		if hit.Label == "Collapse Group A" && hit.Bounds.Height > 0 {
			t.Fatalf("group A's collapsed header is still shown at %+v", hit.Bounds)
		}
	}
	if b := hit("Collapse Group B").Bounds; b.Y != top {
		t.Fatalf("after collapsing group A, group B's header button is at %v, want held at %v", b.Y, top)
	}
	if err := driver.Scroll(gfx.ScrollEvent{X: 100, Y: 120, DeltaY: -1000, Precise: true}); err != nil {
		t.Fatal(err)
	}
	collapsed[0] = false
	if err := driver.Paint(); err != nil {
		t.Fatal(err)
	}
	if err := driver.Scroll(gfx.ScrollEvent{X: 100, Y: 120, DeltaY: 120, Precise: true}); err != nil {
		t.Fatal(err)
	}
	if got := hit("Collapse Group A").Bounds.Y; got != top {
		t.Fatalf("group A's header is at %v before Tab, want it held at %v", got, top)
	}
	// The header button the click focused kept the focus while it scrolled
	// away and back, as a focused control does; Tab goes on from it to the
	// group's rows, under the held header.
	first := hit("Collapse Group A").ID
	if got := driver.Snapshot().Focused; got != first {
		t.Fatalf("the focus is on %v, want group A's header button %v, which the click focused", got, first)
	}
	if err := driver.Key(gfx.KeyTab, 0); err != nil {
		t.Fatal(err)
	}
	focused := driver.Snapshot().Focused
	for _, hit := range driver.Snapshot().Hits {
		if hit.ID == focused && len(hit.Label) > len("Group A row") && hit.Label[:len("Group A row")] == "Group A row" {
			return
		}
	}
	t.Fatalf("Tab from the held header focused %v, want a row of group A", focused)
}
