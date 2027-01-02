package app

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

func TestPinchLocksRecipientAtBeginAcrossCrossingLayoutAndDisappearance(t *testing.T) {
	leftID, rightID := gfx.Item(11), gfx.Item(12)
	showLeft := true
	leftWidth := float32(100)
	var events []gfx.PinchEvent

	var canvas gfx.Canvas
	config := Config{
		Title:  "pinch-capture",
		Width:  200,
		Height: 120,
		Paint: func(canvas *gfx.Canvas, size gfx.Size) {
			if showLeft {
				canvas.HitWithLabel(leftID, gfx.Rect{Width: leftWidth, Height: size.Height}, "Left")
			}
			rightX := float32(0)
			if showLeft {
				rightX = leftWidth
			}
			canvas.HitWithLabel(rightID, gfx.Rect{X: rightX, Width: size.Width - rightX, Height: size.Height}, "Right")
		},
		OnPinch: func(event gfx.PinchEvent) gfx.EventResult {
			events = append(events, event)
			return gfx.EventResult{Handled: true, Repaint: true}
		},
	}
	driver, err := NewDriver(config, &canvas)
	if err != nil {
		t.Fatalf("NewDriver: %v", err)
	}
	defer driver.Close()

	// Orphan Change and End before any Begin are dropped.
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchChange, X: 40, Y: 50, Scale: 1.4, Delta: 1.4}); err != nil {
		t.Fatal(err)
	}
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchEnd, X: 40, Y: 50, Scale: 1.4, Delta: 1}); err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Fatalf("orphan events delivered: %+v", events)
	}

	// Cross-boundary: Begin on Left, move center across Right, End on Right.
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchBegin, X: 40, Y: 50, Scale: 1, Delta: 1}); err != nil {
		t.Fatal(err)
	}
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchChange, X: 160, Y: 50, Scale: 1.5, Delta: 1.5}); err != nil {
		t.Fatal(err)
	}
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchEnd, X: 175, Y: 55, Scale: 1.5, Delta: 1}); err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 {
		t.Fatalf("cross-boundary events = %d, want 3", len(events))
	}
	for i, ev := range events {
		if ev.Target != leftID {
			t.Fatalf("event[%d] target = %v, want %v (%+v)", i, ev.Target, leftID, ev)
		}
	}
	if events[1].X != 160 || events[1].Scale != 1.5 || events[2].X != 175 || events[2].Phase != gfx.PinchEnd {
		t.Fatalf("unexpected cross-boundary coordinates/scale: %+v", events)
	}

	// Layout change mid-gesture: Left shrinks so (80, 50) moves into Right.
	events = events[:0]
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchBegin, X: 80, Y: 50, Scale: 1, Delta: 1}); err != nil {
		t.Fatal(err)
	}
	leftWidth = 30
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchChange, X: 80, Y: 50, Scale: 1.25, Delta: 1.25}); err != nil {
		t.Fatal(err)
	}
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchChange, X: 80, Y: 50, Scale: 1.6, Delta: 1.28}); err != nil {
		t.Fatal(err)
	}
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchEnd, X: 80, Y: 50, Scale: 1.6, Delta: 1}); err != nil {
		t.Fatal(err)
	}
	for i, ev := range events {
		if ev.Target != leftID {
			t.Fatalf("layout-change event[%d] target = %v, want %v", i, ev.Target, leftID)
		}
	}

	// Target hit disappears mid-gesture: Right expands to cover (20, 50) but never steals Target.
	events = events[:0]
	leftWidth = 100
	showLeft = true
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchBegin, X: 20, Y: 50, Scale: 1, Delta: 1}); err != nil {
		t.Fatal(err)
	}
	showLeft = false
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchChange, X: 20, Y: 50, Scale: 1.8, Delta: 1.8}); err != nil {
		t.Fatal(err)
	}
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchEnd, X: 20, Y: 50, Scale: 1.8, Delta: 1}); err != nil {
		t.Fatal(err)
	}
	for i, ev := range events {
		if ev.Target != leftID {
			t.Fatalf("disappeared-hit event[%d] switched target to %v, want %v", i, ev.Target, leftID)
		}
	}

	// Next gesture at (20, 50) cleanly picks Right.
	events = events[:0]
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchBegin, X: 20, Y: 50, Scale: 1, Delta: 1}); err != nil {
		t.Fatal(err)
	}
	if err := driver.Pinch(gfx.PinchEvent{Phase: gfx.PinchEnd, X: 20, Y: 50, Scale: 1, Delta: 1}); err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0].Target != rightID || events[1].Target != rightID {
		t.Fatalf("next gesture events = %+v, want Right (%v)", events, rightID)
	}
}

func TestDeactivateAndFocusLostCancelActivePinch(t *testing.T) {
	targetID := gfx.Item(7)
	var events []gfx.PinchEvent
	var canvas gfx.Canvas
	painter := newTestPainter(t, &canvas, Config{
		Title:  "pinch-cancel",
		Width:  100,
		Height: 100,
		Paint: func(canvas *gfx.Canvas, size gfx.Size) {
			canvas.HitWithLabel(targetID, gfx.Rect{Width: 100, Height: 100}, "Canvas")
		},
		OnPinch: func(event gfx.PinchEvent) gfx.EventResult {
			events = append(events, event)
			return gfx.EventResult{Handled: true}
		},
	})

	if painter.focusLostHandler() == nil {
		t.Fatal("focusLostHandler is nil when OnPinch is set")
	}

	painter.applyPinch(gfx.PinchBegin, 30, 40, 1, 1, 0)
	painter.applyPinch(gfx.PinchChange, 35, 45, 1.75, 1.75, 0)
	events = events[:0]
	if _, err := painter.deactivate(); err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Phase != gfx.PinchEnd || events[0].Target != targetID || events[0].Scale != 1.75 || events[0].Delta != 1 {
		t.Fatalf("deactivate end = %+v", events)
	}
	// Trailing Change and End from the interrupted gesture must not re-fire.
	if painter.applyPinch(gfx.PinchChange, 40, 50, 2.0, 1.14, 0) || painter.applyPinch(gfx.PinchEnd, 40, 50, 2.0, 1, 0) {
		t.Fatal("trailing events after deactivate were not ignored")
	}
	if len(events) != 1 {
		t.Fatalf("trailing events delivered after deactivate: %+v", events)
	}

	// Same guarantee on focusLost.
	events = events[:0]
	painter.applyPinch(gfx.PinchBegin, 20, 25, 1, 1, 0)
	painter.applyPinch(gfx.PinchChange, 22, 28, 0.8, 0.8, 0)
	if _, err := painter.focusLost(); err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 || events[2].Phase != gfx.PinchEnd || events[2].Target != targetID || events[2].Scale != 0.8 || events[2].Delta != 1 {
		t.Fatalf("focusLost events = %+v", events)
	}

	// Deactivate mid two-finger touch pinch must also reset touch.pinching so a
	// subsequent single-finger tap is not deadlocked.
	var clicked gfx.ID
	var touchCanvas gfx.Canvas
	touchCfg := Config{
		Title:  "touch-pinch-cancel",
		Width:  100,
		Height: 100,
		Paint: func(canvas *gfx.Canvas, size gfx.Size) {
			canvas.HitWithLabel(targetID, gfx.Rect{Width: 100, Height: 100}, "Canvas")
			if canvas.Clicked(targetID) {
				clicked = targetID
			}
		},
		OnPinch: func(event gfx.PinchEvent) gfx.EventResult {
			events = append(events, event)
			return gfx.EventResult{Handled: true}
		},
	}
	touchPainter := newTestPainter(t, &touchCanvas, touchCfg)
	events = events[:0]
	if _, err := touchPainter.touchEvent(platform.PointerEvent{Kind: platform.PointerDown, PointerID: 1, X: 20, Y: 50}); err != nil {
		t.Fatal(err)
	}
	if _, err := touchPainter.touchEvent(platform.PointerEvent{Kind: platform.PointerDown, PointerID: 2, X: 80, Y: 50}); err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Phase != gfx.PinchBegin {
		t.Fatalf("touch pinch begin = %+v", events)
	}
	if _, err := touchPainter.deactivate(); err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[1].Phase != gfx.PinchEnd || touchPainter.touch.Active() {
		t.Fatalf("touch pinch after deactivate: events=%+v touchActive=%v", events, touchPainter.touch.Active())
	}
	if _, err := touchPainter.touchEvent(platform.PointerEvent{Kind: platform.PointerDown, PointerID: 3, X: 50, Y: 50}); err != nil {
		t.Fatal(err)
	}
	if _, err := touchPainter.touchEvent(platform.PointerEvent{Kind: platform.PointerUp, PointerID: 3, X: 50, Y: 50}); err != nil {
		t.Fatal(err)
	}
	if clicked != targetID {
		t.Fatalf("single-finger tap after deactivated touch pinch did not click target: got %v", clicked)
	}
}
