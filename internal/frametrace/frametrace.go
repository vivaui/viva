// Package frametrace writes one line to standard error for each event a window
// receives and each frame it paints, when the environment variable VIVA_TRACE
// is 1. Each frame line says why the frame was painted, how many times the page
// was painted for it and where its time went, so a developer can find redundant
// redraws and idle wake-ups in a running application: a window that is left
// alone prints nothing.
//
// The trace is for developers looking at one process. It is not part of the
// diagnostic stream (internal/diag): a frame is not a failure, a busy window
// paints a hundred of them a second, and a stream handler or capture ring that
// received them would lose the events it exists for.
//
// # Cost when off
//
// A window holds a *Window, nil unless VIVA_TRACE was set when it opened, and
// every trace call is guarded by that nil check: an untraced window makes no
// clock reads, keeps no counters and allocates nothing. The reasons frames are
// requested for travel with the requests themselves as a bit set (Reason), which
// costs a register OR where the request is made.
//
// # Threading
//
// A Window is used on its window's thread only. Reasons recorded from other
// goroutines go through the window's platform.Waker, which owns their lock.
package frametrace

import (
	"io"
	"os"
	"strconv"
	"sync/atomic"
	"time"
)

// On says whether VIVA_TRACE asked for the trace. It is read once, when the
// program starts; windows opened afterwards are traced when it is set.
var On = enabled(os.Getenv("VIVA_TRACE"))

// enabled reads the variable's value: anything but empty and "0" turns the
// trace on.
func enabled(value string) bool { return value != "" && value != "0" }

// Reason is a set of the causes a frame was painted for. The requests a frame
// answers are merged, so one frame can carry several reasons.
type Reason uint32

const (
	// Open is the first frame of a window.
	Open Reason = 1 << iota
	// Resize is a change of the window's size, or of its full-screen state.
	Resize
	// Scale is a change of the display's pixels per logical pixel.
	Scale
	// Visibility is a window shown again, painting the frame it missed while
	// nobody could see it.
	Visibility
	// Focus is the window gaining or losing the activation or the keyboard.
	Focus
	// Pointer is a mouse, pen or finger event.
	Pointer
	// Key is a key press or release, a shortcut, or a held key's release
	// coming due.
	Key
	// Text is an edit the platform's text input made: typing, an input method's
	// composition, a paste.
	Text
	// Scroll is a wheel, touchpad scroll or pinch.
	Scroll
	// Drop is a drag of files from the system.
	Drop
	// Menu is a command from a menu: the application's menu bar or the system's
	// text menu.
	Menu
	// Accessibility is a request from assistive technology.
	Accessibility
	// Animation is a transition in flight, asking for the next frame at the
	// display's cadence.
	Animation
	// Timer is a frame the page asked for later, such as a caret's next blink
	// or a spinner's next step.
	Timer
	// Invalidate is the application asking from outside a paint: an
	// Invalidator's Invalidate or Post, an embedded web view, a test driver's
	// Paint.
	Invalidate
	// Settings is a change of the desktop's preferences, such as its fonts or
	// reduced motion.
	Settings
	// System is a redraw the platform asked for with no cause recorded in Viva,
	// such as an exposed window.
	System

	reasonCount = iota
)

var reasonNames = [reasonCount]string{
	"open", "resize", "scale", "visibility", "focus", "pointer", "key", "text", "scroll", "drop",
	"menu", "accessibility", "animation", "timer", "invalidate", "settings", "system",
}

// AppendText appends the reasons' names joined by commas, "system" for none.
func (reasons Reason) AppendText(line []byte) []byte {
	if reasons == 0 {
		reasons = System
	}
	first := true
	for index, name := range reasonNames {
		if reasons&(1<<index) == 0 {
			continue
		}
		if !first {
			line = append(line, ',')
		}
		line, first = append(line, name...), false
	}
	return line
}

// String is AppendText as a string.
func (reasons Reason) String() string { return string(reasons.AppendText(nil)) }

// windowCount numbers the traced windows of the process.
var windowCount atomic.Uint32

// retries counts the paints a page took back and did again, for every window of
// the process: they all paint on the one event-loop thread, so a window reads
// the difference across its own frame.
var retries atomic.Uint64

// Retry records that a page took back what it had painted and paints it again
// (see base.Page.Draw). It does nothing unless the trace is on.
func Retry() {
	if On {
		retries.Add(1)
	}
}

// Frame is what a painted frame changed, as the window's publish found it.
type Frame struct {
	// Instances is the number of retained render instances after the frame.
	Instances int
	// Changed is the number of instances the renderer has to upload again;
	// Rebuild says it uploads all of them, and Shrink that the list got shorter.
	Changed         int
	Rebuild, Shrink bool
	// Labels is the number of text labels handed over again, or -1 when they
	// were kept.
	Labels int
	// Payload handed to the platform, excluding retained bitmap pixels.
	Runs, Uploads, Nodes int
	BitmapBytes          int64
	// Accessibility, TextInput and NativeViews say the frame changed the
	// accessibility tree, the platform's text editor or the native views.
	Accessibility, TextInput, NativeViews bool
}

// empty reports a frame that gave the platform nothing to do.
func (frame Frame) empty() bool {
	return frame.Changed == 0 && !frame.Rebuild && !frame.Shrink && frame.Labels < 0 &&
		!frame.Accessibility && !frame.TextInput && !frame.NativeViews
}

// Window traces one window.
type Window struct {
	out io.Writer
	id  uint64
	// line is the line being written, reused for every line.
	line []byte
	// frames numbers the window's frames.
	frames uint64
	// reasons, passes and paint accumulate between frames: the causes noted by
	// events whose frame the platform asks for through a redraw, and the paints
	// run since the previous frame (the event passes of input included).
	reasons Reason
	passes  int
	paint   time.Duration
	// retries is the process's retry count when the previous frame ended.
	retries uint64
	// Only a frame attributed to the latest input can report its age.
	lastInput   time.Time
	inputReason Reason
	// awaitPresent says the platform reports when it has presented a frame
	// (Presented); a frame line then waits for that report, in waiting, and
	// handed is when the frame was handed over.
	awaitPresent bool
	waiting      bool
	handed       time.Time
	// Only nonempty frames contribute to input latency and frame intervals.
	changed                       bool
	waitingInput, previousPresent time.Time
}

// NewWindow starts the trace of a window, writing its lines to out.
func NewWindow(out io.Writer) *Window {
	return &Window{out: out, id: uint64(windowCount.Add(1)), line: make([]byte, 0, 256), retries: retries.Load()}
}

// NewStderrWindow is NewWindow writing to standard error, or nil when the trace
// is off.
func NewStderrWindow() *Window {
	if !On {
		return nil
	}
	return NewWindow(os.Stderr)
}

// AwaitPresent says the platform reports each presented frame with Presented,
// so frame lines include the time it took.
func (window *Window) AwaitPresent() { window.awaitPresent = true }

// begin starts a line for the window: "viva trace: w<id> ".
func (window *Window) begin() []byte {
	window.flush()
	line := append(window.line[:0], "viva trace: w"...)
	line = strconv.AppendUint(line, window.id, 10)
	return append(line, ' ')
}

// write ends a line and writes it.
func (window *Window) write(line []byte) {
	line = append(line, '\n')
	window.line = line
	_, _ = window.out.Write(line)
}

// Opened writes the window's first line: its title and its size in logical
// pixels.
func (window *Window) Opened(title string, width, height int) {
	line := append(window.begin(), "open "...)
	line = strconv.AppendQuote(line, title)
	line = append(line, ' ')
	line = strconv.AppendInt(line, int64(width), 10)
	line = append(line, 'x')
	line = strconv.AppendInt(line, int64(height), 10)
	window.write(line)
}

// Closed writes the window's last line.
func (window *Window) Closed() {
	window.write(append(window.begin(), "close"...))
}

// Event writes a line for an event the window received: the reason it would
// paint for and a detail such as "down" or "hidden", which may be empty.
func (window *Window) Event(reason Reason, detail string) {
	if reason&(Pointer|Key|Text|Scroll|Drop|Menu|Accessibility) != 0 {
		window.lastInput, window.inputReason = time.Now(), reason
	}
	line := append(window.begin(), "event "...)
	line = reason.AppendText(line)
	if detail != "" {
		line = append(line, ' ')
		line = append(line, detail...)
	}
	window.write(line)
}

// Resized writes the line of a resize event: the new size in logical pixels and
// the display scale, zero when the platform does not report it.
func (window *Window) Resized(width, height, scale float32) {
	line := append(window.begin(), "event resize "...)
	line = strconv.AppendFloat(line, float64(width), 'f', -1, 32)
	line = append(line, 'x')
	line = strconv.AppendFloat(line, float64(height), 'f', -1, 32)
	if scale > 0 {
		line = append(line, '@')
		line = strconv.AppendFloat(line, float64(scale), 'f', -1, 32)
	}
	window.write(line)
}

// Note records a reason for the next frame: the cause of an event whose frame
// the platform asks for itself, after the event.
func (window *Window) Note(reason Reason) { window.reasons |= reason }

// Painted records one run of the page's paint, and how long it took.
func (window *Window) Painted(took time.Duration) {
	window.passes++
	window.paint += took
}

// Skipped writes the line of a wake whose paint was skipped because nobody can
// see the window, with the reasons it was woken for.
func (window *Window) Skipped(reasons Reason) {
	reasons |= window.reasons
	window.reasons, window.inputReason = 0, 0
	line := append(window.begin(), "skip hidden reason="...)
	window.write(reasons.AppendText(line))
}

// Frame writes the line of a painted frame: the reasons noted since the last
// frame, the paints run for it, how long they and the publish took, and what
// it changed. When the platform reports presentation the line waits for
// Presented, which adds the present time.
func (window *Window) Frame(publish time.Duration, frame Frame) {
	reasons := window.reasons
	input := reasons&window.inputReason != 0
	var age time.Duration
	if input {
		age = time.Since(window.lastInput)
	}
	window.inputReason = 0
	retried := retries.Load()
	window.frames++
	line := append(window.begin(), "frame "...)
	line = strconv.AppendUint(line, window.frames, 10)
	line = append(line, " reason="...)
	line = reasons.AppendText(line)
	line = append(line, " passes="...)
	line = strconv.AppendInt(line, int64(window.passes), 10)
	line = append(line, " retries="...)
	line = strconv.AppendUint(line, retried-window.retries, 10)
	line = appendMilliseconds(append(line, " paint="...), window.paint)
	line = appendMilliseconds(append(line, " publish="...), publish)
	if input {
		line = appendMilliseconds(append(line, " input-age="...), age)
	}
	line = append(line, " instances="...)
	line = strconv.AppendInt(line, int64(frame.Instances), 10)
	line = append(line, " changed="...)
	if frame.Rebuild {
		line = append(line, "all"...)
	} else {
		line = strconv.AppendInt(line, int64(frame.Changed), 10)
	}
	if frame.Shrink {
		line = append(line, " shrink"...)
	}
	if frame.Labels >= 0 {
		line = append(line, " labels="...)
		line = strconv.AppendInt(line, int64(frame.Labels), 10)
		if frame.Runs > 0 {
			line = strconv.AppendInt(append(line, " runs="...), int64(frame.Runs), 10)
		}
		if frame.Uploads > 0 {
			line = strconv.AppendInt(append(line, " bitmap-uploads="...), int64(frame.Uploads), 10)
			line = strconv.AppendInt(append(line, " bitmap-bytes="...), frame.BitmapBytes, 10)
		}
	}
	if frame.Accessibility {
		line = strconv.AppendInt(append(line, " accessibility nodes="...), int64(frame.Nodes), 10)
	}
	if frame.TextInput {
		line = append(line, " text-input"...)
	}
	if frame.NativeViews {
		line = append(line, " native-views"...)
	}
	if frame.empty() {
		line = append(line, " empty"...)
	}
	window.reasons, window.passes, window.paint, window.retries = 0, 0, 0, retried
	if window.awaitPresent {
		window.line, window.waiting, window.handed = line, true, time.Now()
		window.changed = !frame.empty()
		window.waitingInput = time.Time{}
		if input && window.changed {
			window.waitingInput = window.lastInput
		}
		return
	}
	window.write(line)
}

// Presented completes the waiting frame line with the time from the frame's
// handover to its presentation, and writes it.
func (window *Window) Presented() {
	if !window.waiting {
		return
	}
	window.waiting = false
	now := time.Now()
	line := appendMilliseconds(append(window.line, " present="...), now.Sub(window.handed))
	if !window.waitingInput.IsZero() {
		line = appendMilliseconds(append(line, " input-to-present="...), now.Sub(window.waitingInput))
	}
	if window.changed {
		if !window.previousPresent.IsZero() {
			line = appendMilliseconds(append(line, " present-interval="...), now.Sub(window.previousPresent))
		}
		window.previousPresent = now
	}
	window.write(line)
}

// flush writes a frame line still waiting for a presentation the platform did
// not report, without the present time.
func (window *Window) flush() {
	if window.waiting {
		window.waiting = false
		window.write(window.line)
	}
}

// appendMilliseconds appends a duration in milliseconds with three decimals.
func appendMilliseconds(line []byte, duration time.Duration) []byte {
	line = strconv.AppendFloat(line, float64(duration)/float64(time.Millisecond), 'f', 3, 64)
	return append(line, "ms"...)
}
