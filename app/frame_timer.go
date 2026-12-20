package app

import (
	"sync/atomic"
	"time"

	"github.com/vivaui/viva/internal/frametrace"
)

// frameInterval is the interval the frame timer starts with, for a workspace
// whose adapter never reports how it presents. An adapter that does calls
// platform.Config.SetFrameInterval: zero means presenting a frame blocks until
// the display takes it, and the timer then asks for the next frame as soon as
// the last one is presented; a positive value is the display's own interval.
const frameInterval = time.Second / 120

// minFrameInterval is the shortest interval the timer asks for when the
// presentation paces frames. It is a safety net for a frame that presents
// nothing (so nothing throttles the loop) and only applies when
// the adapter has not supplied a positive refresh period.
const minFrameInterval = time.Second / 240

// frameTimer coalesces next-frame requests into at most one pending timer.
// The painter calls request from the window thread after a paint that left
// transitions in flight; a settled canvas never calls it, so an idle
// application owns no timer, goroutine, or wake-up. When the timer fires it
// posts one redraw event through wake and the cycle repeats from the repaint.
//
// A presentation-paced window (interval zero) is asked for its next frame only
// after the adapter reports that it has presented the current one. Asking
// before the present keeps a frame message queued against the event loop the
// whole time a transition runs, and Windows then defers the mouse input of a
// window that never lets its queue drain: clicks during an animation wait until
// it ends. The pause after a presentation also leaves the loop idle, so the
// next frame starts from an event loop that has read its input.
type frameTimer struct {
	wake func(frametrace.Reason)
	// The post and its reasons are one operation: a concurrent redraw
	// cannot take the reasons before the wake. reasons gathers the requests the
	// armed timer answers, and pendingReasons those of the request held until
	// the present. What a redraw is for decides what it may skip (a paint that
	// reached no application code), so the reasons are kept whether or not the
	// window is traced.
	reasons        atomic.Uint32
	pendingReasons frametrace.Reason
	// interval is the display period, zero when presentation blocks. It is
	// written by the adapter on the window thread and read by request there.
	interval time.Duration
	// last is when the frame now being painted began. Requests are measured
	// from it, not from the end of the paint, so a slow frame does not push
	// every later frame behind.
	last time.Time
	// painting is set while a frame is painted and cleared when the adapter
	// reports it presented. A request made meanwhile is held in pending until
	// then, which is what keeps the next frame's message out of the queue
	// while the present blocks.
	painting bool
	pending  bool
	// pendingDelay is the soonest delay asked for while painting; zero means
	// the frame as soon as it is presented.
	pendingDelay time.Duration
	// now is time.Now, and a test's own clock.
	now     func() time.Time
	timer   *time.Timer
	due     time.Time // when the armed timer fires; written by the window thread only
	armed   atomic.Bool
	stopped atomic.Bool
}

func newFrameTimer(wake func(frametrace.Reason)) *frameTimer {
	return &frameTimer{wake: wake, interval: frameInterval, now: time.Now}
}

// redrawing records the start of the frame the window is painting now. It must
// run on the window thread, before the paint calls request.
func (frames *frameTimer) redrawing() {
	frames.last = frames.now()
	frames.painting = true
	frames.pending = false
}

// presented records that the adapter has finished with the frame the runtime
// handed it: it presented the frame or found nothing to present. The timer then
// asks for the next frame the paint requested, so the event loop is left idle
// until then. It must run on the window thread.
//
// A present-paced display does not return until it has taken the frame, which
// is about one refresh. That time already counts toward a delayed request.
// Waiting the whole delay again after it skips a refresh: an animation that
// asked for a frame every 16ms then runs at half rate and only looks smooth
// while pointer events ask for the next frame at display cadence.
func (frames *frameTimer) presented() {
	if frames.stopped.Load() {
		return
	}
	painting := frames.painting
	frames.painting = false
	if !painting || !frames.pending {
		return
	}
	delay := frames.pendingDelay
	frames.pending = false
	frames.reasons.Or(uint32(frames.pendingReasons))
	frames.pendingReasons = 0
	now := frames.now()
	if delay > 0 && !frames.last.IsZero() {
		if spent := now.Sub(frames.last); spent > 0 {
			if spent >= delay {
				delay = 0
			} else {
				delay -= spent
			}
		}
	}
	frames.arm(delay, now)
}

// setInterval tells the timer how the window is paced: zero when a presented
// frame blocks until the display takes it, else the display interval. It must
// run on the window thread.
func (frames *frameTimer) setInterval(interval time.Duration) {
	frames.interval = max(interval, 0)
}

// request asks for the next frame after delay, for reason. A presentation-paced window
// holds the request until presented, so the next frame's message is posted to
// an event loop that has drained; otherwise it arms the timer at once, never
// sooner than one display frame, unless a wake-up is already pending. A pending
// wake-up that is later than the one asked for is brought forward, so an
// animation that starts while a slow tick is waiting is not held back by it. It
// must be called from the window thread, which is the timer's only writer.
func (frames *frameTimer) request(delay time.Duration, reason frametrace.Reason) {
	if frames.stopped.Load() {
		return
	}
	if frames.painting && frames.interval <= 0 {
		frames.pendingReasons |= reason
		if !frames.pending || delay < frames.pendingDelay {
			frames.pending, frames.pendingDelay = true, max(delay, 0)
		}
		return
	}
	frames.reasons.Or(uint32(reason))
	now := frames.now()
	base := frames.last
	if base.IsZero() {
		base = now
	}
	frames.arm(delay, base)
}

// spacing is shared by animation timers and input wakes, including on
// displays faster than the fallback safety interval.
func (frames *frameTimer) spacing() time.Duration {
	if frames.interval > 0 {
		return frames.interval
	}
	return minFrameInterval
}

// arm schedules one wake-up delay from base, paced by the display when the
// adapter reported an interval. It must run on the window thread.
func (frames *frameTimer) arm(delay time.Duration, base time.Time) {
	now := frames.now()
	step := max(delay, frames.spacing())
	due := base.Add(step)
	wait := due.Sub(now)
	if wait < 0 {
		wait = 0
	}
	if !frames.armed.CompareAndSwap(false, true) {
		// Stop reports whether the timer was still waiting; if it already
		// fired the wake-up is on its way and the repaint it causes asks again.
		// The reasons of a request that joins a wake-up already on its way
		// stay behind; the redraw it causes takes them (orphans).
		if due.Before(frames.due) && frames.timer.Stop() {
			frames.due = due
			frames.timer.Reset(wait)
		}
		return
	}
	frames.due = due
	if frames.timer == nil {
		frames.timer = time.AfterFunc(wait, frames.fire)
		return
	}
	frames.timer.Reset(wait)
}

func (frames *frameTimer) fire() {
	// The reasons are taken before the timer is disarmed: a request made after
	// this either finds the timer still armed, and the redraw this wake-up
	// causes takes its reasons (orphans), or arms the timer again for its own.
	reasons := frametrace.Reason(frames.reasons.Swap(0))
	frames.armed.Store(false)
	if !frames.stopped.Load() {
		frames.wake(reasons)
	}
}

// orphans takes the reasons of requests that joined a wake-up already on its way
// while the timer is disarmed: no later wake-up will carry them, so the redraw
// running now answers them. It must run on the window thread.
func (frames *frameTimer) orphans() frametrace.Reason {
	if frames.armed.Load() {
		return 0
	}
	return frametrace.Reason(frames.reasons.Swap(0))
}

// stop cancels any pending wake-up. Later requests are ignored.
func (frames *frameTimer) stop() {
	frames.stopped.Store(true)
	if frames.timer != nil {
		frames.timer.Stop()
	}
}

// monotonicClock returns frame times measured from first use. time.Since
// reads the monotonic clock, so wall-clock adjustments never bend a
// transition.
func monotonicClock() func() time.Duration {
	epoch := time.Now()
	return func() time.Duration { return time.Since(epoch) }
}
