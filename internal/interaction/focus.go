package interaction

import (
	"cmp"
	"slices"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/input"
)

// Focus owns the hit-region topology and the keyboard state that follows from
// it. A painter fills it from the canvas after each paint and asks it to apply
// focus results from event handlers. The zero value is ready to use.
type Focus struct {
	router         input.Router
	focused        gfx.ID
	keyboardFocus  bool
	initialRing    bool
	pendingFocus   gfx.ID
	pendingVisible bool
	// focusClaim is the non-modal focus request already honored, so a popover
	// painted every frame does not pull focus back after the user leaves it.
	focusClaim gfx.ID
	// carried is a request made while handling a click or a shortcut. The event
	// pass paints with it, but the repaint that follows begins with a new frame
	// and would clear it before Sync reads the published paint.
	carried     gfx.ID
	carriedOnce gfx.ID
	escape      gfx.ID
	// painted is the hit list of the previous paint, so a newly appearing
	// Autofocus hit takes the keyboard once. scratch is the next list.
	painted []gfx.ID
	scratch []gfx.ID
	// returns are the non-modal scopes that give the focus back as they close
	// (Canvas.ReturnFocus), as of the last Sync.
	returns []focusReturn
}

// focusReturn is one open non-modal scope: where the focus goes back to when it
// closes, and whether the focus was inside it at the last Sync.
type focusReturn struct {
	scope, to gfx.ID
	inside    bool
}

// Router exposes the retained input router for hit testing, press routing and
// key traversal.
func (f *Focus) Router() *input.Router { return &f.router }

// Focused returns the target that owns the keyboard, or zero.
func (f *Focus) Focused() gfx.ID { return f.focused }

// KeyboardFocus reports whether the focused control shows its ring.
func (f *Focus) KeyboardFocus() bool { return f.keyboardFocus || f.initialRing }

// SetKeyboardFocus changes how focus is presented without moving it.
func (f *Focus) SetKeyboardFocus(visible bool) { f.keyboardFocus, f.initialRing = visible, false }

// Carry keeps the focus request the paint that just ended as an event pass made,
// so the repaint that follows applies it. Canvas.Reset clears a request between
// paints, and Sync reads only the paint it publishes. A request the repaint
// makes itself replaces this one.
func (f *Focus) Carry(canvas *gfx.Canvas) {
	if request := canvas.TakeFocusOnce(); !request.IsZero() {
		f.carriedOnce = request
	}
	// A channel that carries no request leaves the one a channel before it in
	// the same event made: deliverPointer then deliverClick, each carrying.
	if request := canvas.FocusRequest(); !request.IsZero() {
		f.carried = request
	}
}

// Carries reports whether an event-pass focus request waits for the next Sync.
func (f *Focus) Carries() bool { return !f.carried.IsZero() || !f.carriedOnce.IsZero() }

// PendingFocus returns a target whose paint-time reveal is not resolved yet.
func (f *Focus) PendingFocus() gfx.ID { return f.pendingFocus }

// PaintTarget is the focus a paint should announce: a pending target wins,
// because a virtualized list has to lay out around it before the hit exists.
func (f *Focus) PaintTarget() (gfx.ID, bool) {
	if !f.pendingFocus.IsZero() {
		return f.pendingFocus, f.pendingVisible
	}
	return f.focused, f.KeyboardFocus()
}

// EscapeTarget returns the control Escape dismisses, or zero.
func (f *Focus) EscapeTarget() gfx.ID { return f.escape }

// WasPainted reports whether the previous paint declared a hit with this ID.
func (f *Focus) WasPainted(id gfx.ID) bool {
	for _, previous := range f.painted {
		if previous == id {
			return true
		}
	}
	return false
}

// Sync rebuilds the routing regions from canvas, moves focus for a newly
// appeared Autofocus hit, honors a canvas focus request, and resolves a pending
// target. Callers paint again when the focused target changed.
func (f *Focus) Sync(canvas *gfx.Canvas) {
	before := f.focused
	regions := f.router.RegionBuffer()
	scope := canvas.TrappedFocusScope()
	trapLayer := canvas.TrappedFocusLayer()
	hits := canvas.Hits()
	// A semantic container has no pointer region. Size both buffers from the
	// actual population on first use. Subsequent frames can reuse the storage.
	if len(hits) > 0 && cap(regions) == 0 && cap(f.scratch) == 0 {
		nr, ids := 0, 0
		for i := range hits {
			h := &hits[i]
			if !h.Container {
				nr++
			}
			if !h.ID.IsZero() {
				ids++
			}
		}
		regions = slices.Grow(regions, nr)
		f.scratch = slices.Grow(f.scratch[:0], ids)
	}
	for index := range hits {
		hit := &hits[index]
		if hit.Container {
			continue // semantic regions are not interaction targets
		}
		if !hit.DialogFooter.IsZero() && !hit.Disabled && !hit.SkipTab && hit.Focusable && (scope.IsZero() || hit.Scope == scope) {
			f.router.AddFooterButton(hit.DialogFooter, hit.ID)
		}
		regions = append(regions, input.Region{
			Target:                input.Target(hit.ID),
			Bounds:                input.Rect{X: hit.Bounds.X, Y: hit.Bounds.Y, Width: hit.Bounds.Width, Height: hit.Bounds.Height},
			Scope:                 hit.Scope,
			Focusable:             hit.Focusable,
			Role:                  hit.Role,
			SkipTab:               hit.SkipTab,
			Disabled:              hit.Disabled,
			FocusableDisabled:     hit.FocusableDisabled,
			SecondaryWhenDisabled: hit.SecondaryWhenDisabled,
			Blocks:                hit.Block,
			BlockSurface:          hit.BlockSurface,
			Label:                 hit.IsLabel,
			Backdrop:              hit.Backdrop,
			TakesEdge:             hit.TakesEdge,
			MovesWindow:           hit.MovesWindow,
			PassSecondary:         hit.PassSecondary, PassPrimary: hit.PassPrimary,
			Layer: hit.Layer,
		})
	}
	// Hits are declared in the order the code paints, which is not the order
	// the layers composite in: a popup on a higher layer is often painted
	// before the field it covers. The front-most region must be the one on the
	// highest layer, and within a layer the last declared.
	if !slices.IsSortedFunc(regions, compareRegionLayers) {
		slices.SortStableFunc(regions, compareRegionLayers)
	}
	f.router.SetRegions(regions)
	f.syncReturns(canvas.FocusReturns(), before)
	initial := canvas.InitialFocus()
	newScope := scope != f.router.ActiveScope()
	placed := f.router.SetActiveScopeLayer(scope, trapLayer, input.Target(initial))
	f.applyAutofocus(hits)
	request := canvas.FocusRequest()
	once := canvas.TakeFocusOnce()
	if once.IsZero() && (request.IsZero() || request == f.focusClaim) {
		once = f.carriedOnce
	}
	f.carriedOnce = gfx.ID{}
	carried := false
	if request.IsZero() && !f.carried.IsZero() {
		request, carried = f.carried, true
	}
	f.carried = gfx.ID{}
	if !request.IsZero() {
		// A carried request is a fresh one from a click or a shortcut, so it is
		// applied even when it names the target an earlier paint already claimed.
		if carried || request != f.focusClaim {
			if focused, ok := f.router.Focused(); ok && focused == input.Target(request) {
				f.focusClaim = request
			} else if f.router.Focus(input.Target(request)) {
				f.focusClaim = request
			}
		}
	} else {
		f.focusClaim = gfx.ID{}
	}
	if !once.IsZero() {
		f.router.Focus(input.Target(once))
	}
	if !f.pendingFocus.IsZero() {
		target := input.Target(f.pendingFocus)
		f.router.Focus(target)
		if focused, ok := f.router.Focused(); ok && focused == target {
			f.keyboardFocus = f.pendingVisible
		}
		f.pendingFocus = gfx.ID{}
		f.pendingVisible = false
	}
	if release := canvas.FocusRelease(); !release.IsZero() {
		if focused, ok := f.router.Focused(); ok && focused == input.Target(release) {
			f.router.Blur()
		}
	}
	f.escape = canvas.EscapeTarget()
	f.refresh()
	// The ring belongs to the scope's initial placement, independently of how
	// the opener was focused. Do not give it to the opener on return.
	if newScope || placed {
		f.initialRing = !scope.IsZero() && canvas.InitialFocusVisible() && !initial.IsZero() && f.focused == initial
	} else if f.focused != before {
		f.initialRing = false
	}
	f.noteInside()
}

// syncReturns gives the focus back for the non-modal scopes that closed since the
// last Sync, and notes the ones that opened, with the focus they found (before).
func (f *Focus) syncReturns(declared []gfx.ID, before gfx.ID) {
	kept := f.returns[:0]
	for _, open := range f.returns {
		if slices.Contains(declared, open.scope) {
			kept = append(kept, open)
			continue
		}
		// The focus goes back when it was inside, or went nowhere; focus the user
		// moved to another control outside stays there.
		if _, ok := f.router.Focused(); open.inside || !ok {
			f.router.Focus(input.Target(open.to))
		}
	}
	f.returns = kept
	for _, scope := range declared {
		if !slices.ContainsFunc(f.returns, func(open focusReturn) bool { return open.scope == scope }) {
			f.returns = append(f.returns, focusReturn{scope: scope, to: before})
		}
	}
}

// noteInside records, for each open returning scope, whether the focus is in it.
func (f *Focus) noteInside() {
	if len(f.returns) == 0 {
		return
	}
	var scope gfx.ID
	if !f.focused.IsZero() {
		for _, region := range f.router.Regions() {
			if region.Target == input.Target(f.focused) {
				scope = region.Scope
				break
			}
		}
	}
	for index := range f.returns {
		f.returns[index].inside = !scope.IsZero() && f.returns[index].scope == scope
	}
}

// Apply carries out the focus part of an event result. It reports whether the
// focused target or the presentation of focus changed.
func (f *Focus) Apply(result gfx.EventResult) bool {
	before, beforeVisible := f.focused, f.KeyboardFocus()
	if result.Blur {
		f.pendingFocus = gfx.ID{}
		f.pendingVisible = false
		f.router.Blur()
	} else if !result.Focus.IsZero() {
		if f.router.Focus(input.Target(result.Focus)) {
			f.pendingFocus = gfx.ID{}
			f.pendingVisible = false
		} else if focused, ok := f.router.Focused(); !ok || focused != result.Focus {
			// The event may have revealed this hit. Resolve it against the hit
			// list produced by the repaint instead of making the application
			// stage focus through a second event.
			f.pendingFocus = result.Focus
			f.pendingVisible = result.FocusVisible
		}
	}
	f.refresh()
	if f.focused != before {
		f.SetKeyboardFocus(result.FocusVisible && !f.focused.IsZero())
	} else if !result.Focus.IsZero() || result.Blur {
		f.SetKeyboardFocus(result.FocusVisible && !f.focused.IsZero())
	}
	return f.focused != before || f.KeyboardFocus() != beforeVisible || !f.pendingFocus.IsZero()
}

// PointerDown applies the focus rule of a press: the hit under the pointer takes
// focus, a press on empty space clears it unless a focus scope is active, and a
// pointer never shows the keyboard ring.
func (f *Focus) PointerDown(x, y float32, target gfx.ID) {
	f.router.PointerDown(x, y)
	if target.IsZero() && f.router.ActiveScope().IsZero() {
		f.router.Blur()
	}
	f.refresh()
	f.SetKeyboardFocus(false)
}

// Refresh copies the router's current focus into the cached value. Callers use
// it after a key traversal, which moves focus inside the router.
func (f *Focus) Refresh() { f.refresh() }

// Trim releases capacity left behind by a previous, much larger page.
func (f *Focus) Trim() {
	// Publishing a frame with unchanged hits keeps the existing spatial index.
	regions := f.router.Regions()
	if trimmed := trimCapacity(regions); cap(trimmed) != cap(regions) {
		f.router.SetRegions(trimmed)
	}
	f.painted = trimCapacity(f.painted)
	f.scratch = trimCapacity(f.scratch)
}

func (f *Focus) refresh() {
	if focused, ok := f.router.Focused(); ok {
		f.focused = focused
	} else {
		f.focused = gfx.ID{}
	}
}

// applyAutofocus moves the keyboard to the first hit that asks for it and was
// not painted last time. A trapped focus scope keeps its own say.
func (f *Focus) applyAutofocus(hits []gfx.Hit) {
	next := f.scratch[:0]
	focused := false
	for index := range hits {
		hit := &hits[index]
		if !focused && hit.Autofocus && !hit.ID.IsZero() && !f.WasPainted(hit.ID) {
			if f.router.Focus(input.Target(hit.ID)) {
				focused = true
			}
		}
		if !hit.ID.IsZero() {
			next = append(next, hit.ID)
		}
	}
	f.scratch = next
	f.painted, f.scratch = next, f.painted[:0]
}

func compareRegionLayers(left, right input.Region) int {
	return cmp.Compare(left.Layer, right.Layer)
}

// trimCapacity is the shared retention rule: a buffer that stayed near its
// capacity keeps it, so a page that hovers around a size never reallocates.
func trimCapacity[T any](items []T) []T {
	const minCapacity = 4096
	const ratio = 4
	if cap(items) <= minCapacity || len(items)*ratio >= cap(items) {
		return items
	}
	next := make([]T, len(items), max(len(items)*2, minCapacity/64))
	copy(next, items)
	return next
}
