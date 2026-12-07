package ui_test

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

// A busy button delivers no press, so work cannot be started twice, and is not
// dimmed as a Disabled one is.
func TestLoadingButtonDeliversNoPress(t *testing.T) {
	loading, clicks := false, 0
	d := openPage(t, func(c ui.C) {
		if ui.Button(c, "Connect").Loading(loading).Clicked() {
			clicks++
		}
	})
	d.click("Connect")
	if clicks != 1 {
		t.Fatalf("clicks = %d after a press on an idle button, want 1", clicks)
	}
	loading = true
	d.repaint()
	d.click("Connect")
	if clicks != 1 {
		t.Fatalf("clicks = %d after a press on a busy button, want it still 1", clicks)
	}
	if d.hit("Connect").Disabled {
		t.Fatal("a busy button is announced as disabled")
	}
}

// The spinner stands in the icon's place, or before the label when there is no
// icon, so the busy button is wider than the idle one by an icon.
func TestLoadingButtonPaintsASpinnerAndHoldsRoomForIt(t *testing.T) {
	width := func(loading bool) (float32, int) {
		var box ui.Box
		d := openPage(t, func(c ui.C) { box = ui.Button(c, "Connect").Loading(loading) })
		return box.Rect().Width, len(d.driver.Snapshot().Primitives)
	}
	idleWidth, idlePrimitives := width(false)
	busyWidth, busyPrimitives := width(true)
	if busyWidth <= idleWidth {
		t.Fatalf("busy width %v is not above idle width %v", busyWidth, idleWidth)
	}
	if busyPrimitives <= idlePrimitives {
		t.Fatalf("a busy button paints %d primitives, an idle one %d; want the spinner's spokes in addition", busyPrimitives, idlePrimitives)
	}
}

func TestLoadingButtonRepaintsWithoutAllocating(t *testing.T) {
	d := openPage(t, func(c ui.C) { ui.Button(c, "Connect").Loading(true) })
	d.repaint()
	d.repaint()
	if allocs := testing.AllocsPerRun(100, d.repaint); allocs != 0 {
		t.Fatalf("%v allocations a repaint", allocs)
	}
}

// A busy switch does not flip its bound value, keeps its look, and paints the
// spinner on its thumb.
func TestLoadingSwitchHoldsItsValueAndSpins(t *testing.T) {
	on, loading := false, false
	d := openPage(t, func(c ui.C) { ui.Switch(c, &on, "Forwarding").Loading(loading) })
	idle := len(d.driver.Snapshot().Primitives)
	d.click("Forwarding")
	if !on {
		t.Fatal("an idle switch did not flip")
	}
	loading = true
	d.repaint()
	if busy := len(d.driver.Snapshot().Primitives); busy <= idle {
		t.Fatalf("a busy switch paints %d primitives, an idle one %d; want the spinner's spokes in addition", busy, idle)
	}
	d.click("Forwarding")
	if !on {
		t.Fatal("a press on a busy switch flipped its value")
	}
	if d.hit("Forwarding").Disabled {
		t.Fatal("a busy switch is announced as disabled")
	}
}

func TestLoadingSwitchRepaintsWithoutAllocating(t *testing.T) {
	on := true
	d := openPage(t, func(c ui.C) { ui.Switch(c, &on, "Forwarding").Loading(true) })
	d.repaint()
	d.repaint()
	if allocs := testing.AllocsPerRun(100, d.repaint); allocs != 0 {
		t.Fatalf("%v allocations a repaint", allocs)
	}
}

func TestLoadingControlsRestInInactiveWindow(t *testing.T) {
	on := true
	page := ui.NewPage(ui.PageConfig{
		View: func(c ui.C) {
			ui.Column(c).Children(func() {
				ui.Switch(c, &on, "Forwarding").Loading(true)
				ui.Button(c, "Connect").Loading(true)
				ui.Spinner(c)
			})
		},
	})
	var canvas gfx.Canvas
	size := gfx.Size{Width: 320, Height: 200}

	canvas.BeginFrame()
	page.Paint(&canvas, size)
	canvas.EndFrame()
	if _, scheduled := canvas.NextFrame(); !scheduled {
		t.Fatal("loading controls in active window did not schedule a frame")
	}

	canvas.SetWindowActive(false)
	canvas.Reset()
	canvas.BeginFrame()
	page.Paint(&canvas, size)
	canvas.EndFrame()
	if _, scheduled := canvas.NextFrame(); scheduled {
		t.Fatal("loading controls in inactive window still scheduled a frame")
	}
	var switchHit gfx.Hit
	var found bool
	for _, hit := range canvas.Hits() {
		if hit.Label == "Forwarding" && hit.Role == gfx.RoleSwitch {
			switchHit, found = hit, true
			break
		}
	}
	if !found || switchHit.Disabled || !switchHit.SkipTab {
		t.Fatalf("inactive loading switch hit = %+v (found=%v), want loading non-tabbable switch", switchHit, found)
	}

	canvas.SetWindowActive(true)
	canvas.Reset()
	canvas.BeginFrame()
	page.Paint(&canvas, size)
	canvas.EndFrame()
	if _, scheduled := canvas.NextFrame(); !scheduled {
		t.Fatal("loading controls did not resume scheduling frames when window became active")
	}
}
