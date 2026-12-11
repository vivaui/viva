package app

import (
	"github.com/vivaui/viva/internal/frametrace"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/window"
)

// Invalidator lets background goroutines ask a window to repaint. Create one,
// pass it as Config.Invalidator, and call Invalidate when a goroutine published
// under its own synchronization. To hand a goroutine's result to the window
// thread, use a Delivery (Config.Delivery, or Application.Delivery). It owns no
// goroutine, timer or channel: an application that never calls it pays nothing,
// and the window thread is woken exactly once per call batch.
//
// Calls made before RunCanvas starts or after the window closes do nothing.
// The zero value is ready to use.
type Invalidator struct {
	waker platform.Waker
}

var _ window.Invalidator = (*Invalidator)(nil)

// Invalidate requests one repaint on the window thread. It is safe to call
// from any goroutine and never blocks on the application.
func (invalidator *Invalidator) Invalidate() {
	invalidator.waker.WakeFor(frametrace.Invalidate)
}

// wakeHandler runs the application's OnWake hook, then repaints, so results
// that background work published are applied before the next paint reads them.
//
// The waker is told the redraw has begun before OnWake reads anything, which is what puts
// the next wake on the frame grid. A window the gate says nobody can see runs OnWake and
// skips the repaint. The repaint is given the reasons of the wakes it answers and those
// of the frame requests that joined a wake already on its way; a traced window (trace
// not nil) also reports a skipped repaint.
func wakeHandler(waker *platform.Waker, gate *visibilityGate, wake func() bool, repaint func(frametrace.Reason) (platform.Frame, error), frames *frameTimer, trace *wakeTrace, cause frametrace.Reason) platform.RedrawHandler {
	return func() (platform.Frame, error) {
		reasons := waker.Redrawing() | cause
		if frames != nil {
			reasons |= frames.orphans()
		}
		if wake != nil && wake() {
			reasons |= frametrace.Invalidate // application code ran before this paint
		}
		if gate != nil && gate.skipPaint() {
			if trace != nil {
				trace.window.Skipped(reasons)
			}
			return platform.Frame{}, nil
		}
		return repaint(reasons)
	}
}

// textRedrawHandler is the repaint a native text event asks for. Unlike
// wakeHandler it does not run OnWake: the text system has already applied the
// edit, so there is no background work to settle first. Running OnWake here
// would put whatever the application advances per frame — an application that
// parses a terminal's output in OnWake, say — in front of the echoed character,
// so typing would wait behind output instead of painting at once. Pointer and
// key events already repaint this way, without OnWake; this makes text input
// match them. A window nobody can see still skips the paint.
func textRedrawHandler(gate *visibilityGate, repaint func(frametrace.Reason) (platform.Frame, error), trace *wakeTrace) platform.RedrawHandler {
	return func() (platform.Frame, error) {
		if gate != nil && gate.skipPaint() {
			if trace != nil {
				trace.window.Skipped(frametrace.Text)
			}
			return platform.Frame{}, nil
		}
		return repaint(frametrace.Text)
	}
}

// wakeTrace is where the redraw of a traced window finds its frame trace and the
// frame requests whose reasons it may answer.
type wakeTrace struct {
	window *frametrace.Window
	frames *frameTimer
}
