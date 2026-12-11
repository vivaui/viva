package base

import "github.com/vivaui/viva/gfx"

type tableRouteScope struct {
	owned, routes []*tableLifetime
	next          int
}

type tableLifetime struct {
	routeLife
	route tableRoute
	saved *tableInputs
	fixed bool
}

type tableInputs struct {
	scroll           ScrollState
	choice           rowChoice
	selection        *Selection
	selectionVersion uint64
	sortColumn       int32
	descending       bool
}

func (s *TableState) inputs() tableInputs {
	inputs := tableInputs{
		scroll: s.Scroll, choice: s.choice, selection: s.Selection,
		sortColumn: s.sortColumn, descending: s.descending,
	}
	if s.Selection != nil {
		inputs.selectionVersion = s.Selection.version
	}
	return inputs
}

func (owner *identityOwner) tableScope() *tableRouteScope {
	if owner.routes == nil {
		return nil
	}
	return owner.routes.tables
}

func (owner *identityOwner) makeTableScope() *tableRouteScope {
	if owner.routes == nil {
		owner.routes = &routeScope{}
	}
	if owner.routes.tables == nil {
		owner.routes.tables = &tableRouteScope{}
	}
	return owner.routes.tables
}

func (owner *identityOwner) tableCount() int {
	if scope := owner.tableScope(); scope != nil {
		return len(scope.owned)
	}
	return 0
}

func (p *Page) keepTableRoute(route tableRoute, fixed bool) {
	s := route.state
	owner := p.identityOwner()
	scope := owner.makeTableScope()
	var r *tableLifetime
	if scope.next < len(scope.owned) {
		r = scope.owned[scope.next]
	} else {
		r = &tableLifetime{}
		scope.owned = append(scope.owned, r)
	}
	scope.next++
	if previous := r.route.state; previous != nil && previous != s && previous.route == r {
		detachTableState(previous)
	}
	r.declare(p)
	s.route = r
	r.route, r.fixed = route, fixed
	if r.saved == nil {
		r.saved = new(tableInputs)
	}
	*r.saved = s.inputs()
	p.tables = append(p.tables, route)
	p.recordTableRoute(r)
}

func (p *Page) recordTableRoute(r *tableLifetime) {
	if p.paintingMemo == nil {
		scope := p.rootScope.makeTableScope()
		scope.routes = append(scope.routes, r)
		return
	}
	for memo := p.paintingMemo; memo != nil; memo = memo.parent {
		scope := memo.makeTableScope()
		scope.routes = append(scope.routes, r)
	}
}

func (memo *memoEntry) fixedTables() bool {
	if scope := memo.tableScope(); scope != nil {
		for _, r := range scope.routes {
			if r.fixed {
				return true
			}
		}
	}
	return false
}

func (p *Page) memoTablesUnchanged(memo *memoEntry) bool {
	if scope := memo.tableScope(); scope != nil {
		for _, r := range scope.routes {
			s := r.route.state
			if s.route != r || r.saved == nil || r.owner == nil || !r.owner.current(p.epoch) ||
				*r.saved != s.inputs() || s.changed || s.ticked || s.reveal ||
				s.Scroll.Dragging() || s.Scroll.touching || s.Scroll.pull != 0 {
				return false
			}
		}
	}
	return true
}

func (p *Page) replayTables(memo *memoEntry, node int32, dx, dy float32) {
	if scope := memo.tableScope(); scope != nil {
		for _, r := range scope.routes {
			r.route.bounds = r.route.bounds.Offset(dx, dy)
			r.route.root = p.View.Frame.rootOf(node)
			s := r.route.state
			s.headerY, s.cellTop = s.headerY+dy, s.cellTop+dy
			if dx != 0 {
				for i := range s.cellLefts {
					s.cellLefts[i] += dx
				}
			}
			p.tables = append(p.tables, r.route)
			p.recordTableRoute(r)
		}
	}
}

func (p *Page) finishTableOwner(owner *identityOwner) {
	scope := owner.tableScope()
	if scope == nil {
		return
	}
	owned := scope.owned[:0]
	for _, r := range scope.owned {
		p.identityWork.tables++
		if r.owner != owner {
			continue
		}
		s := r.route.state
		if owner.holds(p, r.declared) {
			owned = append(owned, r)
		} else {
			if s.route == r {
				detachTableState(s)
			}
			r.owner, r.page, r.saved = nil, nil, nil
		}
	}
	clear(scope.owned[len(owned):])
	scope.owned = trimFlexCapacity(owned)
	if !owner.active {
		clear(scope.routes)
		scope.routes = nil
	}
	if len(scope.owned)+len(scope.routes) == 0 {
		owner.routes.tables = nil
	}
}

func detachTableState(s *TableState) {
	s.route = nil
	s.rows, s.page, s.rowFirst, s.rowEnd, s.scope = 0, 0, 0, 0, 0
	s.tabRows, s.cellLefts = nil, nil
	s.Scroll.ID, s.Scroll.scope, s.Scroll.dragging = gfx.ID{}, gfx.ID{}, false
	s.Scroll.track, s.Scroll.trackBar = 0, gfx.ID{}
}
