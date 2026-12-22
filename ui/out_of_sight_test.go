package ui_test

import (
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/datepicker"
)

// Popovers, menus and popup panels hang off their anchors. They follow the
// anchor while any of it can be seen, and close through the caller's open state
// once the anchor is scrolled wholly out of sight, instead of staying open over
// content that is not their anchor.

func TestPopoverFollowsItsAnchorAndClosesOutOfSight(t *testing.T) {
	for _, memo := range []bool{false, true} {
		t.Run(map[bool]string{true: "in a memo", false: "at the page root"}[memo], func(t *testing.T) {
			open := true
			m := &scrolledField{striped: true}
			m.declare = func() {
				declare := func() {
					anchor := ui.Button("Anchor").Outline()
					if anchor.Clicked() {
						open = true
					}
					m.field = anchor
					ui.Popover(anchor, &open, ui.PopoverSpec{Align: ui.Start, Instant: true, Width: 160, Padding: 8}, func() {
						ui.Button("Popover action")
					})
				}
				if memo {
					ui.Memo(declare)
				} else {
					declare()
				}
			}
			d := openPage(t, m.page)
			if !open || !d.has("Popover action") {
				t.Fatalf("a Popover opened in view: open=%v shows=%v", open, d.has("Popover action"))
			}
			m.halfUnder(d, d.hit("Anchor"))
			if !open || !d.has("Popover action") {
				t.Fatalf("half hidden, the Popover closed: open=%v shows=%v", open, d.has("Popover action"))
			}
			m.outOfSight(d, d.hit("Anchor"))
			if open {
				t.Fatal("the anchor is out of sight and the Popover is still open")
			}
			if d.has("Popover action") || d.page.Overlay() {
				t.Fatalf("the anchor is out of sight and the Popover still paints action=%v overlay=%v", d.has("Popover action"), d.page.Overlay())
			}
			m.scrollBy(d, -m.offset)
			if open || d.has("Popover action") {
				t.Fatal("the Popover came back with its anchor")
			}
			d.click("Anchor")
			if !open || !d.has("Popover action") {
				t.Fatalf("a press on the anchor did not reopen it: open=%v shows=%v", open, d.has("Popover action"))
			}
		})
	}
}

// A Menu hangs off its anchor, both at the page root and in a retained caller
// (where the kept element holds the anchor's place in the paint).
func TestMenuFollowsItsAnchorAndClosesOutOfSight(t *testing.T) {
	for _, memo := range []bool{false, true} {
		t.Run(map[bool]string{true: "in a memo", false: "at the page root"}[memo], func(t *testing.T) {
			open := true
			m := &scrolledField{striped: true}
			m.declare = func() {
				declare := func() {
					anchor := ui.Button("Anchor").Outline()
					if anchor.Clicked() {
						open = true
					}
					m.field = anchor
					ui.Menu(anchor, &open, func(menu *ui.MenuItems) { menu.Item("Rename") })
				}
				if memo {
					ui.Memo(declare)
				} else {
					declare()
				}
			}
			d := openPage(t, m.page)
			if !open || !d.has("Rename") {
				t.Fatalf("a Menu opened in view: open=%v shows=%v", open, d.has("Rename"))
			}
			m.halfUnder(d, d.hit("Anchor"))
			if !open || !d.has("Rename") {
				t.Fatalf("half hidden, the Menu closed: open=%v shows=%v", open, d.has("Rename"))
			}
			m.outOfSight(d, d.hit("Anchor"))
			if open {
				t.Fatal("the anchor is out of sight and the Menu is still open")
			}
			if d.has("Rename") || d.page.Overlay() {
				t.Fatalf("the anchor is out of sight and the Menu still paints item=%v overlay=%v", d.has("Rename"), d.page.Overlay())
			}
			m.scrollBy(d, -m.offset)
			if open || d.has("Rename") {
				t.Fatal("the Menu came back with its anchor")
			}
			d.click("Anchor")
			if !open || !d.has("Rename") {
				t.Fatalf("a press on the anchor did not reopen it: open=%v shows=%v", open, d.has("Rename"))
			}
		})
	}
}

func TestMenuAtAndContextMenuAtCloseWhenTheirAnchorLeavesView(t *testing.T) {
	t.Run("MenuAt rectangle", func(t *testing.T) {
		open := true
		anchor := gfx.Rect{X: 40, Y: 40, Width: 80, Height: 24}
		d := openPage(t, func() {
			ui.Text("surface")
			ui.MenuAt(&open, anchor, func(menu *ui.MenuItems) { menu.Item("Rename") })
		})
		if !open || !d.has("Rename") {
			t.Fatalf("a visible rectangle anchor: open=%v shows=%v", open, d.has("Rename"))
		}
		anchor = gfx.Rect{X: 40, Y: 600, Width: 80, Height: 24}
		d.repaint()
		if open || d.has("Rename") {
			t.Fatalf("a rectangle anchor out of view stayed open=%v shows=%v", open, d.has("Rename"))
		}
	})
	t.Run("MenuAt point", func(t *testing.T) {
		open := true
		anchor := gfx.Rect{X: 40, Y: 40}
		d := openPage(t, func() {
			ui.Text("surface")
			ui.MenuAt(&open, anchor, func(menu *ui.MenuItems) { menu.Item("Rename") })
		})
		if !open || !d.has("Rename") {
			t.Fatalf("a visible point anchor: open=%v shows=%v", open, d.has("Rename"))
		}
		anchor = gfx.Rect{X: 40, Y: 600}
		d.repaint()
		if open || d.has("Rename") {
			t.Fatalf("a point anchor out of view stayed open=%v shows=%v", open, d.has("Rename"))
		}
	})
	t.Run("ContextMenuAt", func(t *testing.T) {
		open := true
		at := gfx.Point{X: 100, Y: 100}
		d := openPage(t, func() {
			target := ui.Button("Target")
			ui.ContextMenuAt(target, &open, at, func(menu *ui.MenuItems) { menu.Item("Rename") })
		})
		if !open || !d.has("Rename") {
			t.Fatalf("a visible point anchor: open=%v shows=%v", open, d.has("Rename"))
		}
		at = gfx.Point{X: 600, Y: 600}
		d.repaint()
		if open || d.has("Rename") {
			t.Fatalf("a point anchor out of view stayed open=%v shows=%v", open, d.has("Rename"))
		}
	})
}

// A ContextMenu opened by its target closes when that target is scrolled out
// of sight, as a press outside closes it.
func TestContextMenuClosesWhenItsTargetIsScrolledOutOfSight(t *testing.T) {
	m := &scrolledField{striped: true}
	m.declare = func() {
		target := ui.Button("Target").Outline()
		m.field = target
		ui.ContextMenu(target, func(menu *ui.MenuItems) { menu.Item("Rename") })
	}
	d := openPage(t, m.page)
	target := d.hit("Target")
	x, y := center(target.Bounds)
	if err := d.driver.ClickButton(x, y, gfx.PointerButtonSecondary); err != nil {
		t.Fatal(err)
	}
	d.repaint()
	if !d.has("Rename") {
		t.Fatal("a secondary press on the target did not open its context menu")
	}
	m.halfUnder(d, d.hit("Target"))
	if !d.has("Rename") {
		t.Fatal("half hidden, the context menu closed")
	}
	m.outOfSight(d, d.hit("Target"))
	if d.has("Rename") || d.page.Overlay() {
		t.Fatalf("the target is out of sight and the context menu still paints item=%v overlay=%v", d.has("Rename"), d.page.Overlay())
	}
	m.scrollBy(d, -m.offset)
	if d.has("Rename") {
		t.Fatal("the context menu came back with its target")
	}
}

func TestColorPickerFollowsItsTriggerAndClosesOutOfSight(t *testing.T) {
	for _, memo := range []bool{false, true} {
		t.Run(map[bool]string{true: "in a memo", false: "at the page root"}[memo], func(t *testing.T) {
			var state ui.ColorPickerState
			color := gfx.RGB(10, 20, 30)
			m := &scrolledField{striped: true}
			m.declare = func() {
				declare := func() {
					m.field = ui.ColorPicker(&state, &color, "Accent")
				}
				if memo {
					ui.Memo(declare)
				} else {
					declare()
				}
			}
			d := openPage(t, m.page)
			d.click("Accent")
			if !state.Open() || !d.has("Hex color") {
				t.Fatalf("a press on the trigger opened picker=%v hex=%v", state.Open(), d.has("Hex color"))
			}
			m.halfUnder(d, d.hit("Accent"))
			if !state.Open() || !d.has("Hex color") {
				t.Fatalf("half hidden, the panel closed: open=%v hex=%v", state.Open(), d.has("Hex color"))
			}
			m.outOfSight(d, d.hit("Accent"))
			if state.Open() {
				t.Fatal("the trigger is out of sight and the panel is still open")
			}
			if d.has("Hex color") || d.page.Overlay() {
				t.Fatalf("the trigger is out of sight and the panel still paints hex=%v overlay=%v", d.has("Hex color"), d.page.Overlay())
			}
			m.scrollBy(d, -m.offset)
			if state.Open() || d.has("Hex color") {
				t.Fatal("the panel came back with its trigger")
			}
			d.click("Accent")
			if !state.Open() || !d.has("Hex color") {
				t.Fatalf("a press on the trigger did not reopen the panel: open=%v hex=%v", state.Open(), d.has("Hex color"))
			}
		})
	}
}

func TestDatePickerClosesWhenItsTriggerIsScrolledOutOfSight(t *testing.T) {
	value := time.Date(2026, 11, 18, 0, 0, 0, 0, time.Local)
	pick := datepicker.New().Clock(func() time.Time { return time.Date(2026, 11, 25, 15, 30, 0, 0, time.Local) })
	m := &scrolledField{striped: true}
	m.declare = func() {
		m.field = pick.View("Due", &value).Width(220)
	}
	d := openPage(t, m.page)
	d.click("2026-11-18")
	if !d.has("Next month") {
		t.Fatal("a press on the date field did not open its month")
	}
	m.halfUnder(d, d.hit("2026-11-18"))
	if !d.has("Next month") {
		t.Fatal("half hidden, the date picker closed")
	}
	m.outOfSight(d, d.hit("2026-11-18"))
	if d.has("Next month") || d.page.Overlay() {
		t.Fatalf("the trigger is out of sight and the date picker still paints month=%v overlay=%v", d.has("Next month"), d.page.Overlay())
	}
	m.scrollBy(d, -m.offset)
	if d.has("Next month") {
		t.Fatal("the date picker came back with its trigger")
	}
	d.click("2026-11-18")
	if !d.has("Next month") {
		t.Fatal("a press on the date field did not reopen its month")
	}
}

func BenchmarkPagePopoverAnchorInSight(b *testing.B) {
	for _, scrolled := range []bool{false, true} {
		name := "visible"
		if scrolled {
			name = "scrolled-out"
		}
		b.Run(name, func(b *testing.B) {
			open := true
			offset := float32(0)
			if scrolled {
				offset = 160
			}
			view := func() {
				ui.Column().Fill().Children(func() {
					ui.ScrollAt(offset).Height(120).FillWidth().Children(func() {
						ui.Column().FillWidth().Children(func() {
							anchor := ui.Button("Anchor").Outline().Width(120)
							ui.Popover(anchor, &open, ui.PopoverSpec{Align: ui.Start, Instant: true, Width: 160, Padding: 8}, func() {
								ui.Text("Panel")
							})
							ui.Slot().Height(160).Shrink(0)
						})
					})
				})
			}
			canvas := benchCanvas()
			canvas.SetReduceMotion(true)
			page := ui.NewPage(ui.PageConfig{View: view})
			drawPage(page, canvas, view)
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				if scrolled {
					open = true
				}
				drawPage(page, canvas, view)
			}
		})
	}
}

func BenchmarkPageMenuAnchorInSight(b *testing.B) {
	for _, scrolled := range []bool{false, true} {
		name := "visible"
		if scrolled {
			name = "scrolled-out"
		}
		b.Run(name, func(b *testing.B) {
			open := true
			offset := float32(0)
			if scrolled {
				offset = 160
			}
			view := func() {
				ui.Column().Fill().Children(func() {
					ui.ScrollAt(offset).Height(120).FillWidth().Children(func() {
						ui.Column().FillWidth().Children(func() {
							anchor := ui.Button("Anchor").Outline().Width(120)
							ui.Menu(anchor, &open, func(menu *ui.MenuItems) { menu.Item("Action") })
							ui.Slot().Height(160).Shrink(0)
						})
					})
				})
			}
			canvas := benchCanvas()
			canvas.SetReduceMotion(true)
			page := ui.NewPage(ui.PageConfig{View: view})
			drawPage(page, canvas, view)
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				if scrolled {
					open = true
				}
				drawPage(page, canvas, view)
			}
		})
	}
}

func BenchmarkColorPickerAnchorInSight(b *testing.B) {
	for _, scrolled := range []bool{false, true} {
		name := "visible"
		if scrolled {
			name = "scrolled-out"
		}
		b.Run(name, func(b *testing.B) {
			var state ui.ColorPickerState
			color := gfx.RGB(10, 20, 30)
			offset := float32(0)
			if scrolled {
				offset = 160
			}
			view := func() {
				ui.Column().Fill().Children(func() {
					ui.ScrollAt(offset).Height(120).FillWidth().Children(func() {
						ui.Column().FillWidth().Children(func() {
							ui.ColorPicker(&state, &color, "Accent")
							ui.Slot().Height(160).Shrink(0)
						})
					})
				})
			}
			canvas := benchCanvas()
			canvas.SetReduceMotion(true)
			page := ui.NewPage(ui.PageConfig{View: view})
			state.SetOpenState(true)
			drawPage(page, canvas, view)
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				if scrolled {
					state.SetOpenState(true)
				}
				drawPage(page, canvas, view)
			}
		})
	}
}
