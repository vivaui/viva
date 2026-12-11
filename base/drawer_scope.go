package base

import (
	"unsafe"

	"github.com/vivaui/viva/gfx"
)

type drawerScope struct {
	owned []*drawerRoute
}

type drawerRoute struct {
	routeLife
	overlayContents
	scope gfx.Scope
	open  *bool
	title string
	spec  DrawerSpec
}

func (owner *identityOwner) drawerScope() *drawerScope {
	if owner.routes == nil {
		return nil
	}
	return owner.routes.drawers
}

func (owner *identityOwner) makeDrawerScope() *drawerScope {
	if owner.routes == nil {
		owner.routes = &routeScope{}
	}
	if owner.routes.drawers == nil {
		owner.routes.drawers = &drawerScope{}
	}
	return owner.routes.drawers
}

func (owner *identityOwner) drawerCount() int {
	if scope := owner.drawerScope(); scope != nil {
		return len(scope.owned)
	}
	return 0
}

func (p *Page) declareDrawer(open *bool, title string, spec DrawerSpec, body, footer func()) bool {
	if open == nil {
		panic("ui: Drawer needs its open state")
	}
	p.rootKeepsState()
	if len(p.recording) == 0 {
		if !*open {
			return false
		}
		scope := p.BoundScope(pkDrawer, unsafe.Pointer(open))
		drawer, swiped := p.drawerBox(scope, title, spec, body, footer)
		if swiped {
			*open = false
			return true
		}
		p.focusDrawerFirst(drawer)
		if drawer.Dismissed() {
			*open = false
			return true
		}
		return false
	}
	id := p.BoundScope(pkDrawer, unsafe.Pointer(open))
	if p.drawerRoutes == nil {
		p.drawerRoutes = make(map[gfx.Scope]*drawerRoute)
	}
	r := p.drawerRoutes[id]
	if r == nil {
		r = &drawerRoute{open: open}
		r.overlayContents.init()
		p.drawerRoutes[id] = r
		p.drawerPeak = max(p.drawerPeak, len(p.drawerRoutes))
	}
	moved, fresh := r.declare(p)
	if moved {
		scope := r.owner.makeDrawerScope()
		scope.owned = append(scope.owned, r)
	}
	parent := p.recording[len(p.recording)-1]
	checkOnly := p.checkingMemos() && parent.checkedCopy && (parent.routes == nil || p.memoRoutesUnchanged(parent))
	if checkOnly && r.revision != 0 && (r.title != title || r.spec != spec || r.open != open) {
		panic("ui: MemoCheck: Drawer inputs changed with the same parent value (" + p.tree.Text(parent.id) + ")")
	}
	r.title, r.spec, r.open = title, spec, open
	r.scope = id
	if !checkOnly {
		r.revision++
	}
	if moved || fresh {
		p.recordDeclarations([]declarationRoute{{overlay: r}})
	}
	return r.render(body, footer)
}

// render declares the drawer as it is now, body and footer being the caller's
// content. A kept caller has none to give: it is kept only while the drawer is
// closed (keptWithoutCaller).
func (r *drawerRoute) render(body, footer func()) bool {
	c := current()

	if !*r.open {
		r.stop()
		return false
	}
	p := r.page
	previous := r.begin(p, r.owner)
	defer r.restore(previous)
	var bodyPart, footerPart func()
	if body != nil {
		bodyPart = func() { r.declareBody(body) }
	}
	if footer != nil {
		footerPart = func() { r.declareFooter(footer) }
	}
	r.bodyFirst, r.footerFirst = gfx.ID{}, gfx.ID{}
	drawer, swiped := p.drawerBox(r.scope, r.title, r.spec, bodyPart, footerPart)
	if swiped {
		*r.open = false
		r.finish()
		r.stop()
		return true
	}
	if r.spec.InitialFocus.IsZero() && !r.spec.NonModal {
		decl := &WidgetsOf(c.f).drawers[drawer.N().Aux]
		decl.spec.InitialFocus = r.firstFocus()
	}
	r.finish()
	if drawer.Dismissed() {
		*r.open = false
		return true
	}
	return false
}

func (p *Page) finishDrawerOwner(owner *identityOwner) {
	scope := owner.drawerScope()
	if scope == nil {
		return
	}
	owned := scope.owned[:0]
	for _, r := range scope.owned {
		p.identityWork.drawers++
		if r.owner != owner {
			continue
		}
		if owner.holds(p, r.declared) {
			owned = append(owned, r)
		} else {
			r.stop()
			delete(p.drawerRoutes, r.scope)
			r.owner, r.page, r.host, r.recording = nil, nil, nil, nil
		}
	}
	clear(scope.owned[len(owned):])
	scope.owned = trimFlexCapacity(owned)
	if len(scope.owned) == 0 {
		owner.routes.drawers = nil
	}
}

func (p *Page) trimDrawerRoutes() {
	if len(p.drawerRoutes) == 0 {
		p.drawerRoutes, p.drawerPeak = nil, 0
		return
	}
	if p.drawerPeak <= 128 || len(p.drawerRoutes) > p.drawerPeak/4 {
		return
	}
	next := make(map[gfx.Scope]*drawerRoute, len(p.drawerRoutes))
	for id, r := range p.drawerRoutes {
		next[id] = r
	}
	p.drawerRoutes, p.drawerPeak = next, len(next)
}
