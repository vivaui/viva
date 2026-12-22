package ui_test

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

// openHostScrolledPage opens a page whose own OnScroll runs before its scroll
// areas, as a host that paints beside the page does.
func openHostScrolledPage(t *testing.T, config ui.PageConfig, scroll func(*ui.Page, gfx.ScrollEvent) gfx.EventResult) *pageDriver {
	t.Helper()
	page := ui.NewPage(config)
	invalidator := new(app.Invalidator)
	base := app.Config{Width: 480, Height: 480, Invalidator: invalidator}
	config2 := desktop.Configure(page, base)
	config2.OnScroll = func(event gfx.ScrollEvent) gfx.EventResult {
		if result, handled := page.RouteOverlayWheel(event); handled {
			return result
		}
		return scroll(page, event)
	}
	driver, err := app.NewDriver(config2, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(driver.Close)
	return &pageDriver{t: t, driver: driver, page: page, invalidator: invalidator}
}

// A host whose own OnScroll runs before the page routes overlays first. A wheel
// over an open Popover or its panel belongs to the Popover; beside the panel the
// host's handler and the page's scroll area still receive it normally.
func TestRouteOverlayWheelGivesOverlaysPriorityOverHostScrolling(t *testing.T) {
	open := true
	var list, area ui.Box
	calls := 0
	d := openHostScrolledPage(t, ui.PageConfig{View: func() {
		ui.Column().Fill().Children(func() {
			projects := ui.Button("Projects")
			ui.Popover(projects, &open, ui.PopoverSpec{Width: 200}, func() {
				list = ui.Scroll().FillWidth().MaxHeight(150).Children(func() {
					for range 20 {
						ui.Slot().Height(30)
					}
				})
			})
			area = ui.Scroll().Grow(1).FillWidth().Children(func() {
				for range 40 {
					ui.Slot().Height(30)
				}
			})
		})
	}}, func(page *ui.Page, event gfx.ScrollEvent) gfx.EventResult {
		calls++
		return page.RouteWheel(event)
	})

	wheel := func(x, y, dy float32) {
		t.Helper()
		if err := d.driver.Scroll(gfx.ScrollEvent{X: x, Y: y, DeltaY: dy, Precise: true}); err != nil {
			t.Fatal(err)
		}
		d.repaint()
	}
	panel, behind := list.ScrollState(), area.ScrollState()
	r, pageRect := list.Rect(), area.Rect()
	if r.Y < pageRect.Y || r.Y+r.Height > pageRect.Y+pageRect.Height {
		t.Fatalf("the panel's list %v is not over the page area %v", r, pageRect)
	}
	x, y := r.X+r.Width/2, r.Y+r.Height/2

	wheel(x, y, 40)
	if panel.Offset != 40 || behind.Offset != 0 || calls != 0 {
		t.Fatalf("inside the panel: list %v, page %v, host calls %d; want 40, 0, 0", panel.Offset, behind.Offset, calls)
	}
	padding := pageTheme.Metrics.PadSurface
	wheel(x, r.Y-padding/2, 60)
	if panel.Offset != 40 || behind.Offset != 0 || calls != 0 {
		t.Fatalf("on the panel's padding: list %v, page %v, host calls %d; want 40, 0, 0", panel.Offset, behind.Offset, calls)
	}
	wheel(pageRect.X+10, pageRect.Y+pageRect.Height-20, 30)
	if panel.Offset != 40 || behind.Offset != 30 || calls != 1 {
		t.Fatalf("beside the panel: list %v, page %v, host calls %d; want 40, 30, 1", panel.Offset, behind.Offset, calls)
	}
	panel.ScrollTo(panel.Max())
	wheel(x, y, 60)
	if panel.Offset != panel.Max() || behind.Offset != 30 || calls != 1 {
		t.Fatalf("at the end of the panel: list %v (end %v), page %v, host calls %d", panel.Offset, panel.Max(), behind.Offset, calls)
	}
}

// A ScrollAt area inside an open panel still belongs to the host's OnScroll: the
// overlay route does not consume that event.
func TestRouteOverlayWheelLeavesScrollAtToTheHost(t *testing.T) {
	open := true
	var area ui.Box
	calls := 0
	d := openHostScrolledPage(t, ui.PageConfig{View: func() {
		ui.Popover(ui.Button("Projects"), &open, ui.PopoverSpec{Width: 200}, func() {
			area = ui.ScrollAt(0).FillWidth().Height(100).Children(func() {
				ui.Slot().Height(1000)
			})
		})
	}}, func(page *ui.Page, event gfx.ScrollEvent) gfx.EventResult {
		calls++
		return page.RouteWheel(event)
	})
	r := area.Rect()
	if err := d.driver.Scroll(gfx.ScrollEvent{X: r.X + 10, Y: r.Y + 10, DeltaY: 40, Precise: true}); err != nil {
		t.Fatal(err)
	}
	d.repaint()
	if calls != 1 {
		t.Fatalf("host OnScroll calls over a ScrollAt area in a panel = %d, want 1", calls)
	}
}

// Routing a steady wheel over an open panel keeps the page's overlay check
// allocation-free.
func TestRouteOverlayWheelSteadyAllocatesNothing(t *testing.T) {
	open := true
	var area ui.Box
	view := func() {
		ui.Popover(ui.Button("Projects"), &open, ui.PopoverSpec{Width: 200}, func() {
			area = ui.Scroll().FillWidth().Height(100).Children(func() {
				ui.Slot().Height(1000)
			})
		})
	}
	page := ui.NewPage(ui.PageConfig{Root: "overlay-wheel-alloc", View: view})
	canvas := benchCanvas()
	drawPage(page, canvas, view)
	r := area.Rect()
	inside := gfx.ScrollEvent{X: r.X + 10, Y: r.Y + 10, DeltaY: 1, Precise: true}
	if allocs := testing.AllocsPerRun(20, func() {
		drawPage(page, canvas, view)
		page.RouteOverlayWheel(inside)
	}); allocs != 0 {
		t.Fatalf("a steady paint and RouteOverlayWheel allocates %v times", allocs)
	}
}

// An open Select list is an overlay even when its popup extends outside the panel
// that declared it. The host's own wheel handler runs only once it is closed.
func TestRouteOverlayWheelKeepsAnOpenSelectAboveHostScrolling(t *testing.T) {
	labels := make([]string, 40)
	for i := range labels {
		labels[i] = "option " + string(rune('A'+i%26)) + string(rune('0'+i/26))
	}
	choice := ""
	var area ui.Box
	calls := 0
	d := openHostScrolledPage(t, ui.PageConfig{View: func() {
		ui.Column().Fill().Children(func() {
			ui.Select(&choice, labels, nil).Placeholder("Size").Width(120)
			area = ui.Scroll().Grow(1).FillWidth().Children(func() {
				for range 40 {
					ui.Slot().Height(30)
				}
			})
		})
	}}, func(page *ui.Page, event gfx.ScrollEvent) gfx.EventResult {
		calls++
		return page.RouteWheel(event)
	})

	wheel := func(x, y, dy float32) {
		t.Helper()
		if err := d.driver.Scroll(gfx.ScrollEvent{X: x, Y: y, DeltaY: dy, Precise: true}); err != nil {
			t.Fatal(err)
		}
		d.repaint()
	}
	options := func() []string {
		var labels []string
		for _, hit := range d.driver.Snapshot().Hits {
			if hit.Role == gfx.RoleOption && !hit.IsLabel {
				labels = append(labels, hit.Label)
			}
		}
		return labels
	}
	var trigger gfx.Hit
	for _, hit := range d.driver.Snapshot().Hits {
		if hit.Role == gfx.RoleCombobox {
			trigger = hit
		}
	}
	if trigger.Role != gfx.RoleCombobox {
		t.Fatal("the page has no Select trigger")
	}
	if err := d.driver.Click(center(trigger.Bounds)); err != nil {
		t.Fatal(err)
	}
	d.repaint()
	before := options()
	if len(before) == 0 {
		t.Fatal("the Select list did not open")
	}
	wheel(5, 5, 64)
	after := options()
	if calls != 0 || len(after) == 0 || after[0] == before[0] {
		t.Fatalf("open Select: host calls %d, first visible option %v -> %v; want a scroll with no host call", calls, before, after)
	}
	if err := d.driver.Click(center(trigger.Bounds)); err != nil {
		t.Fatal(err)
	}
	d.repaint()
	r := area.Rect()
	wheel(r.X+10, r.Y+10, 40)
	if got := area.ScrollState().Offset; got != 40 || calls != 1 {
		t.Fatalf("closed Select: page offset %v, host calls %d; want 40, 1", got, calls)
	}
}
