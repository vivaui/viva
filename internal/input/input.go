package input

import (
	"sync/atomic"

	"github.com/vivaui/viva/gfx"
)

// Target is a stable application-defined interaction identity.
type Target = gfx.ID

// Rect is an axis-aligned logical-pixel hit region.
type Rect struct {
	X      float32
	Y      float32
	Width  float32
	Height float32
}

// Region describes one interaction target in back-to-front paint order.
type Region struct {
	Target    Target
	Bounds    Rect
	Scope     gfx.ID
	Focusable bool
	Disabled  bool
	// FocusableDisabled keeps a disabled region focusable (but inert), as a
	// disabled accordion or tab trigger is.
	FocusableDisabled bool
	// SecondaryWhenDisabled lets a disabled region take a secondary press (see
	// gfx.HitOptions.SecondaryWhenDisabled). No other press or key reaches it.
	SecondaryWhenDisabled bool
	// Role is the semantic role the region declared. The router uses it to
	// decide which keys activate the focused control: a button takes Enter and
	// Space, a checkbox only Space, a slider neither.
	Role gfx.Role
	// SkipTab keeps a focusable region out of Tab traversal while leaving it
	// reachable by arrows and explicit Focus.
	SkipTab bool
	// Blocks makes the region opaque: presses inside it reach no target
	// behind it. Target is zero.
	Blocks bool
	// BlockSurface marks a Blocks region that also says whether the pointer is on
	// it (see gfx.Canvas.BlockSurface): PointerAt reports it, while a press still
	// reaches nothing and no tab stop lands on it.
	BlockSurface bool
	// Label makes the region a label of Target: a press on it focuses the
	// target's own focusable region. It is not focusable itself.
	Label bool
	// Backdrop marks a region that is not a control (see gfx.HitOptions): it
	// takes presses like any other, but PressAt does not count it as one.
	Backdrop bool
	// MovesWindow marks a region a custom-titlebar window is moved from (see
	// gfx.Canvas.MoveRegion). Target is zero; it is never a hit target.
	MovesWindow bool
	// TakesEdge marks a control that keeps the window's resize edge for itself
	// where it reaches the border (see gfx.HitOptions.TakesEdge): the edge under
	// it yields the press to the control instead of resizing the window.
	TakesEdge bool
	// PassSecondary marks a Backdrop that hands a secondary press on to what lies
	// beneath once it is dismissed (see gfx.HitOptions).
	PassSecondary bool
	// PassPrimary marks a Backdrop that hands a primary press on to what lies
	// beneath after dismissing its overlay.
	PassPrimary bool
	// Layer is the compositing layer the region was declared on. SetRegions
	// expects regions ordered back to front, so a caller sorts them by it.
	Layer uint16
}

// Key is the internal alias of the public normalized keyboard identity.
type Key = gfx.Key

const (
	KeyUnknown   = gfx.KeyUnknown
	KeyTab       = gfx.KeyTab
	KeyEnter     = gfx.KeyEnter
	KeySpace     = gfx.KeySpace
	KeyEscape    = gfx.KeyEscape
	KeyLeft      = gfx.KeyLeft
	KeyRight     = gfx.KeyRight
	KeyUp        = gfx.KeyUp
	KeyDown      = gfx.KeyDown
	KeyHome      = gfx.KeyHome
	KeyEnd       = gfx.KeyEnd
	KeyBackspace = gfx.KeyBackspace
	KeyDelete    = gfx.KeyDelete
	KeyPageUp    = gfx.KeyPageUp
	KeyPageDown  = gfx.KeyPageDown
	KeyInsert    = gfx.KeyInsert
	KeyF1        = gfx.KeyF1
	KeyF2        = gfx.KeyF2
	KeyF3        = gfx.KeyF3
	KeyF4        = gfx.KeyF4
	KeyF5        = gfx.KeyF5
	KeyF6        = gfx.KeyF6
	KeyF7        = gfx.KeyF7
	KeyF8        = gfx.KeyF8
	KeyF9        = gfx.KeyF9
	KeyF10       = gfx.KeyF10
	KeyF11       = gfx.KeyF11
	KeyF12       = gfx.KeyF12

	KeyShiftLeft    = gfx.KeyShiftLeft
	KeyShiftRight   = gfx.KeyShiftRight
	KeyControlLeft  = gfx.KeyControlLeft
	KeyControlRight = gfx.KeyControlRight
	KeyAltLeft      = gfx.KeyAltLeft
	KeyAltRight     = gfx.KeyAltRight
	KeyMetaLeft     = gfx.KeyMetaLeft
	KeyMetaRight    = gfx.KeyMetaRight
	KeyCapsLock     = gfx.KeyCapsLock
)

// Modifiers is a bitset of active keyboard modifiers.
type Modifiers = gfx.Modifiers

const (
	ModifierShift   = gfx.ModifierShift
	ModifierControl = gfx.ModifierControl
	ModifierAlt     = gfx.ModifierAlt
	ModifierMeta    = gfx.ModifierMeta
)

// KeyEvent is a normalized keyboard event.
type KeyEvent struct {
	Key       Key
	Modifiers Modifiers
	Repeat    bool
}

// Result reports state changes and semantic activation caused by an event.
type Result struct {
	Target          Target
	FocusChanged    bool
	Activated       bool
	FooterTraversal bool
}

// Router retains hit regions and keyboard focus independently from platform
// event objects.
type Router struct {
	regions            []Region
	blocks             []regionBlock
	scans              uint32
	focused            Target
	focusedSlot        uint32
	activeScope        gfx.ID
	activeLayer        uint16
	effectiveTrapLayer uint16
	activeTailSlot     uint32
	// activeInitial is the initial target announced with the active scope, to
	// tell a dialog that replaces another in the same scope from one that is
	// merely announced again.
	activeInitial Target
	returnFocus   Target
	footerButtons []footerButton
}

type footerButton struct {
	row, button gfx.ID
}

// RegionBuffer is the router's region list emptied, to build the next list in
// and hand back with SetRegions, so the regions are kept once and never copied.
// It also clears the previous paint's footer membership.
// The router routes nothing until it has them back.
func (router *Router) RegionBuffer() []Region {
	router.footerButtons = router.footerButtons[:0]
	return router.regions[:0]
}

// AddFooterButton records an enabled member of the active dialog's footer
// in paint order. Other regions need no row identity.
func (router *Router) AddFooterButton(row, button gfx.ID) {
	router.footerButtons = append(router.footerButtons, footerButton{row, button})
}

// SetRegions replaces the paint-order hit regions, preserving a still-valid
// focused target. The router keeps regions as given, without a copy: the caller
// must not change the slice afterwards.
func (router *Router) SetRegions(regions []Region) {
	router.regions = regions
	router.scans = 0
	router.blocks = router.blocks[:0]
	if cap(router.blocks) > 64 && cap(router.blocks)*regionBlockSize > 4*len(regions) {
		router.blocks = nil
	}
	router.updateEffectiveTrapLayer()
	if router.focused.IsZero() {
		router.focusedSlot = 0
		return
	}
	// A target can have several regions; the focus stays on the one it was on
	// while that one still holds it, so Tab goes on from there instead of
	// starting over from the target's first region.
	if slot := router.focusedSlot; slot > 0 && int(slot) <= len(regions) {
		if region := regions[slot-1]; region.Target == router.focused && router.focusAvailableRegion(int(slot-1), region) {
			return
		}
	}
	router.focusedSlot = 0
	for index, region := range router.regions {
		if region.Target == router.focused && router.focusAvailableRegion(index, region) {
			router.focusedSlot = uint32(index + 1)
			break
		}
	}
	if router.focusedSlot == 0 {
		router.focused = gfx.ID{}
	}
}

// Regions returns the current back-to-front regions. The result is invalidated
// by the next SetRegions call.
func (router *Router) Regions() []Region {
	return router.regions
}

// Consecutive regions tend to occupy the same row or panel. Keep paint
// order intact and reject whole groups which cannot contain the point.
// Store the far edges directly: reconstructing them from a union's width
// could round them inward. Invalid rectangles cannot enlarge a group.
const regionBlockSize = 64

type regionBlock struct{ left, top, right, bottom float32 }

func (router *Router) indexRegions() {
	end, _ := router.front()
	for start := 0; start < end; start += regionBlockSize {
		var b regionBlock
		empty := true
		for i := start; i < start+regionBlockSize; i++ {
			r := router.regions[i].Bounds
			right, bottom := r.X+r.Width, r.Y+r.Height
			if !(r.X < right && r.Y < bottom) {
				continue
			}
			if empty {
				b = regionBlock{r.X, r.Y, right, bottom}
				empty = false
				continue
			}
			b.left = min(b.left, r.X)
			b.top = min(b.top, r.Y)
			b.right = max(b.right, right)
			b.bottom = max(b.bottom, bottom)
		}
		router.blocks = append(router.blocks, b)
	}
}

// Scan the frontmost partial group directly. In particular, a backdrop
// or a topmost button answers without a lookup or any index maintenance.
func (router *Router) front() (int, int) {
	n := len(router.regions)
	if n < 8*regionBlockSize {
		return 0, n
	}
	return (n - 1) &^ (regionBlockSize - 1), n
}

// A new layout queried once is cheaper to scan. Only index a large
// layout after several queries have reached beyond the frontmost group.
func (router *Router) candidates(end int, x, y float32) (int, int) {
	if end == 0 {
		return 0, 0
	}
	// SetRegions has exclusive ownership. Concurrent readers of a stable
	// layout keep scanning until one reader publishes the finished index.
	const building, ready = 4, 5
	if n := atomic.LoadUint32(&router.scans); n != ready {
		if n >= building || !atomic.CompareAndSwapUint32(&router.scans, n, n+1) || n+1 < building {
			return 0, end
		}
		router.indexRegions()
		atomic.StoreUint32(&router.scans, ready)
	}
	for end > 0 {
		k := (end - 1) / regionBlockSize
		b := &router.blocks[k]
		if x >= b.left && y >= b.top && x < b.right && y < b.bottom {
			return k * regionBlockSize, end
		}
		end = k * regionBlockSize
	}
	return 0, 0
}

// HitTest returns the front-most enabled target containing the point.
func (router *Router) HitTest(x float32, y float32) (Target, bool) {
	index, ok := router.hitTestIndex(x, y)
	if !ok {
		return gfx.ID{}, false
	}
	return router.regions[index].Target, true
}

// HitTestRegion returns the front-most enabled region containing the point,
// including the focus scope it was declared in.
func (router *Router) HitTestRegion(x float32, y float32) (Region, bool) {
	index, ok := router.hitTestIndex(x, y)
	if !ok {
		return Region{}, false
	}
	return router.regions[index], true
}

// PointerHit separates the event target from the frontmost disabled
// control that may show a hint. A zero target never takes a press.
type PointerHit struct {
	Region
	OnSurface       bool
	HoveredDisabled Target
}

// PointerAt resolves both answers in one front-to-back walk. A label can
// route a press but is transparent to the disabled-control hint. A disabled
// region can show its own hint while routing a press to a control below.
func (router *Router) PointerAt(x, y float32, secondaryPress bool) (hit PointerHit) {
	for low, high := router.front(); high > 0; low, high = router.candidates(low, x, y) {
		for i := high - 1; i >= low; i-- {
			r := &router.regions[i]
			if !contains(r.Bounds, x, y) || !router.regionAvailable(i, *r) {
				continue
			}
			if r.Blocks {
				hit.OnSurface = hit.Target.IsZero() && r.BlockSurface
				return hit
			}
			if r.Target.IsZero() {
				continue
			}
			if r.Disabled && !r.Label && hit.HoveredDisabled.IsZero() {
				hit.HoveredDisabled = r.Target
			}
			if hit.Target.IsZero() && (!r.Disabled || secondaryPress && r.SecondaryWhenDisabled) {
				hit.Region = *r
			}
			if !hit.Target.IsZero() && (!r.Label || !hit.HoveredDisabled.IsZero()) {
				return hit
			}
		}
	}
	return hit
}

func (router *Router) updateEffectiveTrapLayer() {
	if router.activeScope.IsZero() {
		router.effectiveTrapLayer = 0
		router.activeTailSlot = 0
		return
	}
	layer := router.activeLayer
	if layer == 0 {
		for index := len(router.regions) - 1; index >= 0; index-- {
			if router.regions[index].Scope == router.activeScope {
				layer = router.regions[index].Layer
				break
			}
		}
	}
	var tail uint32
	for index := len(router.regions) - 1; index >= 0; index-- {
		r := &router.regions[index]
		if r.Layer < layer {
			break
		}
		if r.Scope == router.activeScope && r.Layer == layer {
			tail = uint32(index + 1)
			break
		}
	}
	router.effectiveTrapLayer = layer
	router.activeTailSlot = tail
}

func (router *Router) regionAvailable(index int, region Region) bool {
	if router.activeScope.IsZero() || region.Scope == router.activeScope {
		return true
	}
	if region.Layer != router.effectiveTrapLayer {
		return region.Layer > router.effectiveTrapLayer
	}
	return router.effectiveTrapLayer > 0 && router.activeTailSlot > 0 && index >= int(router.activeTailSlot)
}

// TouchPoint is where a finger that touched at x, y presses. A fingertip is about 44
// logical pixels across and a control may be smaller, so a touch that lands near a
// small control, not on it, presses the control rather than what is behind it: the
// control's region reaches out to minSize in each direction it falls short in. The
// point moves only into a control painted in front of whatever the touch is on, and
// only if that is no small control itself (it is the finger's choice), nor a surface that blocks; of several
// controls in reach the nearest wins, the front-most on a tie. Anywhere else the
// point is returned as it is.
func (router *Router) TouchPoint(x, y, minSize float32) (float32, float32) {
	floor := -1 // regions at this index and behind are not in reach
	for index := len(router.regions) - 1; index >= 0; index-- {
		region := router.regions[index]
		if !contains(region.Bounds, x, y) {
			continue
		}
		if region.Blocks {
			if router.regionAvailable(index, region) {
				floor = index
				break
			}
			continue
		}
		if router.hitAvailable(index, region) {
			if !region.Backdrop && needsReach(region.Bounds, minSize) {
				return x, y // on a small control: that is what the finger chose
			}
			floor = index
			break
		}
	}
	best, bestDistance := -1, float32(0)
	for index := len(router.regions) - 1; index > floor; index-- {
		region := router.regions[index]
		if region.Blocks || region.Backdrop || region.Label || region.MovesWindow || !router.hitAvailable(index, region) ||
			!needsReach(region.Bounds, minSize) {
			continue
		}
		reach := reached(region.Bounds, minSize)
		if !contains(reach, x, y) {
			continue
		}
		if distance := distanceTo(region.Bounds, x, y); best < 0 || distance < bestDistance {
			best, bestDistance = index, distance
		}
	}
	if best < 0 {
		return x, y
	}
	bounds := router.regions[best].Bounds
	return min(max(x, bounds.X), bounds.X+bounds.Width-0.01), min(max(y, bounds.Y), bounds.Y+bounds.Height-0.01)
}

// needsReach says a region is smaller than a fingertip in some direction.
func needsReach(bounds Rect, minSize float32) bool {
	return bounds.Width < minSize || bounds.Height < minSize
}

// reached is a region grown, around its centre, to at least minSize each way.
func reached(bounds Rect, minSize float32) Rect {
	if bounds.Width < minSize {
		bounds.X -= (minSize - bounds.Width) / 2
		bounds.Width = minSize
	}
	if bounds.Height < minSize {
		bounds.Y -= (minSize - bounds.Height) / 2
		bounds.Height = minSize
	}
	return bounds
}

// distanceTo is how far a point is from a rectangle, zero inside it.
func distanceTo(bounds Rect, x, y float32) float32 {
	dx := max(bounds.X-x, 0, x-(bounds.X+bounds.Width))
	dy := max(bounds.Y-y, 0, y-(bounds.Y+bounds.Height))
	return dx*dx + dy*dy
}

// PressKind is what a press at a point does in a custom-titlebar window.
type PressKind uint8

const (
	// PressClient is a press the application takes and that moves nothing: the
	// zero value, and what a window with no move region answers everywhere.
	PressClient PressKind = iota
	// PressControl is a press on a control, which a window edge under it yields
	// to.
	PressControl
	// PressMove is a press on a move region with nothing of the application's
	// above it: the platform moves the window at once.
	PressMove
	// PressMoveOnDrag is a press on a move region under an overlay's backdrop:
	// the application takes it, to dismiss the overlay, and the platform moves
	// the window if the pointer drags.
	PressMoveOnDrag
)

// PressAt says what a press at the point does. It walks the regions front to
// back. A control or an opaque block above a move region ends the walk, since
// the press is theirs. A backdrop does not end it but is remembered, because it
// covers the window without being a place the window cannot be moved from. A move
// region ends it, as PressMove or, under a backdrop, PressMoveOnDrag. Move regions
// are found in every focus scope, so a modal does not stop the window from being
// moved by its titlebar.
func (router *Router) PressAt(x float32, y float32) PressKind {
	return router.resolvePress(x, y).kind
}

// pressTarget is what a press at a point resolves to: how the press is answered
// and which region answered it.
type pressTarget struct {
	kind   PressKind
	region Region
}

// resolvePress walks the regions once for PressAt and TakesEdgeAt, so both
// always answer for the same control. Keeping one walk is what stops the edge a
// control is granted and the control a press lands on from drifting apart.
func (router *Router) resolvePress(x float32, y float32) pressTarget {
	backdrop := false
	for low, high := router.front(); high > 0; low, high = router.candidates(low, x, y) {
		for index := high - 1; index >= low; index-- {
			region := router.regions[index]
			if !contains(region.Bounds, x, y) {
				continue
			}
			switch {
			case region.MovesWindow:
				if backdrop {
					return pressTarget{kind: PressMoveOnDrag, region: region}
				}
				return pressTarget{kind: PressMove, region: region}
			case region.Blocks:
				if router.regionAvailable(index, region) {
					return pressTarget{kind: PressClient, region: region}
				}
			case region.Backdrop:
				if router.hitAvailable(index, region) {
					backdrop = true
				}
			case router.hitAvailable(index, region):
				return pressTarget{kind: PressControl, region: region}
			}
		}
	}
	return pressTarget{}
}

// TakesEdgeAt reports whether the control that a press at the point would reach
// keeps the window's resize edge for itself (see gfx.HitOptions.TakesEdge). It
// walks the regions the way PressAt does, so it answers for the same control a
// press would land on: false when no control is there, when a move region ends
// the walk, or when the control leaves the edge alone.
func (router *Router) TakesEdgeAt(x float32, y float32) bool {
	target := router.resolvePress(x, y)
	return target.kind == PressControl && target.region.TakesEdge
}

// PassesSecondary reports whether the front-most hit at the point is a backdrop
// that hands a secondary press on once it is dismissed.
func (router *Router) PassesSecondary(x float32, y float32) bool {
	index, ok := router.hitTestIndex(x, y)
	return ok && router.regions[index].PassSecondary
}

// PassesPrimary reports whether the front-most hit at the point is a backdrop
// that hands a primary press on once it is dismissed.
func (router *Router) PassesPrimary(x float32, y float32) bool {
	index, ok := router.hitTestIndex(x, y)
	return ok && router.regions[index].PassPrimary
}

func (router *Router) hitTestIndex(x float32, y float32) (int, bool) {
	for low, high := router.front(); high > 0; low, high = router.candidates(low, x, y) {
		for index := high - 1; index >= low; index-- {
			region := router.regions[index]
			if !contains(region.Bounds, x, y) {
				continue
			}
			if region.Blocks {
				if router.regionAvailable(index, region) {
					return 0, false
				}
				continue
			}
			if router.hitAvailable(index, region) {
				return index, true
			}
		}
	}
	return 0, false
}

// PointerDown hit-tests and focuses a focusable target.
func (router *Router) PointerDown(x float32, y float32) Result {
	index, ok := router.hitTestIndex(x, y)
	if !ok {
		return Result{}
	}
	region := router.regions[index]
	target := region.Target
	result := Result{Target: target}
	if region.Focusable && !target.IsZero() && router.focused != target {
		router.focused = target
		router.focusedSlot = uint32(index + 1)
		result.FocusChanged = true
	} else if region.Label && router.focused != target {
		for own, candidate := range router.regions {
			if candidate.Target == target && !candidate.Label && router.focusAvailableRegion(own, candidate) {
				router.focused = target
				router.focusedSlot = uint32(own + 1)
				result.FocusChanged = true
				break
			}
		}
	}
	return result
}

// KeyDown applies focus traversal and activation behavior.
func (router *Router) KeyDown(event KeyEvent) Result {
	if event.Key == KeyTab {
		return router.moveFocus(event.Modifiers&ModifierShift != 0)
	}
	if event.Modifiers == 0 && len(router.footerButtons) != 0 {
		switch event.Key {
		case KeyLeft, KeyRight, KeyHome, KeyEnd:
			return router.moveFooterFocus(event.Key)
		}
	}
	if !event.Repeat && (event.Key == KeyEnter || event.Key == KeySpace) && !router.focused.IsZero() {
		if region, ok := router.focusedRegion(); ok {
			if region.Disabled || !activatesOn(region.Role, event.Key) {
				return Result{Target: router.focused}
			}
		}
		return Result{Target: router.focused, Activated: true}
	}
	return Result{Target: router.focused}
}

// focusedRegion returns the region that owns the keyboard focus.
func (router *Router) focusedRegion() (Region, bool) {
	if router.focused.IsZero() {
		return Region{}, false
	}
	for _, region := range router.regions {
		if region.Target == router.focused {
			return region, true
		}
	}
	return Region{}, false
}

// activatesOn reports whether role uses key to activate. Base UI buttons, tabs,
// menu items, options and the combobox trigger take Enter and Space; checkboxes,
// radios and switches take Space only; sliders and group/container roles take
// neither (a form would consume Enter).
func activatesOn(role gfx.Role, key Key) bool {
	switch role {
	case gfx.RoleCheckbox, gfx.RoleRadio, gfx.RoleSwitch:
		return key == KeySpace
	case gfx.RoleTextField:
		return key == KeyEnter // a form submits; a click on the field is its submit
	case gfx.RoleSlider, gfx.RoleGroup, gfx.RoleTerminal:
		return false
	case gfx.RoleButton, gfx.RoleLink, gfx.RoleTab, gfx.RoleMenuItem, gfx.RoleCombobox:
		return key == KeyEnter || key == KeySpace
	default:
		return key == KeyEnter || key == KeySpace
	}
}

// Focus moves keyboard focus to target if it is currently focusable.
func (router *Router) Focus(target Target) bool {
	if target == router.focused {
		return false
	}
	for index, region := range router.regions {
		if region.Target == target && router.focusAvailableRegion(index, region) {
			router.focused = target
			router.focusedSlot = uint32(index + 1)
			return true
		}
	}
	return false
}

// SetActiveScope restricts pointer and keyboard routing to one focus scope on
// layer zero (or the layer of that scope's regions).
func (router *Router) SetActiveScope(scope gfx.ID, initial Target) bool {
	return router.SetActiveScopeLayer(scope, 0, initial)
}

// SetActiveScopeLayer restricts pointer and keyboard routing to one focus scope
// at layer. Regions composited strictly in front of the active scope remain
// reachable. Closing the outermost scope restores the previously focused target
// when it remains available in the replacement region set. When a scope opens,
// initial (if nonzero and focusable inside the scope) takes focus; announcing
// the scope that is already active never moves focus, except that a different
// nonzero initial target means another dialog has taken the scope's place and
// it takes focus as if the scope had just opened. It reports whether the
// focused target changed.
func (router *Router) SetActiveScopeLayer(scope gfx.ID, layer uint16, initial Target) bool {
	if scope.IsZero() {
		layer = 0
	}
	if scope == router.activeScope && layer == router.activeLayer {
		if scope.IsZero() || initial.IsZero() || initial == router.activeInitial {
			return false
		}
		before := router.focused
		router.activeInitial = initial
		router.focusAvailable(initial)
		return before != router.focused
	}
	before := router.focused
	sameScope := scope == router.activeScope
	if router.activeScope.IsZero() && !scope.IsZero() {
		router.returnFocus = router.focused
	}
	router.activeScope = scope
	router.activeLayer = layer
	router.updateEffectiveTrapLayer()
	if sameScope {
		if !router.focused.IsZero() && !router.focusStillAvailable() {
			router.focused = gfx.ID{}
			router.focusedSlot = 0
		}
		if !scope.IsZero() && !initial.IsZero() && initial != router.activeInitial {
			router.activeInitial = initial
			router.focusAvailable(initial)
		}
		return before != router.focused
	}
	router.activeInitial = initial
	if scope.IsZero() {
		target := router.returnFocus
		router.returnFocus = gfx.ID{}
		router.focused = gfx.ID{}
		router.focusedSlot = 0
		if !target.IsZero() {
			router.focusAvailable(target)
		}
	} else {
		if !router.focusAvailable(router.focused) {
			router.focused = gfx.ID{}
			router.focusedSlot = 0
		}
		router.focusAvailable(initial)
	}
	return before != router.focused
}

func (router *Router) focusStillAvailable() bool {
	if slot := router.focusedSlot; slot > 0 && int(slot) <= len(router.regions) {
		if region := router.regions[slot-1]; region.Target == router.focused && router.focusAvailableRegion(int(slot-1), region) {
			return true
		}
	}
	router.focusedSlot = 0
	return router.focusAvailable(router.focused)
}

// ActiveScope returns the current focus trap, or zero.
func (router *Router) ActiveScope() gfx.ID {
	return router.activeScope
}

// ActiveLayer returns the compositing layer of the current focus trap, or zero.
func (router *Router) ActiveLayer() uint16 {
	return router.activeLayer
}

// Blur clears keyboard focus.
func (router *Router) Blur() bool {
	if router.focused.IsZero() {
		return false
	}
	router.focused = gfx.ID{}
	router.focusedSlot = 0
	return true
}

// Focused returns the current focused target.
func (router *Router) Focused() (Target, bool) {
	return router.focused, !router.focused.IsZero()
}

func (router *Router) moveFooterFocus(key Key) Result {
	buttons := router.footerButtons
	for index, current := range buttons {
		if current.button != router.focused {
			continue
		}
		step := 1
		if key == KeyLeft || key == KeyEnd {
			step = -1
		}
		if key == KeyHome {
			index = len(buttons) - 1
		} else if key == KeyEnd {
			index = 0
		}
		for range buttons {
			index = (index + step + len(buttons)) % len(buttons)
			next := buttons[index]
			if next.row != current.row {
				continue
			}
			if moved := router.Focus(next.button); moved || next.button == router.focused {
				return Result{Target: next.button, FocusChanged: moved, FooterTraversal: true}
			}
		}
		break
	}
	return Result{Target: router.focused}
}

func (router *Router) moveFocus(reverse bool) Result {
	count := len(router.regions)
	if count == 0 {
		return Result{}
	}

	start := int(router.focusedSlot) - 1
	for step := 1; step <= count; step++ {
		index := start + step
		if reverse {
			if start < 0 {
				index = count - step
			} else {
				index = start - step
				for index < 0 {
					index += count
				}
			}
		} else {
			index %= count
		}
		region := router.regions[index]
		if region.SkipTab {
			continue
		}
		if router.tabAvailableRegion(region) {
			changed := router.focused != region.Target
			router.focused = region.Target
			router.focusedSlot = uint32(index + 1)
			return Result{Target: region.Target, FocusChanged: changed}
		}
	}
	return Result{Target: router.focused}
}

func (router *Router) focusAvailable(target Target) bool {
	if target.IsZero() {
		return false
	}
	for index, region := range router.regions {
		if region.Target == target && router.focusAvailableRegion(index, region) {
			router.focused = target
			router.focusedSlot = uint32(index + 1)
			return true
		}
	}
	return false
}

func (router *Router) hitAvailable(index int, region Region) bool {
	return !region.Target.IsZero() && !region.Disabled && router.regionAvailable(index, region)
}

func (router *Router) focusAvailableRegion(index int, region Region) bool {
	if !region.Focusable || region.Target.IsZero() {
		return false
	}
	if region.Disabled && !region.FocusableDisabled {
		return false
	}
	return router.regionAvailable(index, region)
}

func (router *Router) tabAvailableRegion(region Region) bool {
	if !region.Focusable || region.Target.IsZero() {
		return false
	}
	if region.Disabled && !region.FocusableDisabled {
		return false
	}
	return router.activeScope.IsZero() || region.Scope == router.activeScope
}

func contains(bounds Rect, x float32, y float32) bool {
	return x >= bounds.X && y >= bounds.Y &&
		x < bounds.X+bounds.Width && y < bounds.Y+bounds.Height
}
