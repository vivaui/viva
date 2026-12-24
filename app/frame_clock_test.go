package app

import (
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/frametrace"
	"github.com/vivaui/viva/internal/platform"
)

// A frame's interval is measured from the start of its paint, so a slow paint
// does not push every later frame further behind.
func TestFrameTimerMeasuresFromTheFrameStart(t *testing.T) {
	var wakes int
	frames := newFrameTimer(func(frametrace.Reason) { wakes++ })
	start := time.Unix(100, 0)
	now := start
	frames.now = func() time.Time { return now }
	frames.setInterval(20 * time.Millisecond)
	frames.redrawing() // the frame starts at start
	now = start.Add(15 * time.Millisecond)
	frames.request(0, frametrace.Animation)
	want := start.Add(20 * time.Millisecond)
	if !frames.due.Equal(want) {
		t.Fatalf("due = %v, want the frame start + 20ms, %v", frames.due, want)
	}
	frames.stop()
}

// A zero interval means presenting a frame blocks; the timer asks for the next
// frame only once the adapter reports the current one presented, so the event
// loop is left idle (and reads input) between frames.
func TestFrameTimerWithPresentPacedInterval(t *testing.T) {
	var wakes int
	frames := newFrameTimer(func(frametrace.Reason) { wakes++ })
	start := time.Unix(200, 0)
	now := start
	frames.now = func() time.Time { return now }
	frames.setInterval(0)
	frames.redrawing()
	frames.request(0, frametrace.Animation)
	if frames.armed.Load() {
		t.Fatal("a present-paced frame asked for its successor before presenting")
	}
	now = start.Add(16 * time.Millisecond)
	frames.presented()
	want := now.Add(minFrameInterval)
	if !frames.due.Equal(want) {
		t.Fatalf("due = %v, want %v (after the present, with the safety floor)", frames.due, want)
	}
	if frames.interval != 0 {
		t.Fatalf("interval = %v, want present-paced zero", frames.interval)
	}
	frames.stop()
}

// A request made while no frame is painting arms the timer at once: a pointer
// event that coalesced its repaint must not wait for a present that will only
// follow the frame it asked for.
func TestFrameTimerArmsOutsideAFrame(t *testing.T) {
	frames := newFrameTimer(func(frametrace.Reason) {})
	start := time.Unix(300, 0)
	frames.now = func() time.Time { return start }
	frames.setInterval(0)
	frames.request(0, frametrace.Animation)
	if want := start.Add(minFrameInterval); !frames.due.Equal(want) {
		t.Fatalf("due = %v, want %v", frames.due, want)
	}
	frames.stop()
}

// A frame that presented but asked for nothing wakes nothing: a settled canvas
// owns no timer.
func TestFrameTimerPresentedWithoutRequest(t *testing.T) {
	frames := newFrameTimer(func(frametrace.Reason) {})
	frames.now = func() time.Time { return time.Unix(400, 0) }
	frames.setInterval(0)
	frames.redrawing()
	frames.presented()
	if frames.armed.Load() {
		t.Fatal("a frame that asked for nothing armed the timer")
	}
	frames.stop()
}

// A delayed request (a spinner stepping) is measured from the start of the
// frame. When the present returns at once that is the present itself, and the
// soonest of several requests in one frame wins. Time a blocking present
// already took is part of the delay, so a one-frame animation is not asked to
// wait another frame after the display has taken this one.
func TestFrameTimerDelayedRequestWaitsFromThePresent(t *testing.T) {
	frames := newFrameTimer(func(frametrace.Reason) {})
	start := time.Unix(500, 0)
	frames.now = func() time.Time { return start }
	frames.setInterval(0)
	frames.redrawing()
	frames.request(125*time.Millisecond, frametrace.Animation)
	frames.request(0, frametrace.Animation)
	frames.presented()
	if want := start.Add(minFrameInterval); !frames.due.Equal(want) {
		t.Fatalf("due = %v, want the soonest request, %v", frames.due, want)
	}
	frames.stop()

	frames = newFrameTimer(func(frametrace.Reason) {})
	frames.now = func() time.Time { return start }
	frames.setInterval(0)
	frames.redrawing()
	frames.request(125*time.Millisecond, frametrace.Animation)
	frames.presented()
	if want := start.Add(125 * time.Millisecond); !frames.due.Equal(want) {
		t.Fatalf("due = %v, want the delayed request from the present, %v", frames.due, want)
	}
	frames.stop()
}

// A present that already took as long as the delay must not wait that long
// again. The connection page asks for a frame every 16ms; on a display that
// blocks in present, waiting another 16ms skips a refresh and the rail only
// catches up while the pointer is moving.
func TestFrameTimerPresentTimeCountsTowardAShortDelay(t *testing.T) {
	frames := newFrameTimer(func(frametrace.Reason) {})
	start := time.Unix(800, 0)
	now := start
	frames.now = func() time.Time { return now }
	frames.setInterval(0)
	frames.redrawing()
	frames.request(16*time.Millisecond, frametrace.Timer)
	now = start.Add(16 * time.Millisecond)
	frames.presented()
	if want := now.Add(minFrameInterval); !frames.due.Equal(want) {
		t.Fatalf("due = %v, want %v after a present that already took 16ms", frames.due, want)
	}
	frames.stop()
}

// A longer delay keeps the part the present did not already use, so the
// deadline stays where the paint asked for it.
func TestFrameTimerKeepsTheRemainderOfADelayAfterPresent(t *testing.T) {
	frames := newFrameTimer(func(frametrace.Reason) {})
	start := time.Unix(900, 0)
	now := start
	frames.now = func() time.Time { return now }
	frames.setInterval(0)
	frames.redrawing()
	frames.request(125*time.Millisecond, frametrace.Timer)
	now = start.Add(16 * time.Millisecond)
	frames.presented()
	if want := start.Add(125 * time.Millisecond); !frames.due.Equal(want) {
		t.Fatalf("due = %v, want the deadline the paint asked for, %v", frames.due, want)
	}
	frames.stop()
}

// A window paced by a display interval keeps measuring from the frame start and
// arms while painting: its frames are not paced by the present.
func TestFrameTimerWithDisplayIntervalArmsWhilePainting(t *testing.T) {
	frames := newFrameTimer(func(frametrace.Reason) {})
	start := time.Unix(600, 0)
	now := start
	frames.now = func() time.Time { return now }
	frames.setInterval(20 * time.Millisecond)
	frames.redrawing()
	now = start.Add(5 * time.Millisecond)
	frames.request(0, frametrace.Animation)
	if want := start.Add(20 * time.Millisecond); !frames.due.Equal(want) {
		t.Fatalf("due = %v, want the frame start + 20ms, %v", frames.due, want)
	}
	frames.stop()
}

// BenchmarkFramePresentedFrame measures one present-paced frame's bookkeeping:
// the request a paint makes and the arm its presentation causes.
func BenchmarkFramePresentedFrame(b *testing.B) {
	frames := newFrameTimer(func(frametrace.Reason) {})
	now := time.Unix(700, 0)
	frames.now = func() time.Time { return now }
	frames.setInterval(0)
	b.ReportAllocs()
	for range b.N {
		frames.redrawing()
		frames.request(0, frametrace.Animation)
		now = now.Add(time.Millisecond)
		frames.presented()
		frames.timer.Stop()
		frames.armed.Store(false)
	}
	frames.stop()
}

// A coalescing window leaves a pointer repaint to its frame clock.
func TestCoalescedPointerEventLeavesThePaintToTheFrameClock(t *testing.T) {
	config := Config{Title: "coalesce", Width: 200, Height: 100}
	config.Paint = func(canvas *gfx.Canvas, _ gfx.Size) {
		canvas.HitWithLabel(gfx.Item(1), gfx.Rect{Width: 100, Height: 50}, "Save")
	}
	var canvas gfx.Canvas
	painter := newTestPainter(t, &canvas, config)
	requests := 0
	painter.inputWaker = new(platform.Waker)
	painter.inputWaker.Bind(func() { requests++ })

	frame, err := painter.pointerEvent(platform.PointerEvent{Kind: platform.PointerMove, X: 10, Y: 10})
	if err != nil {
		t.Fatal(err)
	}
	if !frame.Update.Empty() || frame.TextLabels != nil || frame.Accessibility != nil {
		t.Fatalf("a coalesced event presented a frame: %+v", frame)
	}
	if requests != 1 {
		t.Fatalf("frame requests = %d, want one", requests)
	}
	if painter.pointer.Hovered() != gfx.Item(1) {
		t.Fatalf("hovered = %v, want the declared control", painter.pointer.Hovered())
	}

	// The frame clock's repaint publishes the hover.
	if _, err := painter.repaint(frametrace.Invalidate); err != nil {
		t.Fatal(err)
	}
	if got := painter.canvas.Hovered(); got != gfx.Item(1) {
		t.Fatalf("painted hover = %v, want the declared control", got)
	}
}

func TestCapturedMovesPaintTheLatestPositionOnTheNextFrame(t *testing.T) {
	target := gfx.Item(1)
	paints := 0
	var lastMoveY float32
	moves := 0
	config := Config{Title: "drag coalesce", Width: 200, Height: 200}
	config.Paint = func(canvas *gfx.Canvas, _ gfx.Size) {
		paints++
		canvas.Hit(target, gfx.Rect{Width: 200, Height: 200})
		if event, ok := canvas.PointerOn(target); ok && event.Kind == gfx.PointerMove {
			lastMoveY = event.Y
			moves++
			canvas.Consume()
		}
	}
	var canvas gfx.Canvas
	painter := newTestPainter(t, &canvas, config)
	painter.inputWaker = new(platform.Waker)
	painter.inputWaker.Bind(func() {})

	if _, err := painter.pointerEvent(platform.PointerEvent{Kind: platform.PointerDown, Button: gfx.PointerButtonPrimary, X: 20, Y: 20}); err != nil {
		t.Fatal(err)
	}
	afterPress := paints
	for step := 1; step <= 20; step++ {
		if _, err := painter.pointerEvent(platform.PointerEvent{Kind: platform.PointerMove, X: 20, Y: float32(20 + step)}); err != nil {
			t.Fatal(err)
		}
	}
	if paints != afterPress {
		t.Fatalf("captured moves painted %d times before the frame, want none", paints-afterPress)
	}
	if moves != 0 {
		t.Fatalf("captured moves reached the control %d times before the frame", moves)
	}

	if _, err := painter.repaint(frametrace.Pointer); err != nil {
		t.Fatal(err)
	}
	if lastMoveY != 40 {
		t.Fatalf("frame painted drag at y=%v, want the latest position 40", lastMoveY)
	}
	if moves != 1 {
		t.Fatalf("frame delivered %d captured moves, want only the latest", moves)
	}
}

func TestCoalescedPointerUpdatesCursorBeforePaint(t *testing.T) {
	target := gfx.Item(1)
	var paints int
	config := Config{Title: "resize cursor", Width: 200, Height: 100}
	config.Paint = func(canvas *gfx.Canvas, _ gfx.Size) {
		paints++
		canvas.HitWithOptions(target, gfx.Rect{X: 80, Width: 20, Height: 100}, "Resize",
			gfx.HitOptions{Role: gfx.RoleSeparator, Cursor: gfx.PointerCursorResizeHorizontal})
	}
	var canvas gfx.Canvas
	painter := newTestPainter(t, &canvas, config)
	painter.inputWaker = new(platform.Waker)
	cursor := CursorArrow
	cursorUpdates := 0
	painter.setCursor = func(next Cursor) error {
		cursor, cursorUpdates = next, cursorUpdates+1
		return nil
	}

	// Cross the strip before the frame clock has had a chance to paint.
	initialPaints := paints
	for _, step := range []struct {
		x    float32
		want Cursor
	}{
		{79, CursorArrow},
		{80, CursorResizeHorizontal},
		{95, CursorResizeHorizontal},
		{100, CursorArrow},
	} {
		frame, err := painter.pointerEvent(platform.PointerEvent{Kind: platform.PointerMove, X: step.x, Y: 40})
		if err != nil {
			t.Fatal(err)
		}
		if cursor != step.want {
			t.Errorf("cursor at x=%g before the next frame = %v, want %v", step.x, cursor, step.want)
		}
		if paints != initialPaints || !frame.Update.Empty() || frame.Accessibility != nil {
			t.Fatalf("the coalesced move at x=%g painted before the frame clock", step.x)
		}
	}
	if cursorUpdates != 2 {
		t.Errorf("platform cursor updates = %d, want one on entry and one on exit", cursorUpdates)
	}
}

func TestFrameTimerHonorsReportedHighRefresh(t *testing.T) {
	f := newFrameTimer(func(frametrace.Reason) {})
	defer f.stop()
	for _, interval := range []time.Duration{time.Second / 360, time.Second / 144, time.Second / 60, 0} {
		f.setInterval(interval)
		want := interval
		if want == 0 {
			want = minFrameInterval
		}
		if got := f.spacing(); got != want {
			t.Fatalf("interval %v: spacing %v, want %v", interval, got, want)
		}
	}
}
