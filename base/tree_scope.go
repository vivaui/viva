package base

type treeScope struct {
	owned, routes []*treeRoute
}

type treeRoute struct {
	routeLife
	state  *TreeState
	list   *listLifetime
	inputs treeInputs
}

type treeInputs struct {
	list                               listInputs
	rowHeight, indent                  float32
	selectedColor                      Color
	customKeys                         bool
	node, background, display, canDrop bool
}

func (s *TreeState) treeInputs() treeInputs {
	return treeInputs{
		list: s.ListState.inputs(), rowHeight: s.RowHeight, indent: s.Indent,
		selectedColor: s.SelectedColor, customKeys: s.customKeys,
		node: s.Node != nil, background: s.RowBackground != nil,
		display: s.DisplayDepth != nil, canDrop: s.CanDrop != nil,
	}
}

func (owner *identityOwner) treeScope() *treeScope {
	if owner.routes == nil {
		return nil
	}
	return owner.routes.trees
}

func (owner *identityOwner) makeTreeScope() *treeScope {
	if owner.routes == nil {
		owner.routes = &routeScope{}
	}
	if owner.routes.trees == nil {
		owner.routes.trees = &treeScope{}
	}
	return owner.routes.trees
}

func (owner *identityOwner) treeCount() int {
	if scope := owner.treeScope(); scope != nil {
		return len(scope.owned)
	}
	return 0
}

func (p *Page) keepTree(state *TreeState) {
	r := state.route
	if r == nil {
		r = &treeRoute{state: state}
		state.route = r
	}
	moved, fresh := r.declare(p)
	if moved {
		scope := r.owner.makeTreeScope()
		scope.owned = append(scope.owned, r)
	}
	p.keepListLifetime(&state.ListState)
	r.list = state.list.lifetime
	if moved || fresh {
		p.appendTreeRoutes([]*treeRoute{r})
	}
}

func (p *Page) appendTreeRoutes(routes []*treeRoute) {
	for _, r := range routes {
		p.trees = append(p.trees, r.state)
	}
	for _, memo := range p.routeScopes() {
		scope := memo.makeTreeScope()
		scope.routes = append(scope.routes, routes...)
	}
}

func (p *Page) keepMemoTrees(memo *memoEntry) {
	if scope := memo.treeScope(); scope != nil {
		for _, r := range scope.routes {
			s := r.state
			s.f, s.list.f = p.View.Frame, p.View.Frame
			s.toggled, s.chosen, s.dropped = -1, -1, TreeMove{From: -1}
			if s.Glide.Duration > 0 {
				for _, row := range s.declared {
					p.View.Frame.Surface.RetainPose(row.item.ID, 0)
				}
			}
		}
		p.appendTreeRoutes(scope.routes)
	}
}

func (p *Page) finishTreeOptions() {
	for _, s := range p.trees {
		if r := s.route; r != nil && r.declared == p.epoch {
			r.inputs = s.treeInputs()
		}
	}
}

func (p *Page) memoTreesUnchanged(memo *memoEntry) bool {
	if scope := memo.treeScope(); scope != nil {
		for _, r := range scope.routes {
			s := r.state
			if s.route != r || s.list.lifetime != r.list || r.owner == nil ||
				!r.owner.current(p.epoch) || r.inputs != s.treeInputs() ||
				s.drag.pressed || s.drag.active || s.list.pending != listScrollNone || s.list.followFrame != 0 ||
				// What the application asked for since the last declaration is read
				// by the declaration: it has to run for the application to see it.
				s.toggled >= 0 || s.chosen >= 0 || s.dropped.From >= 0 {
				return false
			}
			if s.Glide.Duration > 0 && s.f != nil && s.f.Surface != nil {
				for _, row := range s.declared {
					if s.f.Surface.PoseAnimating(row.item.ID, 0) {
						return false
					}
				}
			}
		}
	}
	return true
}

func (p *Page) finishTreeOwner(owner *identityOwner) {
	scope := owner.treeScope()
	if scope == nil {
		return
	}
	owned := scope.owned[:0]
	for _, r := range scope.owned {
		p.identityWork.trees++
		if r.owner != owner {
			continue
		}
		s := r.state
		if s.route != r {
			r.owner, r.page = nil, nil
		} else if owner.holds(p, r.declared) {
			owned = append(owned, r)
		} else {
			s.f, s.Scroll, s.declared, s.names = nil, nil, nil, nil
			s.n, s.scope, s.rows, s.chevrons = 0, 0, 0, 0
			s.drag, s.typeahead = treeDrag{}, MenuTypeahead{}
			s.toggled, s.chosen, s.dropped = -1, -1, TreeMove{From: -1}
			r.owner, r.page, r.list = nil, nil, nil
		}
	}
	clear(scope.owned[len(owned):])
	scope.owned = trimFlexCapacity(owned)
	if !owner.active {
		clear(scope.routes)
		scope.routes = nil
	}
	if len(scope.owned)+len(scope.routes) == 0 {
		owner.routes.trees = nil
	}
}
