package interaction

import "github.com/vivaui/viva/gfx"

// TrapState summarizes the effective compositing layer and paint-order tail of
// an active modal focus trap across a canvas hit list.
type TrapState struct {
	Scope    gfx.ID
	Layer    uint16
	TailSlot int
}

// ResolveTrap determines the effective compositing layer and paint-order tail
// for trap.
func ResolveTrap(hits []gfx.Hit, trap gfx.ID, trapLayer uint16) TrapState {
	if trap.IsZero() {
		return TrapState{}
	}
	state := TrapState{Scope: trap, Layer: trapLayer}
	if state.Layer == 0 {
		for i := len(hits) - 1; i >= 0; i-- {
			h := &hits[i]
			if !h.Container && h.Scope == trap {
				state.Layer = h.Layer
				break
			}
		}
	}
	for i := len(hits) - 1; i >= 0; i-- {
		h := &hits[i]
		if !h.Container && h.Scope == trap && h.Layer == state.Layer {
			state.TailSlot = i + 1
			break
		}
	}
	return state
}

// Allows reports whether hits[index] is reachable under the active focus trap:
// either no trap is active, the hit belongs to the trapped scope, the hit
// composites on a layer strictly above the trapped scope, or it composites on
// the same overlay layer after the trapped scope finished painting.
func (t TrapState) Allows(hits []gfx.Hit, index int) bool {
	if t.Scope.IsZero() {
		return true
	}
	h := &hits[index]
	if h.Scope == t.Scope {
		return true
	}
	if h.Layer != t.Layer {
		return h.Layer > t.Layer
	}
	return t.Layer > 0 && t.TailSlot > 0 && index >= t.TailSlot
}

// Control finds the control a request names. Labels share their control's ID
// and are not controls, and a region declared by Container has no ID. While a
// modal holds the focus trap, a control behind the trapped scope is inert:
// the semantic tree leaves it out, and a request that still names it finds
// nothing, while non-modal overlays composited on layers above the trap remain
// live.
func Control(hits []gfx.Hit, trap gfx.ID, trapLayer uint16, id gfx.ID) (gfx.Hit, bool) {
	if id.IsZero() {
		return gfx.Hit{}, false
	}
	state := ResolveTrap(hits, trap, trapLayer)
	for index := len(hits) - 1; index >= 0; index-- {
		hit := hits[index]
		if hit.ID == id && !hit.IsLabel && !hit.Block && !hit.Backdrop && !hit.Container &&
			state.Allows(hits, index) {
			return hit, true
		}
	}
	return gfx.Hit{}, false
}
