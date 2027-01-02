package ui_test

import (
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// NoBackdrop omits the full-viewport dimming scrim behind the drawer panel
// while keeping the drawer's panel and outside-click behavior intact.
func TestDrawerNoBackdropOmitsScrim(t *testing.T) {
	viewport := gfx.Rect{Width: 480, Height: 480}
	hasFullScrim := func(noBackdrop bool) bool {
		open := true
		page := ui.NewPage(ui.PageConfig{Theme: &pageTheme})
		var canvas gfx.Canvas
		page.Draw(&canvas, viewport, func() {
			ui.Drawer(&open, "Inspector", ui.DrawerSpec{
				Side:       ui.DrawerRight,
				Size:       300,
				NonModal:   true,
				NoBackdrop: noBackdrop,
			}, func() {
				ui.Button("Inside")
			}, nil)
		})
		for _, r := range canvas.Rectangles() {
			if r.Bounds == viewport && r.Color.Alpha > 0 && r.Color.Alpha < 1 {
				return true
			}
		}
		return false
	}
	if !hasFullScrim(false) {
		t.Fatal("default NonModal drawer did not paint a full-viewport scrim")
	}
	if hasFullScrim(true) {
		t.Fatal("NoBackdrop drawer painted a full-viewport scrim")
	}
}

// NoDismissOnOutside lets clicks outside the drawer reach underlying page
// controls without closing the drawer, while Escape and the close button still
// dismiss unless Disabled is set.
func TestDrawerNoDismissOnOutsideLetsClicksReachPage(t *testing.T) {
	for _, tc := range []struct {
		name     string
		disabled bool
		memo     bool
		inset    gfx.Insets
	}{
		{name: "Default"},
		{name: "Disabled", disabled: true},
		{name: "Memo", memo: true},
		{name: "Inset", inset: gfx.Insets{Top: 32, Bottom: 16}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			open := true
			behind := 0
			view := func() {
				body := func() {
					ui.Column().Pad(16).Gap(8).Children(func() {
						if ui.Button("Behind").Clicked() {
							behind++
						}
					})
					ui.Drawer(&open, "Inspector", ui.DrawerSpec{
						Side:               ui.DrawerRight,
						Size:               260,
						NonModal:           true,
						NoBackdrop:         true,
						NoDismissOnOutside: true,
						Disabled:           tc.disabled,
						Inset:              tc.inset,
					}, func() {
						ui.Button("Inside")
					}, nil)
				}
				if tc.memo {
					ui.Memo(body)
				} else {
					body()
				}
			}
			d := openPage(t, view)
			if err := d.driver.Advance(time.Second); err != nil {
				t.Fatal(err)
			}
			if allocs := testing.AllocsPerRun(50, d.repaint); allocs != 0 && !tc.memo {
				t.Fatalf("warm NoBackdrop/NoDismissOnOutside drawer allocated %v times", allocs)
			}
			// Clicking a page control outside the drawer activates it without closing.
			d.click("Behind")
			if behind != 1 || !open {
				t.Fatalf("outside click got behind=%d open=%v, want 1/true", behind, open)
			}
			// Escape still closes when enabled, and is ignored when Disabled.
			d.key(gfx.KeyEscape)
			if tc.disabled {
				if !open {
					t.Fatal("disabled drawer closed on Escape")
				}
			} else if open {
				t.Fatal("NoDismissOnOutside drawer did not close on Escape")
			}
		})
	}
}

// A page-level Popover declared before a NonModal Drawer must sit on a higher
// layer than the Drawer so the Popover paints above it and receives clicks and
// wheel events instead of being covered.
func TestPopoverDeclaredBeforeNonModalDrawerStaysOnTop(t *testing.T) {
	popOpen := true
	drawerOpen := true
	popClicks := 0
	var popScroll, drawerScroll ui.Box
	d := openPage(t, func() {
		ui.Column().Pad(16).Gap(8).Children(func() {
			anchor := ui.Button("Trigger")
			ui.Popover(anchor, &popOpen, ui.PopoverSpec{
				Side:    ui.PopoverBottom,
				Align:   ui.Start,
				Width:   320,
				Instant: true,
			}, func() {
				if ui.Button("PopAction").Clicked() {
					popClicks++
				}
				popScroll = ui.Scroll().FillWidth().Height(80).Shrink(0).Children(func() {
					ui.Slot().Height(600).Shrink(0)
				})
			})
		})
		ui.Drawer(&drawerOpen, "Inspector", ui.DrawerSpec{
			Side:     ui.DrawerRight,
			Size:     420,
			NonModal: true,
		}, func() {
			ui.Button("DrawerAction")
			drawerScroll = ui.Scroll().FillWidth().Height(160).Shrink(0).Children(func() {
				ui.Slot().Height(600).Shrink(0)
			})
		}, nil)
	})
	if err := d.driver.Advance(time.Second); err != nil {
		t.Fatal(err)
	}
	popHit := d.hit("PopAction")
	drawerHit := d.hit("DrawerAction")
	if popHit.Layer <= drawerHit.Layer {
		t.Fatalf("popover layer %d <= non-modal drawer layer %d", popHit.Layer, drawerHit.Layer)
	}
	d.click("PopAction")
	if popClicks != 1 || !popOpen {
		t.Fatalf("popover click got %d, popOpen %v", popClicks, popOpen)
	}
	// Wheel events inside the overlapping Popover scroll the Popover, not the Drawer.
	px, py := center(popScroll.Rect())
	if err := d.driver.Scroll(gfx.ScrollEvent{X: px, Y: py, DeltaY: 40, Precise: true}); err != nil {
		t.Fatal(err)
	}
	d.repaint()
	if popScroll.ScrollState().Offset != 40 || drawerScroll.ScrollState().Offset != 0 {
		t.Fatalf("wheel routed to popover=%v drawer=%v, want 40/0", popScroll.ScrollState().Offset, drawerScroll.ScrollState().Offset)
	}
}

// A Popover opened inside either a modal or NonModal Drawer stays above that
// Drawer and receives clicks aimed at it.
func TestPopoverInsideDrawerStaysAboveDrawer(t *testing.T) {
	for _, nonModal := range []bool{false, true} {
		name := "Modal"
		if nonModal {
			name = "NonModal"
		}
		t.Run(name, func(t *testing.T) {
			drawerOpen := true
			popOpen := true
			popClicks := 0
			d := openPage(t, func() {
				ui.Drawer(&drawerOpen, "Inspector", ui.DrawerSpec{
					Side:     ui.DrawerRight,
					Size:     320,
					NonModal: nonModal,
				}, func() {
					anchor := ui.Button("Trigger")
					ui.Popover(anchor, &popOpen, ui.PopoverSpec{
						Side:    ui.PopoverBottom,
						Align:   ui.Start,
						Width:   200,
						Instant: true,
					}, func() {
						if ui.Button("PopAction").Clicked() {
							popClicks++
						}
					})
				}, nil)
			})
			if err := d.driver.Advance(time.Second); err != nil {
				t.Fatal(err)
			}
			popHit := d.hit("PopAction")
			triggerHit := d.hit("Trigger")
			if popHit.Layer <= triggerHit.Layer {
				t.Fatalf("nested popover layer %d <= drawer trigger layer %d", popHit.Layer, triggerHit.Layer)
			}
			d.click("PopAction")
			if popClicks != 1 {
				t.Fatalf("nested popover click got %d", popClicks)
			}
			// Escape closes the inner popover first while keeping the drawer open.
			d.key(gfx.KeyEscape)
			if popOpen || !drawerOpen {
				t.Fatalf("escape got popOpen=%v drawerOpen=%v, want false/true", popOpen, drawerOpen)
			}
		})
	}
}

// Explicit Layer on DrawerSpec and PopoverSpec overrides the default, and
// PopupLayer lifts both so neither drops beneath a native view.
func TestDrawerAndPopoverExplicitLayerAndPopupLayer(t *testing.T) {
	t.Run("ExplicitLayer", func(t *testing.T) {
		drawerOpen, popOpen := true, true
		d := openPage(t, func() {
			ui.Drawer(&drawerOpen, "Inspector", ui.DrawerSpec{
				Size: 300, Layer: 50, NonModal: true,
			}, func() { ui.Button("DrawerBtn") }, nil)
			anchor := ui.Button("Trigger")
			ui.Popover(anchor, &popOpen, ui.PopoverSpec{
				Layer: 60, Instant: true,
			}, func() { ui.Button("PopBtn") })
		})
		if err := d.driver.Advance(time.Second); err != nil {
			t.Fatal(err)
		}
		if got := d.hit("DrawerBtn").Layer; got != 50 {
			t.Fatalf("drawer layer = %d, want 50", got)
		}
		if got := d.hit("PopBtn").Layer; got != 60 {
			t.Fatalf("popover layer = %d, want 60", got)
		}
	})
	t.Run("PopupLayer", func(t *testing.T) {
		drawerOpen, popOpen := true, true
		d := openPage(t, func() {
			ui.PopupLayer(40)
			anchor := ui.Button("Trigger")
			ui.Popover(anchor, &popOpen, ui.PopoverSpec{Instant: true}, func() { ui.Button("PopBtn") })
			ui.Drawer(&drawerOpen, "Inspector", ui.DrawerSpec{
				Size: 300, NonModal: true,
			}, func() { ui.Button("DrawerBtn") }, nil)
		})
		if err := d.driver.Advance(time.Second); err != nil {
			t.Fatal(err)
		}
		drawerLayer := d.hit("DrawerBtn").Layer
		popLayer := d.hit("PopBtn").Layer
		if drawerLayer <= 40 || popLayer <= drawerLayer {
			t.Fatalf("PopupLayer(40): drawer=%d popover=%d, want 40 < drawer < popover", drawerLayer, popLayer)
		}
	})
}

// Reverse-declared drawers (higher Layer declared before lower Layer) must
// align focus trap, initial focus, click, wheel, and Escape routing with
// visual layer order; equal layers keep later-declared priority.
func TestReverseDeclaredDrawersAlignInputOrderWithLayers(t *testing.T) {
	t.Run("ModalReverseLayersAndFocusReturn", func(t *testing.T) {
		topOpen, lowOpen := false, false
		topClicks, lowClicks := 0, 0
		var topScroll, lowScroll ui.Box
		d := openPage(t, func() {
			if ui.Button("Trigger").Clicked() {
				topOpen, lowOpen = true, true
			}
			if topOpen {
				ui.Drawer(&topOpen, "Top", ui.DrawerSpec{
					Side: ui.DrawerRight, Size: 320, Layer: 30,
				}, func() {
					if ui.Button("TopAction").Clicked() {
						topClicks++
					}
					topScroll = ui.Scroll().FillWidth().Height(140).Shrink(0).Children(func() {
						ui.Slot().Height(600).Shrink(0)
					})
				}, nil)
			}
			if lowOpen {
				ui.Drawer(&lowOpen, "Low", ui.DrawerSpec{
					Side: ui.DrawerRight, Size: 320, Layer: 15,
				}, func() {
					if ui.Button("LowAction").Clicked() {
						lowClicks++
					}
					lowScroll = ui.Scroll().FillWidth().Height(140).Shrink(0).Children(func() {
						ui.Slot().Height(600).Shrink(0)
					})
				}, nil)
			}
		})
		d.click("Trigger")
		if err := d.driver.Advance(time.Second); err != nil {
			t.Fatal(err)
		}
		if got := d.Focused(); got != "TopAction" {
			t.Fatalf("initial focus = %q, want TopAction (layer 30)", got)
		}
		// Click at overlapping action button hits layer 30 drawer.
		topBtn := d.hit("TopAction").Bounds
		if err := d.driver.Click(center(topBtn)); err != nil {
			t.Fatal(err)
		}
		if topClicks != 1 || lowClicks != 0 {
			t.Fatalf("clicks = top:%d low:%d, want 1/0", topClicks, lowClicks)
		}
		// Wheel at overlapping scroll area scrolls layer 30 drawer.
		sx, sy := center(topScroll.Rect())
		if err := d.driver.Scroll(gfx.ScrollEvent{X: sx, Y: sy, DeltaY: 40, Precise: true}); err != nil {
			t.Fatal(err)
		}
		d.repaint()
		if topScroll.ScrollState().Offset != 40 || lowScroll.ScrollState().Offset != 0 {
			t.Fatalf("wheel = top:%v low:%v, want 40/0", topScroll.ScrollState().Offset, lowScroll.ScrollState().Offset)
		}
		// First Escape closes layer 30 drawer and hands focus/input to layer 15 drawer.
		d.key(gfx.KeyEscape)
		if err := d.driver.Advance(time.Second); err != nil {
			t.Fatal(err)
		}
		if topOpen || !lowOpen {
			t.Fatalf("after first Esc: topOpen=%v lowOpen=%v, want false/true", topOpen, lowOpen)
		}
		if got := d.Focused(); got != "LowAction" {
			t.Fatalf("focus after closing top drawer = %q, want LowAction", got)
		}
		lowBtn := d.hit("LowAction").Bounds
		if err := d.driver.Click(center(lowBtn)); err != nil {
			t.Fatal(err)
		}
		if lowClicks != 1 {
			t.Fatalf("low clicks after top closed = %d, want 1", lowClicks)
		}
		lsx, lsy := center(lowScroll.Rect())
		if err := d.driver.Scroll(gfx.ScrollEvent{X: lsx, Y: lsy, DeltaY: 32, Precise: true}); err != nil {
			t.Fatal(err)
		}
		d.repaint()
		if lowScroll.ScrollState().Offset != 32 {
			t.Fatalf("low wheel after top closed = %v, want 32", lowScroll.ScrollState().Offset)
		}
		// Second Escape closes layer 15 drawer and returns focus to Trigger.
		d.key(gfx.KeyEscape)
		if err := d.driver.Advance(time.Second); err != nil {
			t.Fatal(err)
		}
		if lowOpen {
			t.Fatal("after second Esc: lowOpen still true")
		}
		if got := d.Focused(); got != "Trigger" {
			t.Fatalf("focus after closing all drawers = %q, want Trigger", got)
		}
	})

	t.Run("ModalEqualLayersKeepLaterDeclared", func(t *testing.T) {
		firstOpen, secondOpen := true, true
		firstClicks, secondClicks := 0, 0
		var firstScroll, secondScroll ui.Box
		d := openPage(t, func() {
			if firstOpen {
				ui.Drawer(&firstOpen, "First", ui.DrawerSpec{
					Side: ui.DrawerRight, Size: 320, Layer: 20,
				}, func() {
					if ui.Button("FirstAction").Clicked() {
						firstClicks++
					}
					firstScroll = ui.Scroll().FillWidth().Height(140).Shrink(0).Children(func() {
						ui.Slot().Height(600).Shrink(0)
					})
				}, nil)
			}
			if secondOpen {
				ui.Drawer(&secondOpen, "Second", ui.DrawerSpec{
					Side: ui.DrawerRight, Size: 320, Layer: 20,
				}, func() {
					if ui.Button("SecondAction").Clicked() {
						secondClicks++
					}
					secondScroll = ui.Scroll().FillWidth().Height(140).Shrink(0).Children(func() {
						ui.Slot().Height(600).Shrink(0)
					})
				}, nil)
			}
		})
		if err := d.driver.Advance(time.Second); err != nil {
			t.Fatal(err)
		}
		if got := d.Focused(); got != "SecondAction" {
			t.Fatalf("equal layer focus = %q, want SecondAction", got)
		}
		if err := d.driver.Click(center(d.hit("SecondAction").Bounds)); err != nil {
			t.Fatal(err)
		}
		if secondClicks != 1 || firstClicks != 0 {
			t.Fatalf("equal layer clicks = first:%d second:%d, want 0/1", firstClicks, secondClicks)
		}
		sx, sy := center(secondScroll.Rect())
		if err := d.driver.Scroll(gfx.ScrollEvent{X: sx, Y: sy, DeltaY: 40, Precise: true}); err != nil {
			t.Fatal(err)
		}
		d.repaint()
		if secondScroll.ScrollState().Offset != 40 || firstScroll.ScrollState().Offset != 0 {
			t.Fatalf("equal layer wheel = first:%v second:%v, want 0/40", firstScroll.ScrollState().Offset, secondScroll.ScrollState().Offset)
		}
		d.key(gfx.KeyEscape)
		if secondOpen || !firstOpen {
			t.Fatalf("equal layer Esc: firstOpen=%v secondOpen=%v, want true/false", firstOpen, secondOpen)
		}
	})

	t.Run("NonModalReverseLayers", func(t *testing.T) {
		topOpen, lowOpen := true, true
		topClicks, lowClicks := 0, 0
		var topScroll, lowScroll ui.Box
		d := openPage(t, func() {
			if topOpen {
				ui.Drawer(&topOpen, "Top", ui.DrawerSpec{
					Side: ui.DrawerRight, Size: 320, Layer: 30, NonModal: true,
				}, func() {
					if ui.Button("TopAction").Clicked() {
						topClicks++
					}
					topScroll = ui.Scroll().FillWidth().Height(140).Shrink(0).Children(func() {
						ui.Slot().Height(600).Shrink(0)
					})
				}, nil)
			}
			if lowOpen {
				ui.Drawer(&lowOpen, "Low", ui.DrawerSpec{
					Side: ui.DrawerRight, Size: 320, Layer: 15, NonModal: true,
				}, func() {
					if ui.Button("LowAction").Clicked() {
						lowClicks++
					}
					lowScroll = ui.Scroll().FillWidth().Height(140).Shrink(0).Children(func() {
						ui.Slot().Height(600).Shrink(0)
					})
				}, nil)
			}
		})
		if err := d.driver.Advance(time.Second); err != nil {
			t.Fatal(err)
		}
		if err := d.driver.Click(center(d.hit("TopAction").Bounds)); err != nil {
			t.Fatal(err)
		}
		if topClicks != 1 || lowClicks != 0 {
			t.Fatalf("non-modal clicks = top:%d low:%d, want 1/0", topClicks, lowClicks)
		}
		sx, sy := center(topScroll.Rect())
		if err := d.driver.Scroll(gfx.ScrollEvent{X: sx, Y: sy, DeltaY: 40, Precise: true}); err != nil {
			t.Fatal(err)
		}
		d.repaint()
		if topScroll.ScrollState().Offset != 40 || lowScroll.ScrollState().Offset != 0 {
			t.Fatalf("non-modal wheel = top:%v low:%v, want 40/0", topScroll.ScrollState().Offset, lowScroll.ScrollState().Offset)
		}
		d.key(gfx.KeyEscape)
		if topOpen || !lowOpen {
			t.Fatalf("non-modal first Esc: topOpen=%v lowOpen=%v, want false/true", topOpen, lowOpen)
		}
		d.key(gfx.KeyEscape)
		if lowOpen {
			t.Fatal("non-modal second Esc: lowOpen still true")
		}
	})
}

// A Select opened inside a lower-layer modal Drawer (layer 16, scope depth 2)
// must not hold focus trap, Escape, or wheel input once a higher-layer modal
// Drawer (layer 30, scope depth 1) is open above it, in either declaration order.
func TestSelectInsideLowerDrawerStaysBelowHigherModalDrawer(t *testing.T) {
	labels := make([]string, 20)
	for i := range labels {
		labels[i] = "Option " + string(rune('A'+i))
	}
	for _, topFirst := range []bool{false, true} {
		name := "LowFirst"
		if topFirst {
			name = "TopFirst"
		}
		t.Run(name, func(t *testing.T) {
			lowOpen, topOpen := false, false
			choice := ""
			lowClicks, topClicks, hostCalls := 0, 0, 0
			var lowScroll, topScroll ui.Box
			drawLow := func() {
				if !lowOpen {
					return
				}
				ui.Drawer(&lowOpen, "Low", ui.DrawerSpec{
					Side: ui.DrawerRight, Size: 320, Layer: 15,
				}, func() {
					if ui.Button("LowAction").Clicked() {
						lowClicks++
					}
					ui.Select(&choice, labels, nil).Placeholder("Pick").Width(160)
					lowScroll = ui.Scroll().FillWidth().Height(140).Shrink(0).Children(func() {
						ui.Slot().Height(600).Shrink(0)
					})
				}, nil)
			}
			drawTop := func() {
				if !topOpen {
					return
				}
				ui.Drawer(&topOpen, "Top", ui.DrawerSpec{
					Side: ui.DrawerRight, Size: 320, Layer: 30,
				}, func() {
					if ui.Button("TopAction").Clicked() {
						topClicks++
					}
					topScroll = ui.Scroll().FillWidth().Height(140).Shrink(0).Children(func() {
						ui.Slot().Height(600).Shrink(0)
					})
				}, nil)
			}
			d := openHostScrolledPage(t, ui.PageConfig{Theme: &pageTheme, View: func() {
				ui.Column().Pad(16).Children(func() {
					if ui.Button("Trigger").Clicked() {
						lowOpen = true
					}
				})
				if topFirst {
					drawTop()
					drawLow()
				} else {
					drawLow()
					drawTop()
				}
			}}, func(page *ui.Page, event gfx.ScrollEvent) gfx.EventResult {
				hostCalls++
				return page.RouteWheel(event)
			})

			// Open layer-15 drawer, then open its Select (layer 16, depth 2).
			d.click("Trigger")
			if err := d.driver.Advance(time.Second); err != nil {
				t.Fatal(err)
			}
			var selectTrigger gfx.Hit
			for _, hit := range d.driver.Snapshot().Hits {
				if hit.Role == gfx.RoleCombobox {
					selectTrigger = hit
					break
				}
			}
			if selectTrigger.Role != gfx.RoleCombobox {
				t.Fatal("missing Select trigger inside low drawer")
			}
			if err := d.driver.Click(center(selectTrigger.Bounds)); err != nil {
				t.Fatal(err)
			}
			d.repaint()
			visibleOptions := func() []string {
				var out []string
				for _, hit := range d.driver.Snapshot().Hits {
					if hit.Role == gfx.RoleOption && !hit.IsLabel {
						out = append(out, hit.Label)
					}
				}
				return out
			}
			beforeOpts := visibleOptions()
			if len(beforeOpts) == 0 {
				t.Fatal("Select did not open inside low drawer")
			}

			// Open layer-30 modal drawer above the open Select.
			topOpen = true
			d.repaint()
			if err := d.driver.Advance(time.Second); err != nil {
				t.Fatal(err)
			}
			if got := d.Focused(); got != "TopAction" {
				t.Fatalf("focus with layer-30 drawer open = %q, want TopAction", got)
			}
			if err := d.driver.Click(center(d.hit("TopAction").Bounds)); err != nil {
				t.Fatal(err)
			}
			if topClicks != 1 || lowClicks != 0 {
				t.Fatalf("clicks = top:%d low:%d, want 1/0", topClicks, lowClicks)
			}
			// Wheel over layer-30 drawer scrolls it instead of the hidden Select or host.
			tx, ty := center(topScroll.Rect())
			if err := d.driver.Scroll(gfx.ScrollEvent{X: tx, Y: ty, DeltaY: 64, Precise: true}); err != nil {
				t.Fatal(err)
			}
			d.repaint()
			if topScroll.ScrollState().Offset != 64 || hostCalls != 0 {
				t.Fatalf("top wheel: topOffset=%v hostCalls=%d, want 64/0", topScroll.ScrollState().Offset, hostCalls)
			}
			if got := visibleOptions(); len(got) == 0 || got[0] != beforeOpts[0] {
				t.Fatalf("hidden Select scrolled while layer-30 drawer was on top: %v -> %v", beforeOpts, got)
			}

			// First Escape closes layer-30 drawer while leaving Select and layer-15 drawer open.
			d.key(gfx.KeyEscape)
			if err := d.driver.Advance(time.Second); err != nil {
				t.Fatal(err)
			}
			if topOpen || !lowOpen {
				t.Fatalf("after 1st Esc: topOpen=%v lowOpen=%v, want false/true", topOpen, lowOpen)
			}
			if got := visibleOptions(); len(got) == 0 {
				t.Fatal("Select closed unexpectedly when layer-30 drawer closed")
			}

			// Now Select owns the wheel again (and blocks host scrolling).
			if err := d.driver.Scroll(gfx.ScrollEvent{X: 5, Y: 5, DeltaY: 64, Precise: true}); err != nil {
				t.Fatal(err)
			}
			d.repaint()
			if afterOpts := visibleOptions(); len(afterOpts) == 0 || afterOpts[0] == beforeOpts[0] || hostCalls != 0 {
				t.Fatalf("Select wheel after top closed: %v -> %v hostCalls=%d", beforeOpts, afterOpts, hostCalls)
			}

			// Second Escape closes Select; focus/click/wheel return to layer-15 drawer.
			d.key(gfx.KeyEscape)
			if err := d.driver.Advance(time.Second); err != nil {
				t.Fatal(err)
			}
			if len(visibleOptions()) != 0 || !lowOpen {
				t.Fatalf("after 2nd Esc: options=%d lowOpen=%v, want 0/true", len(visibleOptions()), lowOpen)
			}
			if err := d.driver.Click(center(d.hit("LowAction").Bounds)); err != nil {
				t.Fatal(err)
			}
			if lowClicks != 1 {
				t.Fatalf("lowClicks after Select closed = %d, want 1", lowClicks)
			}
			lx, ly := center(lowScroll.Rect())
			if err := d.driver.Scroll(gfx.ScrollEvent{X: lx, Y: ly, DeltaY: 32, Precise: true}); err != nil {
				t.Fatal(err)
			}
			d.repaint()
			if lowScroll.ScrollState().Offset != 32 {
				t.Fatalf("lowScroll after Select closed = %v, want 32", lowScroll.ScrollState().Offset)
			}

			// Third Escape closes layer-15 drawer and returns focus to page Trigger.
			d.key(gfx.KeyEscape)
			if err := d.driver.Advance(time.Second); err != nil {
				t.Fatal(err)
			}
			if lowOpen {
				t.Fatal("after 3rd Esc: lowOpen still true")
			}
			if got := d.Focused(); got != "Trigger" {
				t.Fatalf("focus after closing all overlays = %q, want Trigger", got)
			}
		})
	}
}

// A root-level Popover and a modal Drawer opened together must produce the same
// input routing across both declaration orders, determined by actual modal
// ownership and layer order rather than paint order of TrapFocus calls.
func TestRootPopoverAndModalDrawerMatchAcrossDeclarationOrders(t *testing.T) {
	runPair := func(t *testing.T, popLayer, drawerLayer uint16, popFirst bool) (popOpen, drawerOpen *bool, popClicks, drawerClicks, hostCalls *int, popScroll, drawerScroll *ui.Box, d *pageDriver) {
		t.Helper()
		po, do := false, false
		pc, dc, hc := 0, 0, 0
		var ps, ds ui.Box
		drawPopover := func(anchor ui.Box) {
			if !po {
				return
			}
			ui.Popover(anchor, &po, ui.PopoverSpec{
				Side: ui.PopoverBottom, Align: ui.Start, Width: 220, Layer: popLayer, Instant: true,
			}, func() {
				if ui.Button("PopAction").Clicked() {
					pc++
				}
				ps = ui.Scroll().FillWidth().Height(90).Shrink(0).Children(func() {
					ui.Slot().Height(600).Shrink(0)
				})
			})
		}
		drawDrawer := func() {
			if !do {
				return
			}
			ui.Drawer(&do, "Inspector", ui.DrawerSpec{
				Side: ui.DrawerRight, Size: 320, Layer: drawerLayer,
			}, func() {
				ui.Slot().Height(190).Shrink(0)
				if ui.Button("DrawerAction").Clicked() {
					dc++
				}
				ds = ui.Scroll().FillWidth().Height(120).Shrink(0).Children(func() {
					ui.Slot().Height(600).Shrink(0)
				})
			}, nil)
		}
		drv := openHostScrolledPage(t, ui.PageConfig{Theme: &pageTheme, View: func() {
			var anchor ui.Box
			ui.Row().FillWidth().Pad(16).Justify(ui.End).Gap(8).Children(func() {
				if ui.Button("Trigger").Clicked() {
					po, do = true, true
				}
				anchor = ui.Button("Anchor")
			})
			if popFirst {
				drawPopover(anchor)
				drawDrawer()
			} else {
				drawDrawer()
				drawPopover(anchor)
			}
		}}, func(page *ui.Page, event gfx.ScrollEvent) gfx.EventResult {
			hc++
			return page.RouteWheel(event)
		})
		drv.click("Trigger")
		if err := drv.driver.Advance(time.Second); err != nil {
			t.Fatal(err)
		}
		return &po, &do, &pc, &dc, &hc, &ps, &ds, drv
	}

	t.Run("Layer30PopoverAboveLayer15Drawer", func(t *testing.T) {
		for _, popFirst := range []bool{false, true} {
			name := "DrawerFirst"
			if popFirst {
				name = "PopoverFirst"
			}
			t.Run(name, func(t *testing.T) {
				popOpen, drawerOpen, popClicks, drawerClicks, hostCalls, popScroll, drawerScroll, d := runPair(t, 30, 15, popFirst)
				popHit := d.hit("PopAction")
				drawerHit := d.hit("DrawerAction")
				if popHit.Layer != 30 || drawerHit.Layer != 15 {
					t.Fatalf("layers = pop:%d drawer:%d, want 30/15", popHit.Layer, drawerHit.Layer)
				}
				if err := d.driver.Click(center(popHit.Bounds)); err != nil {
					t.Fatal(err)
				}
				if *popClicks != 1 || *drawerClicks != 0 {
					t.Fatalf("popover click = pop:%d drawer:%d, want 1/0", *popClicks, *drawerClicks)
				}
				// Wheel inside popover scrolls popover.
				px, py := center(popScroll.Rect())
				if err := d.driver.Scroll(gfx.ScrollEvent{X: px, Y: py, DeltaY: 40, Precise: true}); err != nil {
					t.Fatal(err)
				}
				d.repaint()
				if popScroll.ScrollState().Offset != 40 || drawerScroll.ScrollState().Offset != 0 || *hostCalls != 0 {
					t.Fatalf("popover wheel: pop=%v drawer=%v host=%d, want 40/0/0", popScroll.ScrollState().Offset, drawerScroll.ScrollState().Offset, *hostCalls)
				}
				// Wheel over drawer outside popover must not scroll the trapped-out drawer.
				dx, dy := center(drawerScroll.Rect())
				if err := d.driver.Scroll(gfx.ScrollEvent{X: dx, Y: dy, DeltaY: 40, Precise: true}); err != nil {
					t.Fatal(err)
				}
				d.repaint()
				if drawerScroll.ScrollState().Offset != 0 {
					t.Fatalf("drawer scrolled while layer-30 popover owned trap: %v", drawerScroll.ScrollState().Offset)
				}
				// First Escape closes popover and activates drawer.
				d.key(gfx.KeyEscape)
				if err := d.driver.Advance(time.Second); err != nil {
					t.Fatal(err)
				}
				if *popOpen || !*drawerOpen {
					t.Fatalf("after 1st Esc: popOpen=%v drawerOpen=%v, want false/true", *popOpen, *drawerOpen)
				}
				if got := d.Focused(); got != "DrawerAction" {
					t.Fatalf("focus after popover closed = %q, want DrawerAction", got)
				}
				if err := d.driver.Click(center(d.hit("DrawerAction").Bounds)); err != nil {
					t.Fatal(err)
				}
				if *drawerClicks != 1 {
					t.Fatalf("drawer clicks after popover closed = %d, want 1", *drawerClicks)
				}
				if err := d.driver.Scroll(gfx.ScrollEvent{X: dx, Y: dy, DeltaY: 32, Precise: true}); err != nil {
					t.Fatal(err)
				}
				d.repaint()
				if drawerScroll.ScrollState().Offset != 32 {
					t.Fatalf("drawer wheel after popover closed = %v, want 32", drawerScroll.ScrollState().Offset)
				}
				// Second Escape closes drawer and returns focus to Trigger.
				d.key(gfx.KeyEscape)
				if err := d.driver.Advance(time.Second); err != nil {
					t.Fatal(err)
				}
				if *drawerOpen {
					t.Fatal("after 2nd Esc: drawerOpen still true")
				}
				if got := d.Focused(); got != "Trigger" {
					t.Fatalf("focus after closing drawer = %q, want Trigger", got)
				}
			})
		}
	})

	t.Run("Layer12PopoverBelowLayer15Drawer", func(t *testing.T) {
		for _, popFirst := range []bool{false, true} {
			name := "DrawerFirst"
			if popFirst {
				name = "PopoverFirst"
			}
			t.Run(name, func(t *testing.T) {
				popOpen, drawerOpen, popClicks, drawerClicks, _, popScroll, drawerScroll, d := runPair(t, 12, 15, popFirst)
				if got := d.Focused(); got != "DrawerAction" {
					t.Fatalf("focus with layer-15 drawer above layer-12 popover = %q, want DrawerAction", got)
				}
				if err := d.driver.Click(center(d.hit("DrawerAction").Bounds)); err != nil {
					t.Fatal(err)
				}
				if *drawerClicks != 1 || *popClicks != 0 {
					t.Fatalf("clicks = pop:%d drawer:%d, want 0/1", *popClicks, *drawerClicks)
				}
				dx, dy := center(drawerScroll.Rect())
				if err := d.driver.Scroll(gfx.ScrollEvent{X: dx, Y: dy, DeltaY: 40, Precise: true}); err != nil {
					t.Fatal(err)
				}
				d.repaint()
				if drawerScroll.ScrollState().Offset != 40 || popScroll.ScrollState().Offset != 0 {
					t.Fatalf("drawer wheel: pop=%v drawer=%v, want 0/40", popScroll.ScrollState().Offset, drawerScroll.ScrollState().Offset)
				}
				d.key(gfx.KeyEscape)
				if err := d.driver.Advance(time.Second); err != nil {
					t.Fatal(err)
				}
				if *drawerOpen || !*popOpen {
					t.Fatalf("after 1st Esc: popOpen=%v drawerOpen=%v, want true/false", *popOpen, *drawerOpen)
				}
				d.key(gfx.KeyEscape)
				if err := d.driver.Advance(time.Second); err != nil {
					t.Fatal(err)
				}
				if *popOpen {
					t.Fatal("after 2nd Esc: popOpen still true")
				}
			})
		}
	})

	t.Run("EqualLayer15PopoverAndDrawerKeepLaterDeclared", func(t *testing.T) {
		for _, popFirst := range []bool{false, true} {
			name := "DrawerFirst"
			if popFirst {
				name = "PopoverFirst"
			}
			t.Run(name, func(t *testing.T) {
				popOpen, drawerOpen, popClicks, drawerClicks, _, popScroll, drawerScroll, d := runPair(t, 15, 15, popFirst)
				if popFirst {
					// Drawer declared later wins.
					if err := d.driver.Click(center(d.hit("DrawerAction").Bounds)); err != nil {
						t.Fatal(err)
					}
					if *drawerClicks != 1 || *popClicks != 0 {
						t.Fatalf("clicks = pop:%d drawer:%d, want 0/1", *popClicks, *drawerClicks)
					}
					dx, dy := center(drawerScroll.Rect())
					if err := d.driver.Scroll(gfx.ScrollEvent{X: dx, Y: dy, DeltaY: 40, Precise: true}); err != nil {
						t.Fatal(err)
					}
					d.repaint()
					if drawerScroll.ScrollState().Offset != 40 || popScroll.ScrollState().Offset != 0 {
						t.Fatalf("wheel: pop=%v drawer=%v, want 0/40", popScroll.ScrollState().Offset, drawerScroll.ScrollState().Offset)
					}
					d.key(gfx.KeyEscape)
					if *drawerOpen || !*popOpen {
						t.Fatalf("after Esc: popOpen=%v drawerOpen=%v, want true/false", *popOpen, *drawerOpen)
					}
				} else {
					// Popover declared later wins.
					if err := d.driver.Click(center(d.hit("PopAction").Bounds)); err != nil {
						t.Fatal(err)
					}
					if *popClicks != 1 || *drawerClicks != 0 {
						t.Fatalf("clicks = pop:%d drawer:%d, want 1/0", *popClicks, *drawerClicks)
					}
					px, py := center(popScroll.Rect())
					if err := d.driver.Scroll(gfx.ScrollEvent{X: px, Y: py, DeltaY: 40, Precise: true}); err != nil {
						t.Fatal(err)
					}
					d.repaint()
					if popScroll.ScrollState().Offset != 40 || drawerScroll.ScrollState().Offset != 0 {
						t.Fatalf("wheel: pop=%v drawer=%v, want 40/0", popScroll.ScrollState().Offset, drawerScroll.ScrollState().Offset)
					}
					d.key(gfx.KeyEscape)
					if *popOpen || !*drawerOpen {
						t.Fatalf("after Esc: popOpen=%v drawerOpen=%v, want false/true", *popOpen, *drawerOpen)
					}
				}
			})
		}
	})

	t.Run("SteadyWarmPaintAndRouteOverlayWheelAllocateNothing", func(t *testing.T) {
		popOpen, drawerOpen := true, true
		var popScroll ui.Box
		view := func() {
			var anchor ui.Box
			ui.Row().FillWidth().Pad(16).Justify(ui.End).Children(func() {
				anchor = ui.Button("Anchor")
			})
			ui.Popover(anchor, &popOpen, ui.PopoverSpec{
				Side: ui.PopoverBottom, Align: ui.Start, Width: 220, Layer: 30, Instant: true,
			}, func() {
				popScroll = ui.Scroll().FillWidth().Height(90).Shrink(0).Children(func() {
					ui.Slot().Height(600).Shrink(0)
				})
			})
			ui.Drawer(&drawerOpen, "Inspector", ui.DrawerSpec{
				Side: ui.DrawerRight, Size: 320, Layer: 15,
			}, func() {
				ui.Button("DrawerAction")
			}, nil)
		}
		page := ui.NewPage(ui.PageConfig{Root: "popover-drawer-alloc", Theme: &pageTheme, View: view})
		canvas := benchCanvas()
		drawPage(page, canvas, view)
		r := popScroll.Rect()
		inside := gfx.ScrollEvent{X: r.X + 10, Y: r.Y + 10, DeltaY: 1, Precise: true}
		if allocs := testing.AllocsPerRun(20, func() {
			drawPage(page, canvas, view)
			page.RouteOverlayWheel(inside)
		}); allocs != 0 {
			t.Fatalf("warm paint + RouteOverlayWheel allocated %v times", allocs)
		}
	})
}

// A Toast painted on ToastLayer must not steal Escape from an open modal Drawer,
// and an open ContextMenu inside a lower-layer modal Drawer must not hijack
// keyboard navigation while a higher-layer modal Drawer is active.
func TestToastAndLowerContextMenuRespectHigherModalDrawer(t *testing.T) {
	t.Run("ToastDoesNotStealEscape", func(t *testing.T) {
		drawerOpen := true
		var toaster ui.Toaster
		toaster.Show("Saved", "Changes written.", ui.ToastSuccess)
		d := openPage(t, func() {
			if drawerOpen {
				ui.Drawer(&drawerOpen, "Settings", ui.DrawerSpec{
					Side: ui.DrawerRight, Size: 300, Layer: 15,
				}, func() {
					ui.Button("Save")
				}, nil)
			}
			ui.Toasts(&toaster)
		})
		if err := d.driver.Advance(time.Second); err != nil {
			t.Fatal(err)
		}
		d.key(gfx.KeyEscape)
		if drawerOpen {
			t.Fatal("Escape did not close modal drawer while toast was visible")
		}
	})

	t.Run("LowerContextMenuDoesNotHijackKeys", func(t *testing.T) {
		lowOpen, topOpen, menuOpen := true, true, true
		d := openPage(t, func() {
			if lowOpen {
				ui.Drawer(&lowOpen, "Low", ui.DrawerSpec{
					Side: ui.DrawerRight, Size: 320, Layer: 15,
				}, func() {
					target := ui.Button("Target")
					ui.ContextMenuAt(target, &menuOpen, gfx.Point{X: 200, Y: 100}, func(m *ui.MenuItems) {
						m.Item("MenuOne")
						m.Item("MenuTwo")
					})
				}, nil)
			}
			if topOpen {
				ui.Drawer(&topOpen, "Top", ui.DrawerSpec{
					Side: ui.DrawerRight, Size: 320, Layer: 30,
				}, func() {
					ui.Button("TopAction")
				}, nil)
			}
		})
		if err := d.driver.Advance(time.Second); err != nil {
			t.Fatal(err)
		}
		if got := d.Focused(); got != "TopAction" {
			t.Fatalf("initial focus = %q, want TopAction", got)
		}
		d.key(gfx.KeyDown)
		if got := d.Focused(); got != "TopAction" {
			t.Fatalf("Down key hijacked by lower-layer ContextMenu: focus = %q, want TopAction", got)
		}
		d.key(gfx.KeyEscape)
		if topOpen || !lowOpen || !menuOpen {
			t.Fatalf("first Esc: topOpen=%v lowOpen=%v menuOpen=%v, want false/true/true", topOpen, lowOpen, menuOpen)
		}
	})
}

// A higher-layer NonModal Drawer (30) covering a lower-layer modal Drawer (15)
// must take clicks, occlude covered lower buttons, scroll its own content at the
// overlapping point, and dismiss first on Escape across both declaration orders,
// while keeping NonModal's rule of not taking over keyboard focus.
func TestHigherNonModalDrawerCoversLowerModalDrawer(t *testing.T) {
	t.Run("OverlappingButtonWheelEscapeAndKeyboardAcrossOrders", func(t *testing.T) {
		for _, nonModalFirst := range []bool{false, true} {
			name := "ModalFirst"
			if nonModalFirst {
				name = "NonModalFirst"
			}
			t.Run(name, func(t *testing.T) {
				modalOpen, nonModalOpen := false, false
				pageClicks, modalClicks, nonModalClicks, hostWheels := 0, 0, 0, 0
				var modalScroll, nonModalScroll ui.Box

				drawModal := func() {
					if !modalOpen {
						return
					}
					ui.Drawer(&modalOpen, "ModalLower", ui.DrawerSpec{
						Side: ui.DrawerRight, Size: 320, Layer: 15,
					}, func() {
						if ui.Button("BottomAction").FillWidth().Height(40).Clicked() {
							modalClicks++
						}
						modalScroll = ui.Scroll().FillWidth().Height(140).Shrink(0).Children(func() {
							ui.Slot().Height(600).Shrink(0)
						})
					}, nil)
				}
				drawNonModal := func() {
					if !nonModalOpen {
						return
					}
					ui.Drawer(&nonModalOpen, "NonModalTop", ui.DrawerSpec{
						Side: ui.DrawerRight, Size: 320, Layer: 30,
						NonModal: true, NoBackdrop: true, NoDismissOnOutside: true,
					}, func() {
						if ui.Button("TopAction").FillWidth().Height(40).Clicked() {
							nonModalClicks++
						}
						nonModalScroll = ui.Scroll().FillWidth().Height(140).Shrink(0).Children(func() {
							ui.Slot().Height(600).Shrink(0)
						})
					}, nil)
				}

				d := openHostScrolledPage(t, ui.PageConfig{Theme: &pageTheme, View: func() {
					ui.Row().Pad(16).Gap(8).Children(func() {
						if ui.Button("OpenBoth").Clicked() {
							modalOpen, nonModalOpen = true, true
						}
						if ui.Button("PageAction").Clicked() {
							pageClicks++
						}
					})
					if nonModalFirst {
						drawNonModal()
						drawModal()
					} else {
						drawModal()
						drawNonModal()
					}
				}}, func(page *ui.Page, event gfx.ScrollEvent) gfx.EventResult {
					hostWheels++
					return page.RouteWheel(event)
				})

				d.click("OpenBoth")
				if err := d.driver.Advance(time.Second); err != nil {
					t.Fatal(err)
				}

				// NonModal does not hijack keyboard focus from the lower modal drawer,
				// and Tab cycles strictly inside the lower modal drawer.
				if got := d.Focused(); got != "BottomAction" {
					t.Fatalf("initial focus = %q, want BottomAction (NonModal must not hijack keyboard)", got)
				}
				d.key(gfx.KeyTab)
				if got := d.Focused(); got != "Close drawer" {
					t.Fatalf("1st Tab inside lower modal drawer = %q, want \"Close drawer\"", got)
				}
				d.key(gfx.KeyTab)
				if got := d.Focused(); got != "BottomAction" {
					t.Fatalf("2nd Tab inside lower modal drawer = %q, want \"BottomAction\"", got)
				}

				// Verify TopAction truly overlaps and visually covers BottomAction.
				topBounds := d.hit("TopAction").Bounds
				bottomBounds := d.hit("BottomAction").Bounds
				ox0, oy0 := max(topBounds.X, bottomBounds.X), max(topBounds.Y, bottomBounds.Y)
				ox1, oy1 := min(topBounds.X+topBounds.Width, bottomBounds.X+bottomBounds.Width), min(topBounds.Y+topBounds.Height, bottomBounds.Y+bottomBounds.Height)
				if ox1 <= ox0 || oy1 <= oy0 {
					t.Fatalf("TopAction %+v does not overlap BottomAction %+v", topBounds, bottomBounds)
				}
				cx, cy := (ox0+ox1)/2, (oy0+oy1)/2

				// Clicking the visible overlapping TopAction triggers TopAction, never BottomAction.
				if err := d.driver.Click(cx, cy); err != nil {
					t.Fatal(err)
				}
				if nonModalClicks != 1 || modalClicks != 0 {
					t.Fatalf("overlapping click: top=%d bottom=%d, want 1/0", nonModalClicks, modalClicks)
				}

				// Scrolling at the overlapping scroll area scrolls the top NonModal drawer.
				topRect, bottomRect := nonModalScroll.Rect(), modalScroll.Rect()
				sx0, sy0 := max(topRect.X, bottomRect.X), max(topRect.Y, bottomRect.Y)
				sx1, sy1 := min(topRect.X+topRect.Width, bottomRect.X+bottomRect.Width), min(topRect.Y+topRect.Height, bottomRect.Y+bottomRect.Height)
				if sx1 <= sx0 || sy1 <= sy0 {
					t.Fatalf("top scroll %+v does not overlap bottom scroll %+v", topRect, bottomRect)
				}
				wx, wy := (sx0+sx1)/2, (sy0+sy1)/2
				if err := d.driver.Scroll(gfx.ScrollEvent{X: wx, Y: wy, DeltaY: 44, Precise: true}); err != nil {
					t.Fatal(err)
				}
				d.repaint()
				if nonModalScroll.ScrollState().Offset != 44 || modalScroll.ScrollState().Offset != 0 || hostWheels != 0 {
					t.Fatalf("overlapping wheel: top=%v bottom=%v host=%d, want 44/0/0",
						nonModalScroll.ScrollState().Offset, modalScroll.ScrollState().Offset, hostWheels)
				}

				// First Escape closes the layer-30 NonModal drawer, keeping layer-15 modal open.
				d.key(gfx.KeyEscape)
				if err := d.driver.Advance(time.Second); err != nil {
					t.Fatal(err)
				}
				if nonModalOpen || !modalOpen {
					t.Fatalf("after 1st Esc: top=%v bottom=%v, want false/true", nonModalOpen, modalOpen)
				}

				// Now clicking and scrolling at the same coordinates reach the layer-15 modal drawer.
				if err := d.driver.Click(cx, cy); err != nil {
					t.Fatal(err)
				}
				if modalClicks != 1 || nonModalClicks != 1 {
					t.Fatalf("click after top closed: top=%d bottom=%d, want 1/1", nonModalClicks, modalClicks)
				}
				if err := d.driver.Scroll(gfx.ScrollEvent{X: wx, Y: wy, DeltaY: 36, Precise: true}); err != nil {
					t.Fatal(err)
				}
				d.repaint()
				if modalScroll.ScrollState().Offset != 36 {
					t.Fatalf("bottom wheel after top closed = %v, want 36", modalScroll.ScrollState().Offset)
				}

				// Second Escape closes the layer-15 modal drawer and restores focus to OpenBoth.
				d.key(gfx.KeyEscape)
				if err := d.driver.Advance(time.Second); err != nil {
					t.Fatal(err)
				}
				if modalOpen || pageClicks != 0 {
					t.Fatalf("after 2nd Esc: modalOpen=%v pageClicks=%d, want false/0", modalOpen, pageClicks)
				}
				if got := d.Focused(); got != "OpenBoth" {
					t.Fatalf("restored focus = %q, want OpenBoth", got)
				}
			})
		}
	})

	t.Run("OpaqueNonModalPanelBlocksCoveredModalButtonAndOpenSelectSubOverlay", func(t *testing.T) {
		modalOpen, nonModalOpen := true, false
		choice := ""
		options := []string{"One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine", "Ten"}
		modalClicks, topClicks := 0, 0
		var topScroll ui.Box

		d := openPage(t, func() {
			if modalOpen {
				ui.Drawer(&modalOpen, "ModalWithSelect", ui.DrawerSpec{
					Side: ui.DrawerRight, Size: 320, Layer: 15,
				}, func() {
					ui.Select(&choice, options, nil).Placeholder("Pick").Width(160).ListMaxHeight(100)
					if ui.Button("CoveredAction").FillWidth().Height(44).Clicked() {
						modalClicks++
					}
				}, nil)
			}
			if nonModalOpen {
				ui.Drawer(&nonModalOpen, "OverlayInspector", ui.DrawerSpec{
					Side: ui.DrawerRight, Size: 320, Layer: 30,
					NonModal: true, NoBackdrop: true, NoDismissOnOutside: true,
				}, func() {
					// Blank spacer sits directly over CoveredAction/Select in the lower modal;
					// pressing that blank area must be absorbed by the NonModal panel, not punch through.
					ui.Slot().FillWidth().Height(140)
					if ui.Button("InspectorAction").Clicked() {
						topClicks++
					}
					topScroll = ui.Scroll().FillWidth().Height(100).Shrink(0).Children(func() {
						ui.Slot().Height(400).Shrink(0)
					})
				}, nil)
			}
		})
		if err := d.driver.Advance(time.Second); err != nil {
			t.Fatal(err)
		}

		var selectTrigger gfx.Hit
		for _, hit := range d.driver.Snapshot().Hits {
			if hit.Role == gfx.RoleCombobox {
				selectTrigger = hit
				break
			}
		}
		if selectTrigger.Role != gfx.RoleCombobox {
			t.Fatal("missing Select trigger inside modal drawer")
		}
		if err := d.driver.Click(center(selectTrigger.Bounds)); err != nil {
			t.Fatal(err)
		}
		d.repaint()
		visibleOptions := func() []string {
			var out []string
			for _, hit := range d.driver.Snapshot().Hits {
				if hit.Role == gfx.RoleOption && !hit.IsLabel {
					out = append(out, hit.Label)
				}
			}
			return out
		}
		beforeOpts := visibleOptions()
		if len(beforeOpts) == 0 {
			t.Fatal("Select inside modal drawer did not open")
		}
		coveredBounds := d.hit("CoveredAction").Bounds

		// Open the layer-30 NonModal drawer on top while Select remains open and focused.
		nonModalOpen = true
		d.repaint()
		if err := d.driver.Advance(time.Second); err != nil {
			t.Fatal(err)
		}

		// Pressing blank space on the layer-30 NonModal panel directly over CoveredAction
		// neither clicks CoveredAction nor dismisses the covered Select.
		if err := d.driver.Click(center(coveredBounds)); err != nil {
			t.Fatal(err)
		}
		if modalClicks != 0 || len(visibleOptions()) == 0 || !nonModalOpen {
			t.Fatalf("blank panel press punched through: modalClicks=%d selectOpts=%d nonModalOpen=%v",
				modalClicks, len(visibleOptions()), nonModalOpen)
		}

		// Wheel over the layer-30 NonModal scroll area scrolls it rather than the covered Select.
		tx, ty := center(topScroll.Rect())
		if err := d.driver.Scroll(gfx.ScrollEvent{X: tx, Y: ty, DeltaY: 48, Precise: true}); err != nil {
			t.Fatal(err)
		}
		d.repaint()
		if afterOpts := visibleOptions(); topScroll.ScrollState().Offset != 48 || len(afterOpts) == 0 || afterOpts[0] != beforeOpts[0] {
			t.Fatalf("wheel over layer-30 NonModal: topOffset=%v opts=%v->%v, want 48 and unchanged Select",
				topScroll.ScrollState().Offset, beforeOpts, afterOpts)
		}

		// Escape order: 1st closes layer-30 NonModal (even though keyboard focus stayed in Select!),
		// 2nd closes layer-16 Select, 3rd closes layer-15 Modal Drawer.
		d.key(gfx.KeyEscape)
		if err := d.driver.Advance(time.Second); err != nil {
			t.Fatal(err)
		}
		if nonModalOpen || len(visibleOptions()) == 0 || !modalOpen {
			t.Fatalf("1st Esc: nonModal=%v selectOpts=%d modal=%v, want false/>0/true",
				nonModalOpen, len(visibleOptions()), modalOpen)
		}
		d.key(gfx.KeyEscape)
		if len(visibleOptions()) != 0 || !modalOpen {
			t.Fatalf("2nd Esc: selectOpts=%d modal=%v, want 0/true", len(visibleOptions()), modalOpen)
		}
		d.key(gfx.KeyEscape)
		if err := d.driver.Advance(time.Second); err != nil {
			t.Fatal(err)
		}
		if modalOpen {
			t.Fatal("3rd Esc: modalOpen still true")
		}
	})

	t.Run("EqualExplicitLayerObeysDeclarationOrderAcrossHitWheelEscapeAndFocus", func(t *testing.T) {
		modalOpen, nonModalOpen := true, true
		modalClicks, nonModalClicks := 0, 0
		var modalScroll, nonModalScroll ui.Box

		d := openPage(t, func() {
			if modalOpen {
				ui.Drawer(&modalOpen, "Modal15", ui.DrawerSpec{
					Side: ui.DrawerRight, Size: 320, Layer: 15,
				}, func() {
					if ui.Button("ModalBtn").FillWidth().Height(40).Clicked() {
						modalClicks++
					}
					modalScroll = ui.Scroll().FillWidth().Height(120).Shrink(0).Children(func() {
						ui.Slot().Height(480).Shrink(0)
					})
				}, nil)
			}
			if nonModalOpen {
				ui.Drawer(&nonModalOpen, "NonModal15", ui.DrawerSpec{
					Side: ui.DrawerRight, Size: 320, Layer: 15,
					NonModal: true, NoBackdrop: true, NoDismissOnOutside: true,
				}, func() {
					if ui.Button("NonModalBtn").FillWidth().Height(40).Clicked() {
						nonModalClicks++
					}
					nonModalScroll = ui.Scroll().FillWidth().Height(120).Shrink(0).Children(func() {
						ui.Slot().Height(480).Shrink(0)
					})
				}, nil)
			}
		})
		if err := d.driver.Advance(time.Second); err != nil {
			t.Fatal(err)
		}
		if got := d.Focused(); got != "ModalBtn" {
			t.Fatalf("initial focus = %q, want ModalBtn", got)
		}
		topBtn := d.hit("NonModalBtn").Bounds
		if err := d.driver.Click(center(topBtn)); err != nil {
			t.Fatal(err)
		}
		if nonModalClicks != 1 || modalClicks != 0 {
			t.Fatalf("same-layer later NonModal click: nonModal=%d modal=%d, want 1/0", nonModalClicks, modalClicks)
		}
		wx, wy := center(nonModalScroll.Rect())
		if err := d.driver.Scroll(gfx.ScrollEvent{X: wx, Y: wy, DeltaY: 40, Precise: true}); err != nil {
			t.Fatal(err)
		}
		d.repaint()
		if nonModalScroll.ScrollState().Offset != 40 || modalScroll.ScrollState().Offset != 0 {
			t.Fatalf("same-layer later NonModal wheel: nonModal=%v modal=%v, want 40/0",
				nonModalScroll.ScrollState().Offset, modalScroll.ScrollState().Offset)
		}
		d.key(gfx.KeyEscape)
		if err := d.driver.Advance(time.Second); err != nil {
			t.Fatal(err)
		}
		if nonModalOpen || !modalOpen {
			t.Fatalf("1st Esc on same-layer later NonModal: nonModal=%v modal=%v, want false/true", nonModalOpen, modalOpen)
		}
	})
}

// Opening a Live(true) ColorPicker (which is non-modal) and then opening a
// normal root-level Popover must not promote the Popover into a modal focus
// trap: Tab must continue reaching background page controls.
func TestLiveColorPickerWithRootPopoverKeepsPageTabReachable(t *testing.T) {
	for _, popFirst := range []bool{false, true} {
		name := "PickerDeclaredFirst"
		if popFirst {
			name = "PopoverDeclaredFirst"
		}
		t.Run(name, func(t *testing.T) {
			var picker ui.ColorPickerState
			color := gfx.RGB(59, 130, 246)
			popOpen := false

			d := openPage(t, func() {
				var anchor ui.Box
				ui.Row().Pad(16).Gap(8).Children(func() {
					ui.Button("BeforePage")
					anchor = ui.Button("OpenPop")
					if anchor.Clicked() {
						popOpen = true
					}
				})
				drawPop := func() {
					if !popOpen {
						return
					}
					ui.Popover(anchor, &popOpen, ui.PopoverSpec{
						Side: ui.PopoverBottom, Align: ui.Start, Width: 220, Instant: true,
						InitialFocusID: gfx.ID{},
					}, func() {
						ui.Button("PopButton")
					})
				}
				drawPickerRow := func() {
					ui.Row().Pad(16).Gap(8).Children(func() {
						ui.ColorPicker(&picker, &color, "Accent").Live(true)
						ui.Button("AfterPage")
					})
				}
				if popFirst {
					drawPop()
					drawPickerRow()
				} else {
					drawPickerRow()
					drawPop()
				}
			})

			// 1. Open Live(true) ColorPicker first, then Tab to OpenPop and press Enter
			// so the root Popover opens while Live ColorPicker remains open.
			d.click("Accent")
			if !picker.Open() {
				t.Fatal("Live ColorPicker did not open")
			}
			for range 10 {
				if d.Focused() == "OpenPop" {
					break
				}
				d.key(gfx.KeyTab)
			}
			if got := d.Focused(); got != "OpenPop" {
				t.Fatalf("could not Tab to OpenPop with Live ColorPicker open; focused = %q", got)
			}
			d.key(gfx.KeyEnter)
			if !picker.Open() || !popOpen {
				t.Fatalf("both overlays must be open: picker=%v pop=%v", picker.Open(), popOpen)
			}

			// 2. Tab must traverse into PopButton and back out to background controls
			// (BeforePage, OpenPop, AfterPage), never getting locked inside Popover.
			visited := map[string]bool{d.Focused(): true}
			reachedPop, reachedPageAfterPop := false, false
			for range 14 {
				d.key(gfx.KeyTab)
				cur := d.Focused()
				visited[cur] = true
				if cur == "PopButton" {
					reachedPop = true
				} else if reachedPop && (cur == "BeforePage" || cur == "AfterPage" || cur == "OpenPop") {
					reachedPageAfterPop = true
				}
			}
			if !reachedPop || !reachedPageAfterPop {
				t.Fatalf("Tab locked or missed popover/page: reachedPop=%v reachedPageAfterPop=%v visited=%v",
					reachedPop, reachedPageAfterPop, visited)
			}
			for _, want := range []string{"BeforePage", "OpenPop", "PopButton", "AfterPage"} {
				if !visited[want] {
					t.Fatalf("Tab traversal missed %q; visited=%v", want, visited)
				}
			}
		})
	}
}
