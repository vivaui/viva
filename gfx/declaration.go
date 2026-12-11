package gfx

// A page declares its elements, then lays them out and paints them. While only
// the pointer moves over it, what it declares does not change unless the
// declaration itself read what moves with the pointer or with time: the hovered
// control, the clock, an animation in flight, a frame asked for later. The canvas
// notes those reads while a declaration is open, so a page that made none may be
// painted again from its last declaration (see HoverOnly).
//
// The focused, pressed and keyboard-focus controls are not noted: they change
// only with keys and presses, which a page declares again for, and a page that
// paints from its last declaration checks they are what they were.

// BeginDeclaration opens a page's declaration: until EndDeclaration, the reads
// that make it depend on the pointer's hover or on time are noted.
func (canvas *Canvas) BeginDeclaration() {
	canvas.declaring, canvas.volatile = true, false
}

// EndDeclaration closes the declaration and reports whether it read the hovered
// control, the clock or an animation in flight, or asked for a frame: whether it
// has to be declared again for a paint that only the pointer or time asked for.
func (canvas *Canvas) EndDeclaration() (volatile bool) {
	canvas.declaring = false
	return canvas.volatile
}

// noteVolatile records a read that makes the open declaration depend on the
// pointer's hover or on time.
func (canvas *Canvas) noteVolatile() {
	if canvas.declaring {
		canvas.volatile = true
	}
}

// TimeObservation is a canvas-local, nested observation of time-dependent
// painting. It is valid only until EndTimeObservation on the same canvas.
type TimeObservation struct {
	depth   uint32
	prior   bool
	touched int // how many transitions the canvas had touched when it opened
}

// TransitionRef names one piece of transition state the canvas keeps for a
// widget: an animated scalar, a one-shot gesture, a pose or glide, or the
// presence of an overlay. A scope that replays what it painted instead of
// painting it again keeps the state of the widgets it replayed with
// Canvas.RetainTransitions, so the next change of theirs still moves from where
// they are.
type TransitionRef struct {
	ID   ID
	Slot uint8
	Kind uint8
}

const (
	transitionSlot uint8 = iota
	transitionOnce
	transitionPose
	transitionPresence
)

// BeginTimeObservation records whether a retained declaration or paint reads
// the frame clock, requests another frame, or advances a transition, and which
// transitions it touches. Observations nest without allocating.
func (canvas *Canvas) BeginTimeObservation() TimeObservation {
	o := TimeObservation{depth: canvas.timeObservationDepth, prior: canvas.timeObserved, touched: len(canvas.motion.touched)}
	canvas.timeObservationDepth++
	canvas.timeObserved = false
	return o
}

// EndTimeObservation ends the most recently opened observation and reports its
// time dependency, including nested observations, and the transitions it
// touched, including those a nested scope retained. End observations in stack
// order. The transitions are the canvas's own scratch: keep them by copying.
func (canvas *Canvas) EndTimeObservation(o TimeObservation) (observed bool, transitions []TransitionRef) {
	if canvas.timeObservationDepth != o.depth+1 {
		panic("gfx: time observations must end in stack order")
	}
	observed = canvas.timeObserved
	transitions = canvas.motion.touched[o.touched:]
	canvas.timeObservationDepth = o.depth
	canvas.timeObserved = o.prior || observed
	return
}

func (canvas *Canvas) noteTime() {
	if canvas.timeObservationDepth != 0 {
		canvas.timeObserved = true
	}
}

// noteTransition records that the open observations cover the transition state
// of a widget, so that a scope which replays the widget keeps it.
func (canvas *Canvas) noteTransition(kind uint8, id ID, slot uint8) {
	if canvas.timeObservationDepth != 0 {
		canvas.motion.touched = append(canvas.motion.touched, TransitionRef{ID: id, Slot: slot, Kind: kind})
	}
}

// RetainTransitions keeps the transition state of widgets a scope replayed
// instead of painting. Nothing advances and no frame is asked for: the state
// is at rest, or the scope would not have been replayed. State the finished
// paint already dropped is ignored. When an observation is open, the retained
// transitions count as touched by it.
func (canvas *Canvas) RetainTransitions(refs []TransitionRef) {
	state := &canvas.motion
	for i := range refs {
		ref := refs[i]
		switch ref.Kind {
		case transitionSlot:
			state.retainSlot(ref.ID, ref.Slot)
		case transitionOnce:
			state.retainOnce(ref.ID, ref.Slot)
		case transitionPose:
			state.retainPose(ref.ID, ref.Slot)
		case transitionPresence:
			if index := state.presenceFor(ref.ID, ref.Slot); index >= 0 {
				state.presences[index].seen = state.frame
			}
		}
		if canvas.timeObservationDepth != 0 {
			state.touched = append(state.touched, ref)
		}
	}
}

// Interaction returns the hovered, pressed and focused controls and whether the
// focus is shown, without noting a read: for an engine deciding whether what it
// kept still holds, not for a page's declaration.
func (canvas *Canvas) Interaction() (hovered, pressed, focused ID, focusVisible bool) {
	return canvas.hovered, canvas.pressed, canvas.focused, canvas.focusVisible
}

// KeepDeclaredMotion keeps the animated values the last declaration read alive
// through a paint that does not declare: values at rest, which a declaration that
// reads one in flight is not reused over. Without it they would be dropped at the
// end of the paint, and the next change of their target would jump instead of
// moving.
func (canvas *Canvas) KeepDeclaredMotion() {
	state := &canvas.motion
	previous := state.frame - 1
	for i := range state.slots {
		if slot := &state.slots[i]; slot.declared && slot.seen == previous {
			slot.seen = state.frame
		}
	}
	for i := range state.onces {
		if once := &state.onces[i]; once.declared && once.seen == previous {
			once.seen = state.frame
		}
	}
}

// KeepMotion keeps everything animated the last paint read alive through a
// paint that reads none: what a replayed page's painters read, as
// KeepDeclaredMotion keeps what its declaration read. That is every animated
// value (without it the next change of a target jumps instead of moving), and
// the presence of an overlay and the pose of an element only painters draw
// (without it a tooltip or a control's popup starts to leave under a page that
// shows it still).
func (canvas *Canvas) KeepMotion() {
	state := &canvas.motion
	previous := state.frame - 1
	for i := range state.slots {
		if slot := &state.slots[i]; slot.seen == previous {
			slot.seen = state.frame
		}
	}
	for i := range state.onces {
		if once := &state.onces[i]; once.seen == previous {
			once.seen = state.frame
		}
	}
	for i := range state.presences {
		if entry := &state.presences[i]; entry.seen == previous {
			entry.seen = state.frame
		}
	}
	for i := range state.poses {
		if entry := &state.poses[i]; entry.seen == previous {
			entry.seen = state.frame
		}
	}
}

// KeepHitMotions keeps the placement of hits painted inside a moving presence
// for a paint that replays the last one without running its painters, so a
// native overlay anchored to a control stays where the paint shows it. offset
// is where the replay put the hits: how many more (or fewer) hits precede them
// in this paint than in the last.
func (canvas *Canvas) KeepHitMotions(offset int) {
	state := &canvas.motion
	for _, entry := range state.prevHitMotions {
		if index := entry.index + offset; index >= 0 {
			entry.index = index
			state.hitMotions = append(state.hitMotions, entry)
		}
	}
}

// SetHoverOnly tells the canvas whether the coming paint was asked for by the
// pointer's hover, a transition or a timer alone, with nothing reaching the
// application since the last paint. The runtime sets it before every paint.
func (canvas *Canvas) SetHoverOnly(only bool) { canvas.hoverOnly = only }

// HoverOnly reports what SetHoverOnly said of this paint, outside an event pass:
// a page whose last declaration was not volatile may paint from it.
func (canvas *Canvas) HoverOnly() bool {
	return canvas.hoverOnly && !canvas.eventPass && !canvas.hasPointer
}
