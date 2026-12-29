package gfx

// A click runs the application's paint once more so that its handlers run (the
// event pass), and what that pass draws is thrown away: a repaint always follows
// it. A page's handlers are asked where its elements are declared, so the pass
// needs the declaration only, unless something asks about the click while it is
// painted, as a control that numbers its own rows does.
//
// The canvas learns which it is from the paint before: a page brackets its
// painters with BeginPainters and EndPainters, and the canvas notes whether one
// of them asked about the control that was pressed then. When none did, the
// runtime delivers the click to the declaration alone (BeginClickDeclaration),
// which leaves the last paint and everything recorded from it as they are.

// clickAsks is what the painters of the last paint asked of the pressed control.
type clickAsks uint8

const (
	clickAsksUnknown clickAsks = iota // no page said its painters ran
	clickAsksNone
	clickAsksSome
)

// BeginPainters says that a page starts to run its painters: what asks about a
// click until EndPainters is a painter, not the declaration.
func (canvas *Canvas) BeginPainters() {
	canvas.painters = true
	if canvas.clickAsks == clickAsksUnknown {
		canvas.clickAsks = clickAsksNone
	}
}

// EndPainters ends BeginPainters. listens says that the page ran painters whose
// needs the canvas cannot see, such as the application's own drawing.
func (canvas *Canvas) EndPainters(listens bool) {
	canvas.painters = false
	if listens {
		canvas.clickAsks = clickAsksSome
	}
}

// noteClickAsk records that a painter asked about the click of the pressed
// control, or of any control.
func (canvas *Canvas) noteClickAsk(pressed bool) {
	if pressed && canvas.painters {
		canvas.clickAsks = clickAsksSome
	}
}

// ClickNeedsOnlyDeclaration reports whether a click on id can be delivered to
// the declaration alone: the last paint showed id pressed, none of its painters
// asked about it, and no overlay was arriving or leaving.
func (canvas *Canvas) ClickNeedsOnlyDeclaration(id ID) bool {
	return canvas.clickAsks == clickAsksNone && !id.IsZero() && canvas.pressed == id &&
		len(canvas.motion.presences) == 0
}

// BeginClickDeclaration opens the event pass of a click for the declaration
// alone: DeclaringClick is true until EndClickDeclaration. The last paint steps
// aside as the previous one, so what was recorded of it is found as in any
// paint, and comes back when the pass ends.
func (canvas *Canvas) BeginClickDeclaration(id ID, info ClickInfo) {
	canvas.BeginEventPass(id, info)
	canvas.clickDeclaration = true
	canvas.timeObservationDepth, canvas.timeObserved = 0, false
	canvas.afterPaint = nil
	canvas.focusRequest, canvas.focusOnce, canvas.focusRelease = ID{}, ID{}, ID{}
	canvas.previous.epoch++
	canvas.swapPrevious()
	state := &canvas.motion
	state.cursor, state.onceAt, state.poseAt = 0, 0, 0
	state.sampled = false // a transition a handler starts, starts now
	state.active = state.clock != nil
}

// EndClickDeclaration ends the pass and puts the last paint back.
func (canvas *Canvas) EndClickDeclaration() {
	canvas.motion.active = false
	canvas.swapPrevious()
	canvas.previous.epoch--
	canvas.clickDeclaration = false
	canvas.EndEventPass()
}

// DeclaringClick reports whether this pass delivers a click to the declaration
// alone: a page declares in it, and neither lays out nor paints.
func (canvas *Canvas) DeclaringClick() bool { return canvas.clickDeclaration }

// HasAfterPaint reports whether a handler of this pass deferred work with
// AfterPaint, which may read where the pass laid its elements out.
func (canvas *Canvas) HasAfterPaint() bool { return len(canvas.afterPaint) != 0 }

// swapPrevious exchanges the lists of this paint and of the one before. A canvas
// that keeps no previous paint has nothing recorded from it, and keeps its lists.
func (canvas *Canvas) swapPrevious() {
	if !canvas.previous.keep {
		return
	}
	old := &canvas.previous.lists
	canvas.rectangles, old.rectangles = old.rectangles, canvas.rectangles
	canvas.triangles, old.triangles = old.triangles, canvas.triangles
	canvas.shadows, old.shadows = old.shadows, canvas.shadows
	canvas.images, old.images = old.images, canvas.images
	canvas.texts, old.texts = old.texts, canvas.texts
	canvas.runs, old.runs = old.runs, canvas.runs
	canvas.hits, old.hits = old.hits, canvas.hits
	canvas.hitTexts, old.hitTexts = old.hitTexts, canvas.hitTexts
	canvas.cursorImageAts, old.cursorImageAts = old.cursorImageAts, canvas.cursorImageAts
	canvas.nativeViews, old.nativeViews = old.nativeViews, canvas.nativeViews
	canvas.hoverHints, old.hoverHints = old.hoverHints, canvas.hoverHints
	canvas.tails, canvas.previous.tails = canvas.previous.tails, canvas.tails
}
