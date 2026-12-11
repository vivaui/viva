package base

import "github.com/vivaui/viva/gfx"

// An overlay's identity parent is its caller, but its content is declared and
// painted on an independent layout root.
type overlayRoot struct {
	root      memoEntry
	host      *Page
	recording []*memoEntry
}

type overlayContents struct {
	overlayRoot
	bodyFirst, footerFirst gfx.ID
	revision               uint64
}

func (contents *overlayContents) init() { contents.overlayRoot.init() }

func (contents *overlayRoot) init() { contents.root.detached = true }

func (contents *overlayRoot) begin(p *Page, owner *identityOwner) []*memoEntry {
	contents.host = p
	contents.root.page = p
	if !contents.root.active {
		p.detachedRoots++
	}
	contents.root.identityOwner.parent = owner
	p.beginIdentityOwner(&contents.root.identityOwner)
	contents.root.visited = p.epoch
	contents.root.reset()
	if scope := contents.root.focusScope(); scope != nil {
		clear(scope.routes)
		scope.routes = scope.routes[:0]
	}
	if scope := contents.root.tableScope(); scope != nil {
		clear(scope.routes)
		scope.routes = scope.routes[:0]
		scope.next = 0
	}
	if scope := contents.root.dragScope(); scope != nil {
		clear(scope.painted)
		scope.painted = scope.painted[:0]
	}
	if contents.root.shortcuts != nil {
		contents.root.shortcuts.begin()
	}
	previous := p.recording
	p.recording = append(contents.recording[:0], &contents.root)
	return previous
}

func (contents *overlayRoot) restore(previous []*memoEntry) {
	p := contents.host
	clear(p.recording[:cap(p.recording)])
	contents.recording = trimFlexCapacity(p.recording)[:0]
	p.recording = previous
}

func (contents *overlayRoot) finish() {
	p := contents.host
	contents.root.children.finish(p)
	p.finishMemoShortcuts(&contents.root)
}

func (contents *overlayContents) firstFocus() gfx.ID {
	if !contents.bodyFirst.IsZero() {
		return contents.bodyFirst
	}
	return contents.footerFirst
}

// declareBody declares the overlay's body, body being the caller's content: a
// part of its own, so what its controls are named does not depend on the
// footer. It is declared in every paint that shows the overlay.
func (contents *overlayContents) declareBody(body func()) {
	p := contents.host
	if body == nil {
		contents.bodyFirst = gfx.ID{}
		return
	}
	Part("overlay-body")
	b := MemoOn(contents.revision, body).Grow(1).Shrink(1)
	if !p.memoBoxes[b.N().memo-1].copy {
		contents.bodyFirst = p.View.Frame.FirstControl(b.i)
	}
}

func (contents *overlayContents) declareFooter(footer func()) {
	p := contents.host
	if footer == nil {
		contents.footerFirst = gfx.ID{}
		return
	}
	Part("overlay-footer")
	b := memo(contents.revision, footer, true)
	if !p.memoBoxes[b.N().memo-1].copy {
		contents.footerFirst = p.View.Frame.FirstControl(b.i)
	}
}

func (contents *overlayContents) stop() {
	contents.overlayRoot.stop()
	contents.bodyFirst, contents.footerFirst = gfx.ID{}, gfx.ID{}
}

func (contents *overlayRoot) stop() {
	if !contents.root.active {
		return
	}
	p := contents.host
	contents.root.children.begin()
	contents.root.children.finish(p)
	contents.root.dropDeps()
	contents.root.active, contents.root.lastAlive = false, p.epoch-1
	p.queueIdentityOwner(&contents.root.identityOwner)
	p.detachedRoots--
}

// Cross-component declaration order decides stacking and focus. Persistent
// focus requests share the same ordered fragment as overlay declarations.
type declarationRoute struct {
	overlay retainedDeclaration
	focus   gfx.ID
}

// Implementations are concrete route pointers, so ordered fragments remain
// comparable without allocating a callback or a per-kind pointer slot.
//
// An overlay does not keep its caller's content functions: a function kept
// past the paint that made it escapes, and a page written with its content
// inline would allocate it in every paint. A scope that declared an overlay
// showing content of the caller (keptWithoutCaller false) is therefore
// declared again in every paint while the overlay shows, as the root is; one
// that declared an overlay that is closed, or that shows only what its route
// holds (an AlertDialog, the toasts), is kept, and keepDeclaration brings the
// overlay to the state it is in now.
type retainedDeclaration interface {
	keptWithoutCaller() bool
	// keepDeclaration brings the overlay of a kept caller to the state it is in
	// now. It reports false when the overlay came to show the caller's content
	// (a press opened a context menu): the paint is taken again, with the
	// caller declared.
	keepDeclaration() bool
}

func (r *modalRoute) keptWithoutCaller() bool   { return !*r.open }
func (r *drawerRoute) keptWithoutCaller() bool  { return !*r.open }
func (r *popoverRoute) keptWithoutCaller() bool { return !*r.open }
func (r *menuDeclaration) keptWithoutCaller() bool {
	return (r.open == nil || !*r.open) && !r.menu.shown
}
func (r *dialogRoute) keptWithoutCaller() bool { return false } // a declared Dialog shows
func (r *alertRoute) keptWithoutCaller() bool  { return true }
func (r *toastRoute) keptWithoutCaller() bool  { return true }

func (r *modalRoute) keepDeclaration() bool {
	if *r.open {
		return false
	}
	r.render(nil, nil)
	return true
}

func (r *drawerRoute) keepDeclaration() bool {
	if *r.open {
		return false
	}
	r.render(nil, nil)
	return true
}

func (r *popoverRoute) keepDeclaration() bool {
	if *r.open {
		return false
	}
	r.render(nil)
	return true
}

func (r *menuDeclaration) keepDeclaration() bool { return r.render(false, nil) }
func (r *alertRoute) keepDeclaration() bool      { r.render(); return true }
func (r *toastRoute) keepDeclaration() bool      { r.render(); return true }
func (r *dialogRoute) keepDeclaration() bool     { return false }

// holdsCallerOverlay reports whether a scope declared an overlay that shows its
// caller's content now: such a scope is declared, not kept.
func (memo *memoEntry) holdsCallerOverlay() bool {
	if memo.routes == nil {
		return false
	}
	for _, route := range memo.routes.declarations {
		if route.overlay != nil && !route.overlay.keptWithoutCaller() {
			return true
		}
	}
	return false
}

func (p *Page) recordDeclarations(routes []declarationRoute) {
	// What a scope declares is recorded in the scopes that enclose it, and
	// what the root declares in the root.
	for _, memo := range p.routeScopes() {
		if memo.routes == nil {
			memo.routes = &routeScope{}
		}
		memo.routes.declarations = append(memo.routes.declarations, routes...)
	}
}

// keepMemoDeclarations renews what a kept scope declared. An overlay that came
// to need the caller's content takes the paint again, with the scope declared.
func (p *Page) keepMemoDeclarations(memo *memoEntry) {
	if memo.routes == nil {
		return
	}
	if !p.keepDeclarations(memo.routes.declarations) {
		memo.stale = true
		p.retry = true
	}
}

func (p *Page) keepDeclarations(routes []declarationRoute) bool {
	kept := true
	for _, route := range routes {
		if !route.focus.IsZero() {
			p.ctx.f.Surface.RequestFocus(route.focus)
		} else if !route.overlay.keepDeclaration() {
			kept = false
		}
	}
	p.recordDeclarations(routes)
	return kept
}

// holdsOverlayResult reports whether id is a hit that an overlay the part holds
// or contains reports its result through: the scrim or the close button of a
// Dialog, whose Dismissed the caller reads, or an action of an AlertDialog,
// whose choice the caller reads. Such a hit is declared on the overlay's own
// root, outside the part's span, so the part is declared for the event, as it
// is for a press on an open Combobox list. A Modal, a Drawer and a Popover
// close themselves on their own root while the caller is skipped.
func (p *Page) holdsOverlayResult(entry *memoEntry, id gfx.ID) bool {
	if id.IsZero() {
		return false
	}
	held := func(owner *identityOwner) bool {
		for ; owner != nil; owner = owner.parent {
			if owner == &entry.identityOwner {
				return true
			}
		}
		return false
	}
	for _, r := range p.dialogRoutes {
		if (id == r.spec.DismissID || id == r.spec.CloseID) && held(r.owner) {
			return true
		}
	}
	for _, r := range p.alertRoutes {
		action, cancel := r.spec.ActionID, r.spec.CancelID
		if action.IsZero() {
			action = r.scope.At(1)
		}
		if cancel.IsZero() {
			cancel = r.scope.At(2)
		}
		if (id == action || id == cancel) && held(r.owner) {
			return true
		}
	}
	return false
}

func sameDeclarations(previous, current []declarationRoute) bool {
	if len(previous) != len(current) {
		return false
	}
	for i := range previous {
		if previous[i] != current[i] {
			return false
		}
	}
	return true
}
