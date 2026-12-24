package app

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/frametrace"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/text"
)

func bindTestWaker(painter *painter) {
	painter.inputWaker = new(platform.Waker)
	painter.inputWaker.Bind(func() {})
}

func sendPointers(t *testing.T, painter *painter, events ...platform.PointerEvent) {
	t.Helper()
	for _, event := range events {
		if _, err := painter.pointerEvent(event); err != nil {
			t.Fatal(err)
		}
	}
}

// A release arriving before the next frame still delivers the drag at the
// position it ended on before the release itself, and only the latest move.
func TestReleaseBeforeTheFrameDeliversTheLatestCapturedMoveFirst(t *testing.T) {
	target := gfx.Item(1)
	var delivered []gfx.PointerEvent
	config := Config{Title: "captured release", Width: 200, Height: 200}
	config.Paint = func(canvas *gfx.Canvas, _ gfx.Size) {
		canvas.Hit(target, gfx.Rect{Width: 200, Height: 200})
		if event, ok := canvas.PointerOn(target); ok {
			delivered = append(delivered, event)
		}
	}
	var canvas gfx.Canvas
	painter := newTestPainter(t, &canvas, config)
	bindTestWaker(painter)

	sendPointers(t, painter,
		platform.PointerEvent{Kind: platform.PointerDown, Button: gfx.PointerButtonPrimary, X: 20, Y: 20},
		platform.PointerEvent{Kind: platform.PointerMove, X: 20, Y: 30},
		platform.PointerEvent{Kind: platform.PointerMove, X: 20, Y: 40},
		platform.PointerEvent{Kind: platform.PointerMove, X: 20, Y: 50},
	)
	if len(delivered) != 1 || delivered[0].Kind != gfx.PointerDown {
		t.Fatalf("captured moves painted before the frame: %+v", delivered)
	}
	sendPointers(t, painter,
		platform.PointerEvent{Kind: platform.PointerUp, Button: gfx.PointerButtonPrimary, X: 20, Y: 50},
	)
	afterPress := delivered[1:]
	if len(afterPress) != 2 {
		t.Fatalf("release delivered %+v, want the latest move and the release", afterPress)
	}
	if move := afterPress[0]; move.Kind != gfx.PointerMove || move.Y != 50 || !move.Captured {
		t.Fatalf("first event after the press was %+v, want the captured move at y=50", move)
	}
	if release := afterPress[1]; release.Kind != gfx.PointerUp || release.Y != 50 {
		t.Fatalf("second event after the press was %+v, want the release at y=50", release)
	}
}

// Without an input waker a captured move is offered to the control in its own
// event pass as it arrives, and every move keeps its own position.
func TestCapturedMovesDeliverSynchronouslyWithoutInputWaker(t *testing.T) {
	target := gfx.Item(1)
	var delivered []gfx.PointerEvent
	config := Config{Title: "captured sync", Width: 200, Height: 200}
	config.Paint = func(canvas *gfx.Canvas, _ gfx.Size) {
		canvas.Hit(target, gfx.Rect{Width: 200, Height: 200})
		if event, ok := canvas.PointerOn(target); ok {
			delivered = append(delivered, event)
		}
	}
	var canvas gfx.Canvas
	painter := newTestPainter(t, &canvas, config)

	sendPointers(t, painter,
		platform.PointerEvent{Kind: platform.PointerDown, Button: gfx.PointerButtonPrimary, X: 20, Y: 20},
		platform.PointerEvent{Kind: platform.PointerMove, X: 20, Y: 30},
		platform.PointerEvent{Kind: platform.PointerMove, X: 20, Y: 40},
		platform.PointerEvent{Kind: platform.PointerUp, Button: gfx.PointerButtonPrimary, X: 20, Y: 50},
	)
	want := []struct {
		kind gfx.PointerEventKind
		y    float32
	}{
		{gfx.PointerDown, 20},
		{gfx.PointerMove, 30},
		{gfx.PointerMove, 40},
		{gfx.PointerUp, 50},
	}
	if len(delivered) != len(want) {
		t.Fatalf("synchronous events = %+v, want %d", delivered, len(want))
	}
	for index, event := range delivered {
		if event.Kind != want[index].kind || event.Y != want[index].y {
			t.Fatalf("event %d = %+v, want %+v at y=%g", index, event, want[index].kind, want[index].y)
		}
	}
}

// A captured move the control consumes marks the press handled in the
// coalesced path too, so the release does not also act as a click.
func TestConsumedCapturedMoveSuppressesTheClick(t *testing.T) {
	for _, coalesce := range []bool{false, true} {
		name := "synchronous"
		if coalesce {
			name = "coalesced"
		}
		t.Run(name, func(t *testing.T) {
			target := gfx.Item(1)
			clicks, moves := 0, 0
			config := Config{Title: "consumed move", Width: 200, Height: 200}
			config.Paint = func(canvas *gfx.Canvas, _ gfx.Size) {
				canvas.Hit(target, gfx.Rect{Width: 200, Height: 200})
				if event, ok := canvas.PointerOn(target); ok && event.Kind == gfx.PointerMove {
					moves++
					canvas.Consume()
				}
				if canvas.Clicked(target) {
					clicks++
				}
			}
			var canvas gfx.Canvas
			painter := newTestPainter(t, &canvas, config)
			if coalesce {
				bindTestWaker(painter)
			}
			sendPointers(t, painter,
				platform.PointerEvent{Kind: platform.PointerDown, Button: gfx.PointerButtonPrimary, X: 20, Y: 20},
				platform.PointerEvent{Kind: platform.PointerMove, X: 40, Y: 40},
				platform.PointerEvent{Kind: platform.PointerMove, X: 60, Y: 60},
				platform.PointerEvent{Kind: platform.PointerUp, Button: gfx.PointerButtonPrimary, X: 60, Y: 60},
			)
			wantMoves := 2
			if coalesce {
				wantMoves = 1
			}
			if moves != wantMoves {
				t.Fatalf("control saw %d moves, want %d", moves, wantMoves)
			}
			if clicks != 0 {
				t.Fatalf("a release after a consumed captured move clicked %d times", clicks)
			}
		})
	}
}

// selfPaintedDragField is a one-line field that places its own caret, so a
// drag's selection is updated by placeCaret rather than by the native editor.
func selfPaintedDragField(t *testing.T, consumeMoves bool) (*painter, *text.Editor, func(int) float32, *int) {
	t.Helper()
	const value = "abcdefghij"
	editor := text.NewEditor(value)
	id := gfx.Item(71)
	bounds := gfx.Rect{X: 12, Y: 8, Width: 160, Height: 28}
	style := gfx.TextStyle{Size: 14, Weight: gfx.WeightRegular}
	var canvas gfx.Canvas
	canvas.SetTextEngine(gfx.ReferenceTextEngine())
	consumed := 0
	config := Config{Title: "self placed drag", Width: 200, Height: 60}
	config.Paint = func(canvas *gfx.Canvas, _ gfx.Size) {
		canvas.HitWithOptions(id, bounds, "Field", gfx.HitOptions{
			Role: gfx.RoleTextField, Autofocus: true,
			TextBounds: bounds, TextSize: style.Size, TextWeight: style.Weight,
			TextAlignment: gfx.AlignLeft, HideNativeOverlays: true,
		})
		if event, ok := canvas.PointerOn(id); ok && event.Kind == gfx.PointerMove && event.Captured && consumeMoves {
			consumed++
			canvas.Consume()
		}
	}
	config.TextInput = func(TextInputContext) *TextInput { return &TextInput{Editor: editor} }
	painter := newTestPainter(t, &canvas, config)
	bindTestWaker(painter)
	pointAt := func(index int) float32 {
		return bounds.X + canvas.TextCaretStyle(value, style, editor.ByteOffset(index))
	}
	return painter, editor, pointAt, &consumed
}

func dragPointerEvent(kind platform.PointerEventKind, x, y float32) platform.PointerEvent {
	return platform.PointerEvent{Kind: kind, Button: gfx.PointerButtonPrimary, X: x, Y: y}
}

// A coalesced drag still places the caret where the pointer ended on when the
// frame delivers the latest move.
func TestDeferredDragPlacesCaretAtTheLatestMove(t *testing.T) {
	painter, editor, pointAt, _ := selfPaintedDragField(t, false)
	y := float32(20)
	sendPointers(t, painter, dragPointerEvent(platform.PointerDown, pointAt(2), y))
	if got := editor.Selection(); got != (text.Range{Start: 2, End: 2}) {
		t.Fatalf("press selection = %+v, want the caret at 2", got)
	}
	sendPointers(t, painter,
		dragPointerEvent(platform.PointerMove, pointAt(4), y),
		dragPointerEvent(platform.PointerMove, pointAt(6), y),
	)
	if got := editor.Selection(); got != (text.Range{Start: 2, End: 2}) {
		t.Fatalf("deferred moves placed the caret before the frame: %+v", got)
	}
	if _, err := painter.repaint(frametrace.Pointer); err != nil {
		t.Fatal(err)
	}
	if got := editor.Selection(); got != (text.Range{Start: 2, End: 6}) {
		t.Fatalf("frame selection = %+v, want the drag from 2 to the latest position 6", got)
	}
	sendPointers(t, painter, dragPointerEvent(platform.PointerUp, pointAt(6), y))
	if got := editor.Selection(); got != (text.Range{Start: 2, End: 6}) {
		t.Fatalf("release selection = %+v, want 2..6", got)
	}
}

// A captured move the control consumes does not also place the field's caret,
// matching the synchronous path that suppresses default placement for it.
func TestConsumedCapturedMoveDoesNotPlaceTheCaret(t *testing.T) {
	painter, editor, pointAt, consumed := selfPaintedDragField(t, true)
	y := float32(20)
	sendPointers(t, painter, dragPointerEvent(platform.PointerDown, pointAt(2), y))
	if got := editor.Selection(); got != (text.Range{Start: 2, End: 2}) {
		t.Fatalf("press selection = %+v, want the caret at 2", got)
	}
	sendPointers(t, painter, dragPointerEvent(platform.PointerMove, pointAt(6), y))
	if *consumed != 0 {
		t.Fatal("a coalesced move reached the control before the frame")
	}
	if _, err := painter.repaint(frametrace.Pointer); err != nil {
		t.Fatal(err)
	}
	if *consumed != 1 {
		t.Fatalf("the frame delivered %d captured moves, want 1", *consumed)
	}
	if got := editor.Selection(); got != (text.Range{Start: 2, End: 2}) {
		t.Fatalf("a consumed move placed the caret at %+v, want it at 2", got)
	}
	sendPointers(t, painter, dragPointerEvent(platform.PointerUp, pointAt(6), y))
	if got := editor.Selection(); got != (text.Range{Start: 2, End: 2}) {
		t.Fatalf("release after a consumed move changed the caret to %+v, want 2", got)
	}
}

// Deactivation and lost focus both end the press with a pointer exit: the
// latest move must reach the control before that exit, never after it.
func TestDeactivateAndFocusLostDoNotDeliverACapturedMoveAfterExit(t *testing.T) {
	for _, end := range []string{"deactivate", "focus lost"} {
		t.Run(end, func(t *testing.T) {
			target := gfx.Item(1)
			var moves []float32
			exitSeen, moveAfterExit := false, false
			config := Config{Title: "ended press", Width: 200, Height: 200}
			config.OnPointer = func(event gfx.PointerEvent) gfx.EventResult {
				if event.Kind == gfx.PointerExit {
					exitSeen = true
				}
				return gfx.EventResult{}
			}
			config.Paint = func(canvas *gfx.Canvas, _ gfx.Size) {
				canvas.Hit(target, gfx.Rect{Width: 200, Height: 200})
				if event, ok := canvas.PointerOn(target); ok && event.Kind == gfx.PointerMove && event.Captured {
					moves = append(moves, event.Y)
					if exitSeen {
						moveAfterExit = true
					}
				}
			}
			var canvas gfx.Canvas
			painter := newTestPainter(t, &canvas, config)
			bindTestWaker(painter)
			sendPointers(t, painter,
				platform.PointerEvent{Kind: platform.PointerDown, Button: gfx.PointerButtonPrimary, X: 20, Y: 20},
				platform.PointerEvent{Kind: platform.PointerMove, X: 20, Y: 30},
				platform.PointerEvent{Kind: platform.PointerMove, X: 20, Y: 40},
			)
			if len(moves) != 0 {
				t.Fatalf("captured moves painted before the end: %v", moves)
			}
			var err error
			if end == "deactivate" {
				_, err = painter.deactivate()
			} else {
				_, err = painter.focusLost()
			}
			if err != nil {
				t.Fatal(err)
			}
			if !exitSeen {
				t.Fatal("ending the press reported no pointer exit")
			}
			if moveAfterExit {
				t.Fatalf("a captured move reached the control after the exit: %v", moves)
			}
			if len(moves) != 1 || moves[0] != 40 {
				t.Fatalf("moves delivered around the end = %v, want the latest move 40 before the exit", moves)
			}
			if _, err := painter.repaint(frametrace.Focus); err != nil {
				t.Fatal(err)
			}
			if len(moves) != 1 || moveAfterExit {
				t.Fatalf("a later repaint delivered another captured move: %v", moves)
			}
		})
	}
}

// A move deferred while a paint is in progress is not lost when a reentrant
// flush cannot deliver it; the next frame delivers it once.
func TestCapturedMoveDeferredDuringPaintSurvivesThePaint(t *testing.T) {
	target := gfx.Item(1)
	var moves []float32
	var painter *painter
	pumping, pumped := false, false
	config := Config{Title: "during paint", Width: 200, Height: 200}
	config.Paint = func(canvas *gfx.Canvas, _ gfx.Size) {
		canvas.Hit(target, gfx.Rect{Width: 200, Height: 200})
		if event, ok := canvas.PointerOn(target); ok && event.Kind == gfx.PointerMove {
			moves = append(moves, event.Y)
		}
		if pumping && !pumped {
			pumped = true
			if _, err := painter.pointerEvent(platform.PointerEvent{Kind: platform.PointerMove, X: 20, Y: 60}); err != nil {
				t.Fatal(err)
			}
			if _, err := painter.key(platform.KeyEvent{Key: gfx.KeyUnknown, Text: "a"}); err != nil {
				t.Fatal(err)
			}
		}
	}
	var canvas gfx.Canvas
	painter = newTestPainter(t, &canvas, config)
	bindTestWaker(painter)
	sendPointers(t, painter,
		platform.PointerEvent{Kind: platform.PointerDown, Button: gfx.PointerButtonPrimary, X: 20, Y: 20},
	)
	pumping = true
	if _, err := painter.repaint(frametrace.Invalidate); err != nil {
		t.Fatal(err)
	}
	pumping = false
	if len(moves) != 0 {
		t.Fatalf("the move was delivered during the paint: %v", moves)
	}
	if _, err := painter.repaint(frametrace.Invalidate); err != nil {
		t.Fatal(err)
	}
	if len(moves) != 1 || moves[0] != 60 {
		t.Fatalf("the next frame delivered moves %v, want only the move at 60", moves)
	}
}

// A pending move stays pending across a flush while the page is not listening
// for pointer events, and is delivered once it listens again.
func TestPendingCapturedMoveSurvivesAFlushWhileNotListening(t *testing.T) {
	target := gfx.Item(1)
	listen := true
	var moves []float32
	config := Config{Title: "not listening", Width: 200, Height: 200}
	config.Paint = func(canvas *gfx.Canvas, _ gfx.Size) {
		canvas.Hit(target, gfx.Rect{Width: 200, Height: 200})
		if listen {
			if event, ok := canvas.PointerOn(target); ok && event.Kind == gfx.PointerMove {
				moves = append(moves, event.Y)
			}
		}
	}
	var canvas gfx.Canvas
	painter := newTestPainter(t, &canvas, config)
	bindTestWaker(painter)
	sendPointers(t, painter,
		platform.PointerEvent{Kind: platform.PointerDown, Button: gfx.PointerButtonPrimary, X: 20, Y: 20},
		platform.PointerEvent{Kind: platform.PointerMove, X: 20, Y: 30},
		platform.PointerEvent{Kind: platform.PointerMove, X: 20, Y: 40},
	)
	listen = false
	painter.paintCanvas()
	painter.flushCapturedMove()
	if len(moves) != 0 {
		t.Fatalf("moves delivered while not listening: %v", moves)
	}
	listen = true
	// The first repaint still sees the previous paint's listener state; the
	// paint it runs makes the next flush deliver the retained move.
	if _, err := painter.repaint(frametrace.Invalidate); err != nil {
		t.Fatal(err)
	}
	if _, err := painter.repaint(frametrace.Invalidate); err != nil {
		t.Fatal(err)
	}
	if len(moves) != 1 || moves[0] != 40 {
		t.Fatalf("retained move delivery = %v, want only 40", moves)
	}
}

// Key and scroll handlers read the application state the pointer's last move
// left, so a pending captured move is delivered before they run.
func TestPendingCapturedMoveIsDeliveredBeforeKeyAndScrollHandlers(t *testing.T) {
	for _, handler := range []string{"key", "scroll"} {
		t.Run(handler, func(t *testing.T) {
			target := gfx.Item(1)
			dragY, seen := float32(0), float32(-1)
			config := Config{Title: "key scroll", Width: 200, Height: 200}
			config.Paint = func(canvas *gfx.Canvas, _ gfx.Size) {
				canvas.HitWithLabel(target, gfx.Rect{Width: 200, Height: 200}, "Area")
				if event, ok := canvas.PointerOn(target); ok && event.Kind == gfx.PointerMove && event.Captured {
					dragY = event.Y
					canvas.Consume()
				}
			}
			if handler == "key" {
				config.OnKey = func(gfx.KeyEvent) gfx.EventResult {
					seen = dragY
					return gfx.EventResult{}
				}
			} else {
				config.OnScroll = func(gfx.ScrollEvent) gfx.EventResult {
					seen = dragY
					return gfx.EventResult{}
				}
			}
			var canvas gfx.Canvas
			painter := newTestPainter(t, &canvas, config)
			bindTestWaker(painter)
			sendPointers(t, painter,
				platform.PointerEvent{Kind: platform.PointerDown, Button: gfx.PointerButtonPrimary, X: 20, Y: 20},
				platform.PointerEvent{Kind: platform.PointerMove, X: 20, Y: 30},
				platform.PointerEvent{Kind: platform.PointerMove, X: 20, Y: 40},
			)
			if dragY != 0 {
				t.Fatalf("the control saw the drag at %g before the frame", dragY)
			}
			if handler == "key" {
				if _, err := painter.key(platform.KeyEvent{Key: gfx.KeyUnknown, Text: "a"}); err != nil {
					t.Fatal(err)
				}
			} else {
				if _, err := painter.scroll(platform.ScrollEvent{X: 20, Y: 20, DeltaY: 10}); err != nil {
					t.Fatal(err)
				}
			}
			if seen != 40 {
				t.Fatalf("%s handler saw drag y=%g, want the latest move 40", handler, seen)
			}
		})
	}
}

// An input method event reads the state the pending captured move left, such as
// the control state it updates, before the edit is applied.
func TestPendingCapturedMoveIsDeliveredBeforeTextInputHandler(t *testing.T) {
	field := gfx.Item(1)
	dragY, seen := float32(0), float32(-1)
	input := &TextInput{OnEvent: func(TextEvent) (TextState, error) {
		seen = dragY
		return TextState{}, nil
	}}
	config := Config{Title: "ime pending move", Width: 200, Height: 200}
	config.Paint = func(canvas *gfx.Canvas, _ gfx.Size) {
		canvas.HitWithOptions(field, gfx.Rect{Width: 200, Height: 200}, "Field", gfx.HitOptions{Role: gfx.RoleTextField, Autofocus: true})
		if event, ok := canvas.PointerOn(field); ok && event.Kind == gfx.PointerMove && event.Captured {
			dragY = event.Y
			canvas.Consume()
		}
	}
	config.TextInput = func(TextInputContext) *TextInput { return input }
	var canvas gfx.Canvas
	painter := newTestPainter(t, &canvas, config)
	// Focus and publish the field before the moves are coalesced, so the text
	// provider is active when the input method event arrives.
	sendPointers(t, painter,
		platform.PointerEvent{Kind: platform.PointerDown, Button: gfx.PointerButtonPrimary, X: 20, Y: 20},
	)
	bindTestWaker(painter)
	dragY, seen = 0, -1
	sendPointers(t, painter,
		platform.PointerEvent{Kind: platform.PointerMove, X: 20, Y: 30},
		platform.PointerEvent{Kind: platform.PointerMove, X: 20, Y: 40},
	)
	if _, err := painter.applyTextEvent(platform.TextEvent{Kind: platform.TextInsert, Text: "x"}); err != nil {
		t.Fatal(err)
	}
	if seen != 40 {
		t.Fatalf("text handler saw drag y=%g, want the latest move 40", seen)
	}
}
