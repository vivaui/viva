package base

import "github.com/vivaui/viva/gfx"

type dragLifetime struct{ page *Page }

type dragRouteKey struct {
	id gfx.ID
	// A press picks one source by ID. A single hit can be a drop target for
	// several independent gestures, each with its own accept and drop.
	target *DragState // nil for a source
}

type dragRoute struct {
	routeLife
	key      dragRouteKey
	state    *DragState
	lifetime *dragLifetime
	frame    *Frame
	region   dragRegion
	rect     Rect
	painted  bool
	accept   func(source, target gfx.ID) bool
	drop     func(source, target gfx.ID)
}

// A DragState may connect sources and targets belonging to different Memos.
// Ownership is per region, not per gesture. Draw registrations are recorded
// separately because they are rebuilt during painting, after declaration.
type dragScope struct {
	owned, routes, painted []*dragRoute
	// hosted are the drags the scope hosts for a surface the page does not
	// declare itself: the page routes their pointer, the surface declares
	// their sources and targets.
	hosted []*dragHost
	hosts  []*dragHost
}

type dragHost struct {
	routeLife
	state *DragState
}

func (owner *identityOwner) dragScope() *dragScope {
	if owner.routes == nil {
		return nil
	}
	return owner.routes.drags
}

func (owner *identityOwner) makeDragScope() *dragScope {
	if owner.routes == nil {
		owner.routes = &routeScope{}
	}
	if owner.routes.drags == nil {
		owner.routes.drags = &dragScope{}
	}
	return owner.routes.drags
}

func (owner *identityOwner) dragCount() int {
	if scope := owner.dragScope(); scope != nil {
		return len(scope.owned) + len(scope.hosted)
	}
	return 0
}

func (p *Page) keepDragRoute(state *DragState, id gfx.ID, region dragRegion, target bool, accept func(gfx.ID, gfx.ID) bool, drop func(gfx.ID, gfx.ID)) *dragRoute {
	if p.dragRoutes == nil {
		p.dragRoutes = make(map[dragRouteKey]*dragRoute)
	}
	key := dragRouteKey{id: id}
	if target {
		key.target = state
	}
	r := p.dragRoutes[key]
	if r == nil || r.state != state || r.lifetime != state.lifetime {
		if r != nil {
			invalidateIdentityOwner(r.owner)
			p.queueIdentityOwner(r.owner)
		}
		r = &dragRoute{key: key, state: state, lifetime: state.lifetime}
		p.dragRoutes[key] = r
		p.dragPeak = max(p.dragPeak, len(p.dragRoutes))
	}
	moved, _ := r.declare(p)
	if moved {
		scope := r.owner.makeDragScope()
		scope.owned = append(scope.owned, r)
	}
	r.frame, r.region, r.accept, r.drop = state.Frame, region, accept, drop
	r.painted = len(p.recording) == 0 && p.paintingMemo != nil || region.part
	p.recordDragRoute(r, r.painted)
	return r
}

// keepHostedDrag routes the pointer to a drag whose sources and targets a
// surface outside the page's own frame declares.
func (p *Page) keepHostedDrag(state *DragState) {
	h := state.host
	if h == nil {
		h = &dragHost{state: state}
		state.host = h
	}
	moved, fresh := h.declare(p)
	if moved {
		scope := h.owner.makeDragScope()
		scope.hosted = append(scope.hosted, h)
	}
	if moved || fresh {
		for _, memo := range p.routeScopes() {
			scope := memo.makeDragScope()
			scope.hosts = append(scope.hosts, h)
		}
	}
	state.epoch = p.epoch
	state.sources, state.targets = state.sources[:0], state.targets[:0]
	p.drags = append(p.drags, state)
}

func (p *Page) keepMemoHostedDrags(memo *memoEntry) {
	if scope := memo.dragScope(); scope != nil {
		for _, h := range scope.hosts {
			h.state.epoch = p.epoch
			p.drags = append(p.drags, h.state)
			// A scope that is declared again holds the routes of the scopes it
			// keeps: they are recorded in it as they are declared.
			for _, m := range p.routeScopes() {
				s := m.makeDragScope()
				s.hosts = append(s.hosts, h)
			}
		}
	}
}

func (p *Page) recordDragRoute(r *dragRoute, painted bool) {
	if painted {
		if p.paintingMemo == nil {
			// A Draw callback of the page's own root: the root scope owns it.
			scope := p.rootScope.makeDragScope()
			scope.painted = append(scope.painted, r)
			return
		}
		for memo := p.paintingMemo; memo != nil; memo = memo.parent {
			scope := memo.makeDragScope()
			scope.painted = append(scope.painted, r)
		}
		return
	}
	for _, memo := range p.routeScopes() {
		scope := memo.makeDragScope()
		scope.routes = append(scope.routes, r)
	}
}

func (p *Page) keepMemoDrags(memo *memoEntry, painted bool) {
	scope := memo.dragScope()
	if scope == nil {
		return
	}
	routes := scope.routes
	if painted {
		routes = scope.painted
	}
	for _, r := range routes {
		state := r.state
		state.begin(p.View.Frame)
		region := dragRegion{Rect: r.rect, part: true, route: r}
		if r.key.target != nil {
			state.targets = append(state.targets, dragTarget{ID: r.key.id, region: region, accept: r.accept, drop: r.drop})
		} else {
			state.sources = append(state.sources, dragSource{ID: r.key.id, region: region})
		}
		p.recordDragRoute(r, painted)
	}
}

func (p *Page) memoDragsUnchanged(memo *memoEntry) bool {
	scope := memo.dragScope()
	if scope == nil {
		return true
	}
	for _, routes := range [2][]*dragRoute{scope.routes, scope.painted} {
		for _, r := range routes {
			s := r.state
			if s.lifetime != r.lifetime || r.owner == nil || !r.owner.current(p.epoch) ||
				p.dragRoutes[r.key] != r || s.pressed || s.active {
				return false
			}
		}
	}
	if scope != nil {
		for _, h := range scope.hosts {
			if h.state.host != h || h.owner == nil || !h.owner.current(p.epoch) {
				return false
			}
		}
	}
	return true
}

func (p *Page) finishDragPaint() {
	for _, state := range p.drags {
		for _, source := range state.sources {
			p.finishDragRegion(source.region.route)
		}
		for _, target := range state.targets {
			p.finishDragRegion(target.region.route)
		}
	}
}

func (p *Page) prepareKeptDrags() {
	for _, s := range p.drags {
		sources := s.sources[:0]
		for _, source := range s.sources {
			if source.region.route == nil || !source.region.route.painted {
				sources = append(sources, source)
			}
		}
		clear(s.sources[len(sources):])
		s.sources = sources
		targets := s.targets[:0]
		for _, target := range s.targets {
			if target.region.route == nil || !target.region.route.painted {
				targets = append(targets, target)
			}
		}
		clear(s.targets[len(targets):])
		s.targets = targets
	}
}

func (p *Page) finishDragRegion(r *dragRoute) {
	if r == nil || r.declared != p.epoch {
		return
	}
	if r.region.part {
		r.rect = r.region.Rect
	} else {
		n := &r.frame.Nodes[r.region.Node]
		r.rect = n.Rect
		if n.Ext != 0 {
			h := r.frame.Exts[n.Ext].hitOut
			r.rect = Rect{X: n.Rect.X - h[3], Y: n.Rect.Y - h[0], Width: n.Rect.Width + h[1] + h[3], Height: n.Rect.Height + h[0] + h[2]}
		}
	}
}

func (p *Page) replayDragGeometry(memo *memoEntry, dx, dy float32) {
	if scope := memo.dragScope(); scope != nil {
		for _, routes := range [2][]*dragRoute{scope.routes, scope.painted} {
			for _, r := range routes {
				r.rect = r.rect.Offset(dx, dy)
			}
		}
	}
}

func (p *Page) retireDragRoute(r *dragRoute) {
	if p.dragRoutes[r.key] == r {
		delete(p.dragRoutes, r.key)
	}
	s := r.state
	if s.lifetime == r.lifetime {
		if r.key.target == nil && (s.candidate == r.key.id || s.source == r.key.id) {
			s.Cancel()
		}
		if r.key.target != nil && s.target == r.key.id {
			s.target = gfx.ID{}
		}
		sources := s.sources[:0]
		for _, source := range s.sources {
			if source.region.route != r {
				sources = append(sources, source)
			}
		}
		clear(s.sources[len(sources):])
		s.sources = trimFlexCapacity(sources)
		targets := s.targets[:0]
		for _, target := range s.targets {
			if target.region.route != r {
				targets = append(targets, target)
			}
		}
		clear(s.targets[len(targets):])
		s.targets = trimFlexCapacity(targets)
		if len(s.sources)+len(s.targets) == 0 {
			s.Frame, s.lifetime = nil, nil
		}
	}
	r.owner, r.page, r.frame, r.accept, r.drop = nil, nil, nil, nil, nil
}

func (p *Page) finishDragOwner(owner *identityOwner) {
	scope := owner.dragScope()
	if scope == nil {
		return
	}
	owned := scope.owned[:0]
	for _, r := range scope.owned {
		p.identityWork.drags++
		if r.owner != owner {
			continue
		}
		if owner.holds(p, r.declared) && r.state.lifetime == r.lifetime && p.dragRoutes[r.key] == r {
			owned = append(owned, r)
		} else {
			p.retireDragRoute(r)
		}
	}
	clear(scope.owned[len(owned):])
	scope.owned = trimFlexCapacity(owned)
	hosted := scope.hosted[:0]
	for _, h := range scope.hosted {
		p.identityWork.drags++
		if h.owner != owner {
			continue
		}
		if owner.holds(p, h.declared) && h.state.host == h {
			hosted = append(hosted, h)
		} else {
			h.state.host = nil
			h.owner, h.page = nil, nil
		}
	}
	clear(scope.hosted[len(hosted):])
	scope.hosted = trimFlexCapacity(hosted)
	if !owner.active {
		clear(scope.routes)
		clear(scope.painted)
		clear(scope.hosts)
		scope.routes, scope.painted, scope.hosts = nil, nil, nil
	}
	if len(scope.owned)+len(scope.routes)+len(scope.painted)+len(scope.hosted)+len(scope.hosts) == 0 {
		owner.routes.drags = nil
	}
}

func (p *Page) trimDragRoutes() {
	if len(p.dragRoutes) == 0 {
		p.dragRoutes, p.dragPeak = nil, 0
		return
	}
	if p.dragPeak <= 128 || len(p.dragRoutes) > p.dragPeak/4 {
		return
	}
	next := make(map[dragRouteKey]*dragRoute, len(p.dragRoutes))
	for key, r := range p.dragRoutes {
		next[key] = r
	}
	p.dragRoutes, p.dragPeak = next, len(next)
}
