package desktop_test

import (
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"
)

func TestControlPinchRoutingAndFallback(t *testing.T) {
	var controlEvents []gfx.PinchEvent
	var hostEvents []gfx.PinchEvent
	handlePinch := true
	showPart := true

	var handlers ui.Handlers
	handlers = ui.Handlers{
		Pinch: func(event gfx.PinchEvent) gfx.EventResult {
			controlEvents = append(controlEvents, event)
			return gfx.EventResult{Handled: handlePinch, Repaint: true}
		},
	}

	page := ui.NewPage(ui.PageConfig{
		View: func() {
			ui.Column().Gap(0).Fill().Children(func() {
				ui.Control("Canvas", &handlers).Size(200, 120).Draw(func(ctx *ui.DrawContext) {
					if showPart {
						ctx.Canvas.Hit(handlers.Parts().At(0), gfx.Rect{X: ctx.Rect.X + 20, Y: ctx.Rect.Y + 20, Width: 60, Height: 40})
					}
				})
				ui.Spacer().Grow(1)
			})
		},
	})

	config := desktop.Configure(page, app.Config{
		Width:  320,
		Height: 240,
		OnPinch: func(event gfx.PinchEvent) gfx.EventResult {
			hostEvents = append(hostEvents, event)
			return gfx.EventResult{Handled: true}
		},
	})
	var canvas gfx.Canvas
	driver, err := app.NewDriver(config, &canvas)
	if err != nil {
		t.Fatalf("NewDriver: %v", err)
	}
	defer driver.Close()

	// Aimed at the control itself, Handled: true at PinchBegin locks the control
	// for the entire gesture — even when the midpoint drifts outside the control
	// or a later phase returns Handled: false.
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchBegin, X: 120, Y: 60, Scale: 1, Delta: 1}); err != nil {
		t.Fatalf("Pinch begin: %v", err)
	}
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchChange, X: 280, Y: 210, Scale: 1.5, Delta: 1.5}); err != nil {
		t.Fatalf("Pinch change outside control: %v", err)
	}
	handlePinch = false
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchEnd, X: 280, Y: 210, Scale: 1.5, Delta: 1}); err != nil {
		t.Fatalf("Pinch end: %v", err)
	}
	if len(controlEvents) != 3 || len(hostEvents) != 0 {
		t.Fatalf("locked control pinch: control=%d host=%d, want 3 and 0", len(controlEvents), len(hostEvents))
	}
	if controlEvents[1].X != 280 || controlEvents[1].Y != 210 || controlEvents[1].Scale != 1.5 || controlEvents[2].Phase != gfx.PinchEnd {
		t.Fatalf("unexpected control events: %+v", controlEvents)
	}

	// Starting on a Part inside handlers.Parts() locks that Part target even if
	// the Part itself is culled mid-zoom while the owning Control remains mounted.
	controlEvents = controlEvents[:0]
	handlePinch = true
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchBegin, X: 40, Y: 35, Scale: 1, Delta: 1}); err != nil {
		t.Fatalf("Pinch part begin: %v", err)
	}
	showPart = false
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchChange, X: 260, Y: 200, Scale: 2, Delta: 2}); err != nil {
		t.Fatalf("Pinch part change: %v", err)
	}
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchEnd, X: 260, Y: 200, Scale: 2, Delta: 1}); err != nil {
		t.Fatalf("Pinch part end: %v", err)
	}
	if len(controlEvents) != 3 || len(hostEvents) != 0 {
		t.Fatalf("part pinch: control=%d host=%d, want 3 and 0", len(controlEvents), len(hostEvents))
	}
	for i, ev := range controlEvents {
		partIndex, ok := ev.Target.In(handlers.Parts())
		if !ok || partIndex != 0 {
			t.Fatalf("event[%d] part target = %v (index %d, ok %v), want part 0", i, ev.Target, partIndex, ok)
		}
	}

	// Declining PinchBegin (Handled: false) hands the whole gesture to Config.OnPinch,
	// even if the control would have handled later phases or the center stays inside it.
	controlEvents = controlEvents[:0]
	hostEvents = hostEvents[:0]
	handlePinch = false
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchBegin, X: 120, Y: 60, Scale: 1, Delta: 1}); err != nil {
		t.Fatalf("Pinch declined begin: %v", err)
	}
	handlePinch = true
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchChange, X: 120, Y: 60, Scale: 1.4, Delta: 1.4}); err != nil {
		t.Fatalf("Pinch declined change: %v", err)
	}
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchEnd, X: 120, Y: 60, Scale: 1.4, Delta: 1}); err != nil {
		t.Fatalf("Pinch declined end: %v", err)
	}
	if len(controlEvents) != 1 || len(hostEvents) != 3 {
		t.Fatalf("declined begin: control=%d host=%d, want 1 (Begin probe) and 3 (Begin/Change/End)", len(controlEvents), len(hostEvents))
	}
	if hostEvents[0].Phase != gfx.PinchBegin || hostEvents[1].Phase != gfx.PinchChange || hostEvents[2].Phase != gfx.PinchEnd {
		t.Fatalf("unexpected host phases: %+v", hostEvents)
	}

	// Aimed outside the control at PinchBegin locks the host even if the center
	// later crosses into the control.
	controlEvents = controlEvents[:0]
	hostEvents = hostEvents[:0]
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchBegin, X: 260, Y: 200, Scale: 1, Delta: 1}); err != nil {
		t.Fatalf("Pinch outside begin: %v", err)
	}
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchChange, X: 100, Y: 50, Scale: 1.3, Delta: 1.3}); err != nil {
		t.Fatalf("Pinch outside->inside change: %v", err)
	}
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchEnd, X: 100, Y: 50, Scale: 1.3, Delta: 1}); err != nil {
		t.Fatalf("Pinch outside->inside end: %v", err)
	}
	if len(controlEvents) != 0 || len(hostEvents) != 3 {
		t.Fatalf("outside->inside pinch: control=%d host=%d, want 0 and 3", len(controlEvents), len(hostEvents))
	}
}

func TestPinchAcrossSiblingControlsLayoutChangeAndRecipientDisappearance(t *testing.T) {
	var leftEvents, rightEvents, replacementEvents, hostEvents []gfx.PinchEvent
	leftPinching, rightPinching := false, false
	showLeft := true
	showReplacement := false
	leftWidth := float32(160)

	left := ui.Handlers{
		Pinch: func(event gfx.PinchEvent) gfx.EventResult {
			leftEvents = append(leftEvents, event)
			switch event.Phase {
			case gfx.PinchBegin:
				leftPinching = true
			case gfx.PinchEnd:
				leftPinching = false
			}
			return gfx.EventResult{Handled: true, Repaint: true}
		},
	}
	right := ui.Handlers{
		Pinch: func(event gfx.PinchEvent) gfx.EventResult {
			rightEvents = append(rightEvents, event)
			switch event.Phase {
			case gfx.PinchBegin:
				rightPinching = true
			case gfx.PinchEnd:
				rightPinching = false
			}
			return gfx.EventResult{Handled: true, Repaint: true}
		},
	}
	replacement := ui.Handlers{
		Pinch: func(event gfx.PinchEvent) gfx.EventResult {
			replacementEvents = append(replacementEvents, event)
			return gfx.EventResult{Handled: true, Repaint: true}
		},
	}

	page := ui.NewPage(ui.PageConfig{
		View: func() {
			ui.Row().Gap(0).Fill().Children(func() {
				if showLeft {
					ui.Key("left")
					ui.Control("Left", &left).Width(leftWidth).FillHeight()
				} else if showReplacement {
					ui.Control("Replacement", &replacement).Width(leftWidth).FillHeight()
				}
				ui.Key("right")
				ui.Control("Right", &right).Grow(1).FillHeight()
			})
		},
	})

	config := desktop.Configure(page, app.Config{
		Width:  320,
		Height: 200,
		OnPinch: func(event gfx.PinchEvent) gfx.EventResult {
			hostEvents = append(hostEvents, event)
			return gfx.EventResult{Handled: true}
		},
	})
	var canvas gfx.Canvas
	driver, err := app.NewDriver(config, &canvas)
	if err != nil {
		t.Fatalf("NewDriver: %v", err)
	}
	defer driver.Close()

	// 1. Cross-boundary: Begin on Left (X=80), cross into Right (X=240), End on Right (X=260).
	// Left receives the full Begin -> Change -> End sequence and clears leftPinching;
	// Right and Host receive nothing.
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchBegin, X: 80, Y: 100, Scale: 1, Delta: 1}); err != nil {
		t.Fatal(err)
	}
	if !leftPinching {
		t.Fatal("leftPinching not set on PinchBegin")
	}
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchChange, X: 240, Y: 100, Scale: 1.6, Delta: 1.6}); err != nil {
		t.Fatal(err)
	}
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchEnd, X: 260, Y: 110, Scale: 1.6, Delta: 1}); err != nil {
		t.Fatal(err)
	}
	if leftPinching || rightPinching {
		t.Fatalf("stuck pinch state after cross-boundary: left=%v right=%v", leftPinching, rightPinching)
	}
	if len(leftEvents) != 3 || len(rightEvents) != 0 || len(hostEvents) != 0 {
		t.Fatalf("cross-boundary counts: left=%d right=%d host=%d, want 3/0/0", len(leftEvents), len(rightEvents), len(hostEvents))
	}
	if leftEvents[1].X != 240 || leftEvents[1].Scale != 1.6 || leftEvents[2].X != 260 || leftEvents[2].Phase != gfx.PinchEnd {
		t.Fatalf("cross-boundary leftEvents = %+v", leftEvents)
	}

	// 2. Layout change mid-gesture: Left shrinks from 160px to 40px so stationary
	// midpoint (X=120) now lies inside Right. Left still receives Change and End.
	leftEvents = leftEvents[:0]
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchBegin, X: 120, Y: 100, Scale: 1, Delta: 1}); err != nil {
		t.Fatal(err)
	}
	leftWidth = 40
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchChange, X: 120, Y: 100, Scale: 1.25, Delta: 1.25}); err != nil {
		t.Fatal(err)
	}
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchChange, X: 120, Y: 100, Scale: 1.5, Delta: 1.2}); err != nil {
		t.Fatal(err)
	}
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchEnd, X: 120, Y: 100, Scale: 1.5, Delta: 1}); err != nil {
		t.Fatal(err)
	}
	if leftPinching || len(leftEvents) != 4 || len(rightEvents) != 0 || len(hostEvents) != 0 {
		t.Fatalf("layout-change counts: leftPinching=%v left=%d right=%d host=%d, want false/4/0/0",
			leftPinching, len(leftEvents), len(rightEvents), len(hostEvents))
	}

	// 3. Recipient disappears mid-gesture: Left (currently 0..40) unmounts after
	// Change 1, and Replacement + Right now occupy X=20. Remaining Change 2 and
	// End of that gesture must not leak to Left, Replacement, Right, or Host; the
	// next Begin at X=20 routes cleanly to Replacement.
	leftWidth = 160
	leftEvents = leftEvents[:0]
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchBegin, X: 20, Y: 100, Scale: 1, Delta: 1}); err != nil {
		t.Fatal(err)
	}
	showLeft = false
	showReplacement = true
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchChange, X: 20, Y: 100, Scale: 1.3, Delta: 1.3}); err != nil {
		t.Fatal(err)
	}
	// That Change's repaint unmounted Left; subsequent Change and End must be dropped.
	beforeLeft := len(leftEvents)
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchChange, X: 20, Y: 100, Scale: 2.0, Delta: 1.5}); err != nil {
		t.Fatal(err)
	}
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchEnd, X: 20, Y: 100, Scale: 2.0, Delta: 1}); err != nil {
		t.Fatal(err)
	}
	if len(leftEvents) != beforeLeft || len(replacementEvents) != 0 || len(rightEvents) != 0 || len(hostEvents) != 0 {
		t.Fatalf("recipient-disappeared counts: left=%d (want %d) replacement=%d right=%d host=%d, want no post-unmount or redirected events",
			len(leftEvents), beforeLeft, len(replacementEvents), len(rightEvents), len(hostEvents))
	}

	// Fresh gesture at X=20 now selects Replacement, and at X=240 selects Right.
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchBegin, X: 20, Y: 100, Scale: 1, Delta: 1}); err != nil {
		t.Fatal(err)
	}
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchEnd, X: 20, Y: 100, Scale: 1, Delta: 1}); err != nil {
		t.Fatal(err)
	}
	if len(replacementEvents) != 2 || len(rightEvents) != 0 || len(hostEvents) != 0 {
		t.Fatalf("fresh gesture on Replacement: replacement=%d right=%d host=%d, want 2/0/0",
			len(replacementEvents), len(rightEvents), len(hostEvents))
	}
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchBegin, X: 240, Y: 100, Scale: 1, Delta: 1}); err != nil {
		t.Fatal(err)
	}
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchEnd, X: 240, Y: 100, Scale: 1, Delta: 1}); err != nil {
		t.Fatal(err)
	}
	if len(rightEvents) != 2 || rightPinching {
		t.Fatalf("fresh gesture on Right: right=%d rightPinching=%v, want 2/false", len(rightEvents), rightPinching)
	}

	// 4. In-place Control replacement WITHOUT ui.Key (same positional gfx.ID):
	// Replacement unmounts and Left mounts in the exact same slot mid-gesture.
	// Left must NOT receive Replacement's PinchChange or PinchEnd without PinchBegin.
	leftEvents = leftEvents[:0]
	replacementEvents = replacementEvents[:0]
	rightEvents = rightEvents[:0]
	hostEvents = hostEvents[:0]
	useKeyless := true
	showFirst := true
	var firstEvents, secondEvents []gfx.PinchEvent
	first := ui.Handlers{
		Pinch: func(event gfx.PinchEvent) gfx.EventResult {
			firstEvents = append(firstEvents, event)
			return gfx.EventResult{Handled: true, Repaint: true}
		},
	}
	second := ui.Handlers{
		Pinch: func(event gfx.PinchEvent) gfx.EventResult {
			secondEvents = append(secondEvents, event)
			return gfx.EventResult{Handled: true, Repaint: true}
		},
	}
	keylessPage := ui.NewPage(ui.PageConfig{
		View: func() {
			if !useKeyless {
				return
			}
			if showFirst {
				ui.Control("Slot", &first).Fill()
			} else {
				ui.Control("Slot", &second).Fill()
			}
		},
	})
	var inv app.Invalidator
	var keylessCanvas gfx.Canvas
	keylessDriver, err := app.NewDriver(desktop.Configure(keylessPage, app.Config{
		Width: 200, Height: 120,
		Invalidator: &inv,
		OnPinch: func(event gfx.PinchEvent) gfx.EventResult {
			hostEvents = append(hostEvents, event)
			return gfx.EventResult{Handled: true}
		},
	}), &keylessCanvas)
	if err != nil {
		t.Fatal(err)
	}
	defer keylessDriver.Close()

	if err := keylessDriver.Pinch(gfx.PinchEvent{Phase: gfx.PinchBegin, X: 60, Y: 60, Scale: 1, Delta: 1}); err != nil {
		t.Fatal(err)
	}
	showFirst = false
	inv.Invalidate()
	if err := keylessDriver.Pinch(gfx.PinchEvent{Phase: gfx.PinchChange, X: 60, Y: 60, Scale: 1.4, Delta: 1.4}); err != nil {
		t.Fatal(err)
	}
	if err := keylessDriver.Pinch(gfx.PinchEvent{Phase: gfx.PinchEnd, X: 60, Y: 60, Scale: 1.4, Delta: 1}); err != nil {
		t.Fatal(err)
	}
	if len(firstEvents) != 1 || len(secondEvents) != 0 || len(hostEvents) != 0 {
		t.Fatalf("in-place keyless swap: first=%d second=%d host=%d, want 1/0/0",
			len(firstEvents), len(secondEvents), len(hostEvents))
	}
}
