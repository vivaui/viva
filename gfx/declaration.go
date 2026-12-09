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

// SetHoverOnly tells the canvas whether the coming paint was asked for by the
// pointer's hover, a transition or a timer alone, with nothing reaching the
// application since the last paint. The runtime sets it before every paint.
func (canvas *Canvas) SetHoverOnly(only bool) { canvas.hoverOnly = only }

// HoverOnly reports what SetHoverOnly said of this paint, outside an event pass:
// a page whose last declaration was not volatile may paint from it.
func (canvas *Canvas) HoverOnly() bool {
	return canvas.hoverOnly && !canvas.eventPass && !canvas.hasPointer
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
