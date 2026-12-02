package base

import "github.com/vivaui/viva/gfx"

// StateWithin is State together with what the element holds: Hovered, Pressed,
// Focused and FocusVisible are true while the element has them or any element
// declared inside it does, as CSS's :hover takes in an element's descendants
// and :focus-within its focus. It is how a declaration decides to show more of
// a row while the pointer or the keyboard is anywhere on it, its buttons
// included. Ask it after declaring the element's children, which it looks
// through. StateFrom follows a container the same way.
//
// A container's own blank area takes the pointer only with an identity of its
// own: HitWith and gfx.HitOptions.Presentational give it one that only takes the
// pointer, with no accessibility node and no tab stop.
//
//	row := ui.Row(c).HitWith(ui.ID(c), "", gfx.HitOptions{Presentational: true})
//	row.Children(func() { ... })
//	if row.StateWithin().Interacting() { ... }
func (b Box) StateWithin() gfx.State {
	state := b.State()
	within := b.f.stateWithin(b.i)
	state.Hovered = state.Hovered || within.Hovered
	state.Pressed = state.Pressed || within.Pressed
	state.Focused = state.Focused || within.Focused
	state.FocusVisible = state.FocusVisible || within.FocusVisible
	return state
}

// stateWithin is the pointer and keyboard state of element i and what was declared
// inside it: which of the hovered, pressed and focused controls is one of them.
func (f *Frame) stateWithin(i int32) gfx.State {
	canvas := f.Surface
	if canvas == nil {
		return gfx.State{}
	}
	hovered, pressed, focused, visible := canvas.Hovered(), canvas.Pressed(), canvas.Focused(), canvas.FocusVisible()
	var state gfx.State
	// The element and what was declared inside it, through the tree's links: a
	// popup declared inside belongs to no container, so it and what it holds are
	// not reached, while the elements declared after it still are.
	for at := i; at >= 0; {
		n := &f.Nodes[at]
		if !n.ID.IsZero() {
			state.Hovered = state.Hovered || n.ID == hovered
			state.Pressed = state.Pressed || n.ID == pressed
			state.Focused = state.Focused || n.ID == focused
			state.FocusVisible = state.FocusVisible || n.ID == visible
		}
		if n.First >= 0 {
			at = n.First
			continue
		}
		for at != i && f.Nodes[at].Next < 0 {
			at = f.Nodes[at].Parent
		}
		if at == i {
			break
		}
		at = f.Nodes[at].Next
	}
	return state
}
