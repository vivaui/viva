package interaction

import "github.com/vivaui/viva/gfx"

// Control finds the control a request names. Labels share their control's ID
// and are not controls, and a region declared by Container has no ID. While a
// modal holds the focus trap, a control outside the trapped scope is inert:
// the semantic tree leaves it out, and a request that still names it (one an
// assistive technology queued, or a reference it held, before the modal
// opened) finds nothing.
func Control(hits []gfx.Hit, trap, id gfx.ID) (gfx.Hit, bool) {
	if id.IsZero() {
		return gfx.Hit{}, false
	}
	for index := len(hits) - 1; index >= 0; index-- {
		hit := hits[index]
		if hit.ID == id && !hit.IsLabel && !hit.Block && !hit.Backdrop && !hit.Container &&
			(trap.IsZero() || hit.Scope == trap) {
			return hit, true
		}
	}
	return gfx.Hit{}, false
}
