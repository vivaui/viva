package base

import (
	"unsafe"

	"github.com/vivaui/viva/gfx"
)

type popoverScope struct {
	owned []*popoverRoute
}

// directPopover is a Popover declared at the page root, with no retained route:
// the anchor element it hangs off and the caller's open state, so the paint
// after layout can close it when the anchor is scrolled out of sight.
type directPopover struct {
	node int32
	open *bool
}

type popoverRoute struct {
	routeLife
	overlayRoot
	scope    gfx.Scope
	anchor   layoutAnchor
	open     *bool
	spec     PopoverSpec
	panel    Box
	revision uint64
	// layer is the compositing layer the panel was last declared on. A panel
	// that moved to another one cannot copy what its contents painted, so its
	// contents are declared again, and the caller that keeps it is not.
	layer uint16
}

func (owner *identityOwner) popoverScope() *popoverScope {
	if owner.routes == nil {
		return nil
	}
	return owner.routes.popovers
}

func (owner *identityOwner) makePopoverScope() *popoverScope {
	if owner.routes == nil {
		owner.routes = &routeScope{}
	}
	if owner.routes.popovers == nil {
		owner.routes.popovers = &popoverScope{}
	}
	return owner.routes.popovers
}

func (owner *identityOwner) popoverCount() int {
	if scope := owner.popoverScope(); scope != nil {
		return len(scope.owned)
	}
	return 0
}

func (p *Page) declarePopover(anchor Box, open *bool, spec PopoverSpec, body func()) bool {
	scope := p.BoundScope(pkPopover, unsafe.Pointer(open))
	if spec.Scope.IsZero() {
		spec.Scope = scope.At(0)
	}
	if spec.DismissID.IsZero() && !spec.NoDismiss {
		spec.DismissID = scope.At(1)
	}
	if p.popoverRoutes == nil {
		p.popoverRoutes = make(map[gfx.Scope]*popoverRoute)
	}
	r := p.popoverRoutes[scope]
	if r == nil {
		r = &popoverRoute{scope: scope}
		r.overlayRoot.init()
		p.popoverRoutes[scope] = r
		p.popoverPeak = max(p.popoverPeak, len(p.popoverRoutes))
	}
	moved, fresh := r.declare(p)
	if moved {
		owner := r.owner.makePopoverScope()
		owner.owned = append(owner.owned, r)
	}
	parent := p.recording[len(p.recording)-1]
	checkOnly := p.checkingMemos() && parent.checkedCopy && (parent.routes == nil || p.memoRoutesUnchanged(parent))
	if checkOnly && r.revision != 0 && (r.open != open || r.spec != spec || r.anchor.id != anchor.N().ID) {
		panic("ui: MemoCheck: Popover inputs changed with the same parent value (" + p.tree.Text(parent.id) + ")")
	}
	r.anchor.bind(p, anchor)
	r.open, r.spec = open, spec
	if !checkOnly {
		r.revision++
	}
	if moved || fresh {
		p.recordDeclarations([]declarationRoute{{overlay: r}})
	}
	return r.render(body)
}

// render declares the popover as it is now, body being the caller's content.
// A kept caller has none to give: it is kept only while the popover is closed
// (keptWithoutCaller).
func (r *popoverRoute) render(body func()) bool {
	c := current()

	p := r.page
	p.visitLayoutAnchor(&r.anchor)
	if !*r.open {
		r.stop()
		return false
	}
	p.overlay = true
	previous := r.begin(p, r.owner)
	defer r.restore(previous)
	panel := c.f.retainedPopover(&r.anchor, r.spec)
	p.SetScope(panel.i, r.scope)
	r.panel = panel
	layer := r.spec.Layer
	if layer == 0 {
		layer = max(c.f.WidgetLayer(), c.f.GetPopupLayer()) + 2
	}
	contents := func() { r.declareContents(body) }
	if r.layer != 0 && r.layer != layer {
		fresh := p.ctx.freshMemos
		p.ctx.freshMemos = true
		panel.popoverPart(contents)
		p.ctx.freshMemos = fresh
	} else {
		panel.popoverPart(contents)
	}
	r.layer = layer
	r.finish()
	if panel.Dismissed() {
		*r.open = false
		return true
	}
	return false
}

func (r *popoverRoute) declareContents(body func()) {
	Part("popover-body")
	MemoOn(r.revision, func() {
		if r.spec.Title != "" || r.spec.Description != "" {
			popoverHeader(r.spec)
		}
		if body != nil {
			body()
		}
	}).Gap(r.panel.N().Gap)
}

func (p *Page) finishPopoverOwner(owner *identityOwner) {
	scope := owner.popoverScope()
	if scope == nil {
		return
	}
	owned := scope.owned[:0]
	for _, r := range scope.owned {
		p.identityWork.popovers++
		if r.owner != owner {
			continue
		}
		if owner.holds(p, r.declared) {
			owned = append(owned, r)
		} else {
			r.stop()
			r.anchor.unlink(p)
			delete(p.popoverRoutes, r.scope)
			r.owner, r.page, r.host, r.open, r.recording = nil, nil, nil, nil, nil
		}
	}
	clear(scope.owned[len(owned):])
	scope.owned = trimFlexCapacity(owned)
	if len(scope.owned) == 0 {
		owner.routes.popovers = nil
	}
}

func (p *Page) trimPopoverRoutes() {
	if len(p.popoverRoutes) == 0 {
		p.popoverRoutes, p.popoverPeak = nil, 0
		return
	}
	if p.popoverPeak <= 128 || len(p.popoverRoutes) > p.popoverPeak/4 {
		return
	}
	next := make(map[gfx.Scope]*popoverRoute, len(p.popoverRoutes))
	for scope, route := range p.popoverRoutes {
		next[scope] = route
	}
	p.popoverRoutes, p.popoverPeak = next, len(next)
}

// popoversOutOfSight closes every Popover of this paint whose anchor is scrolled
// out of sight, and reports whether any was: a panel hangs off its anchor while
// any of it can be seen, and with none of it in view it closes as a press outside
// closes it, so the paint is made again without it.
func (p *Page) popoversOutOfSight() bool {
	f := p.ctx.f
	closed := false
	for _, r := range p.popoverRoutes {
		if r.page != p || r.open == nil || !*r.open || f.anchorInSight(&r.anchor) {
			continue
		}
		*r.open = false
		closed = true
	}
	for _, d := range p.directPopovers {
		if d.open == nil || !*d.open || d.node < 0 || int(d.node) >= len(f.Nodes) {
			continue
		}
		n := &f.Nodes[d.node]
		if f.inSightOrPoint(n.Rect, n.Parent) {
			continue
		}
		*d.open = false
		closed = true
	}
	return closed
}
