package interaction

import "github.com/vivaui/viva/gfx"

// Pointer is the press state shared by the native and browser painters. A press
// captures moves and releases on the target it began on even when hover moves
// elsewhere; a click completes only when the press is still on the hovered
// target and the application did not consume it.
type Pointer struct {
	hovered      gfx.ID
	hoveredRole  gfx.Role
	disabled     gfx.ID
	pressed      gfx.ID
	target       gfx.ID
	button       gfx.PointerButton
	pressHandled bool
}

// SetHovered records the hit under the pointer, or zero when there is none.
func (p *Pointer) SetHovered(target gfx.ID) { p.hovered = target }

// SetHoveredRole records the role of the hovered hit.
func (p *Pointer) SetHoveredRole(role gfx.Role) { p.hoveredRole = role }

// SetHoveredDisabled records the disabled hit under the pointer, or zero. It is
// never a press target: it exists so the control can still be described.
func (p *Pointer) SetHoveredDisabled(target gfx.ID) { p.disabled = target }

// HoveredDisabled returns the disabled hit under the pointer.
func (p *Pointer) HoveredDisabled() gfx.ID { return p.disabled }

// Hovered returns the hit under the pointer.
func (p *Pointer) Hovered() gfx.ID { return p.hovered }

// HoveredRole returns the role of the hovered hit.
func (p *Pointer) HoveredRole() gfx.Role { return p.hoveredRole }

// Pressed returns the target of the current press, or zero.
func (p *Pointer) Pressed() gfx.ID { return p.pressed }

// PressTarget returns the captured target: moves and releases go to it until
// the press ends.
func (p *Pointer) PressTarget() gfx.ID { return p.target }

// Down starts a press on the hovered target.
func (p *Pointer) Down(button gfx.PointerButton) {
	p.pressed = p.hovered
	p.target = p.hovered
	p.button = button
	if p.button == gfx.PointerButtonNone {
		p.button = gfx.PointerButtonPrimary
	}
}

// Delivery says which target an event is offered to and whether the press
// captured it. A press itself goes to the hit under the pointer; later moves and
// releases go to the press target.
func (p *Pointer) Delivery(kind gfx.PointerEventKind) (target gfx.ID, captured bool) {
	if kind == gfx.PointerDown || p.target.IsZero() {
		return p.hovered, false
	}
	return p.target, true
}

// NoteHandled records whether the application consumed an event. A consumed
// press keeps its release from also producing a click.
func (p *Pointer) NoteHandled(kind gfx.PointerEventKind, handled bool) {
	if kind == gfx.PointerDown {
		p.pressHandled = handled
	} else if !p.target.IsZero() && handled {
		p.pressHandled = true
	}
}

// Click returns the target a release should click, if the press is still on the
// hovered target, is a primary press, and was not consumed.
func (p *Pointer) Click() (gfx.ID, bool) {
	click := p.button == gfx.PointerButtonPrimary && !p.pressHandled &&
		!p.pressed.IsZero() && p.pressed == p.hovered && p.pressed == p.target
	return p.pressed, click
}

// Up ends the press and keeps hover where it is.
func (p *Pointer) Up() { p.reset() }

// Exit ends the press and clears hover.
func (p *Pointer) Exit() {
	p.reset()
	p.hovered = gfx.ID{}
	p.disabled = gfx.ID{}
}

func (p *Pointer) reset() {
	p.pressed = gfx.ID{}
	p.target = gfx.ID{}
	p.button = gfx.PointerButtonNone
	p.pressHandled = false
}
