package interaction

import "github.com/vivaui/viva/gfx"

// Pinch tracks the active two-finger pinch gesture from PinchBegin through
// PinchEnd. Like AppKit's magnifyWithEvent:, the hit target is chosen once at
// PinchBegin and kept for every PinchChange and PinchEnd of that gesture.
type Pinch struct {
	active    bool
	target    gfx.ID
	x, y      float32
	scale     float32
	modifiers gfx.Modifiers
}

// Active reports whether a pinch gesture is in flight.
func (p *Pinch) Active() bool { return p.active }

// Target returns the hit target chosen at PinchBegin, or zero.
func (p *Pinch) Target() gfx.ID { return p.target }

// Begin starts a pinch on target at x, y. When an earlier pinch never ended,
// prev reports its synthetic PinchEnd so the caller can close it first.
func (p *Pinch) Begin(target gfx.ID, x, y, scale float32, modifiers gfx.Modifiers) (prev gfx.PinchEvent, hadPrev bool) {
	if p.active {
		prev = gfx.PinchEvent{
			Phase: gfx.PinchEnd, Modifiers: p.modifiers,
			X: p.x, Y: p.y, Scale: p.scale, Delta: 1, Target: p.target,
		}
		hadPrev = true
	}
	p.active = true
	p.target = target
	p.x, p.y = x, y
	p.scale = scale
	p.modifiers = modifiers
	return prev, hadPrev
}

// Change updates the active pinch's coordinates, cumulative scale and
// modifiers and returns the target chosen at PinchBegin. An orphan change
// without an active pinch reports false.
func (p *Pinch) Change(x, y, scale float32, modifiers gfx.Modifiers) (gfx.ID, bool) {
	if !p.active {
		return gfx.ID{}, false
	}
	p.x, p.y = x, y
	p.scale = scale
	p.modifiers = modifiers
	return p.target, true
}

// End finishes the active pinch and returns the target chosen at PinchBegin.
// An orphan end without an active pinch reports false.
func (p *Pinch) End() (gfx.ID, bool) {
	if !p.active {
		return gfx.ID{}, false
	}
	target := p.target
	*p = Pinch{}
	return target, true
}

// Cancel ends an active pinch that the window lost before its physical
// PinchEnd (deactivation or focus loss), reporting the synthetic PinchEnd at
// the gesture's last coordinates and cumulative scale.
func (p *Pinch) Cancel() (gfx.PinchEvent, bool) {
	if !p.active {
		return gfx.PinchEvent{}, false
	}
	end := gfx.PinchEvent{
		Phase: gfx.PinchEnd, Modifiers: p.modifiers,
		X: p.x, Y: p.y, Scale: p.scale, Delta: 1, Target: p.target,
	}
	*p = Pinch{}
	return end, true
}
