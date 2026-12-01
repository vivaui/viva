package base

import (
	"time"

	"github.com/vivaui/viva/gfx"
)

// A text caret is lit for CaretBlinkHalf and dark for as long, for as long as it
// is focused in the active window, as every platform's own text field does; a
// window in the background rests lit and asks for no frames. The half period
// matches the terminal cursor's, so an application that blinks both does not
// read as two rhythms.
const CaretBlinkHalf = 530 * time.Millisecond

// CaretBlink is the phase of one text caret, held by the application next to
// the text it belongs to. It decides whether this frame paints the caret and
// asks for the frame that turns it over; the caret itself stays the
// component's, drawn only while Lit reports true.
//
// The zero value is ready and restarting: the first frame paints the caret lit,
// which is what typing looks like. The phase restarts whenever the caret moves
// to another position or the widget loses and regains the keyboard, so the
// caret never goes dark at the moment someone starts typing.
//
// It is not safe for concurrent use, and one CaretBlink serves one caret.
type CaretBlink struct {
	since  time.Duration // when the caret last moved or the keyboard arrived
	anchor int
	seen   bool // since is meaningful: a frame painted this caret focused
}

// Lit reports whether the caret is lit in this frame, and asks for the frame
// that turns it over. anchor is any value that changes when the caret moves,
// such as its byte offset; a different anchor restarts the phase. A canvas
// without a frame clock, a reduced-motion session and a window that is not the
// active one stay lit and ask for nothing.
func (blink *CaretBlink) Lit(canvas *gfx.Canvas, anchor int) bool {
	if !canvas.HasClock() {
		return true
	}
	if !canvas.WindowActive() {
		// The phase restarts lit when the window is active again.
		blink.seen = false
		return true
	}
	now := canvas.Now()
	if !blink.seen || blink.anchor != anchor {
		blink.since, blink.anchor, blink.seen = now, anchor, true
	}
	elapsed := max(now-blink.since, 0)
	if canvas.ReduceMotion() {
		return true
	}
	phase := elapsed % (2 * CaretBlinkHalf)
	if phase < CaretBlinkHalf {
		canvas.RequestFrameIn(CaretBlinkHalf - phase)
		return true
	}
	canvas.RequestFrameIn(2*CaretBlinkHalf - phase)
	return false
}

// Rest forgets the phase, so the next frame that paints the caret focused
// starts it lit. An application calls it while the caret is not painted, such
// as when the field loses the keyboard.
func (blink *CaretBlink) Rest() {
	blink.seen = false
}
