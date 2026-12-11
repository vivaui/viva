package base

type fileDropRoute struct {
	routeLife
	state *FileDropState
	rect  Rect
	over  bool
}

type fileDropScope struct {
	owned, routes []*fileDropRoute
}

func (owner *identityOwner) fileDropScope() *fileDropScope {
	if owner.routes == nil {
		return nil
	}
	return owner.routes.drops
}

func (owner *identityOwner) makeFileDropScope() *fileDropScope {
	if owner.routes == nil {
		owner.routes = &routeScope{}
	}
	if owner.routes.drops == nil {
		owner.routes.drops = &fileDropScope{}
	}
	return owner.routes.drops
}

func (owner *identityOwner) fileDropCount() int {
	if scope := owner.fileDropScope(); scope != nil {
		return len(scope.owned)
	}
	return 0
}

func (p *Page) keepFileDrop(state *FileDropState) {
	r := state.route
	if r == nil {
		r = &fileDropRoute{state: state}
		state.route = r
	}
	moved, fresh := r.declare(p)
	if moved {
		scope := r.owner.makeFileDropScope()
		scope.owned = append(scope.owned, r)
	}
	if moved || fresh {
		p.appendFileDropRoutes([]*fileDropRoute{r})
	}
}

func (p *Page) appendFileDropRoutes(routes []*fileDropRoute) {
	for _, r := range routes {
		p.fileDrops = append(p.fileDrops, r.state)
	}
	for _, memo := range p.routeScopes() {
		scope := memo.makeFileDropScope()
		scope.routes = append(scope.routes, routes...)
	}
}

func (p *Page) keepMemoFileDrops(memo *memoEntry) {
	if scope := memo.fileDropScope(); scope != nil {
		p.appendFileDropRoutes(scope.routes)
	}
}

func (p *Page) memoFileDropsUnchanged(memo *memoEntry) bool {
	if scope := memo.fileDropScope(); scope != nil {
		for _, r := range scope.routes {
			s := r.state
			if s.route != r || r.owner == nil || !r.owner.current(p.epoch) ||
				s.over != r.over || len(s.files) != 0 || len(s.paths) != 0 {
				return false
			}
		}
	}
	return true
}

func (p *Page) finishFileDropPaint() {
	for _, state := range p.fileDrops {
		r := state.route
		if r == nil || r.declared != p.epoch {
			continue
		}
		r.rect, r.over = state.readGeometry(), state.over
	}
}

// readGeometry reads where the drop region is now from the frame, with the
// room its hit area reaches beyond its rectangle.
func (state *FileDropState) readGeometry() Rect {
	n := &state.frame.Nodes[state.node]
	if n.Ext == 0 {
		return n.Rect
	}
	h := state.frame.Exts[n.Ext].hitOut
	return Rect{X: n.Rect.X - h[3], Y: n.Rect.Y - h[0], Width: n.Rect.Width + h[1] + h[3], Height: n.Rect.Height + h[0] + h[2]}
}

func (p *Page) replayFileDropGeometry(memo *memoEntry, dx, dy float32) {
	if scope := memo.fileDropScope(); scope != nil {
		for _, r := range scope.routes {
			r.rect = r.rect.Offset(dx, dy)
		}
	}
}

func (p *Page) finishFileDropOwner(owner *identityOwner) {
	scope := owner.fileDropScope()
	if scope == nil {
		return
	}
	owned := scope.owned[:0]
	for _, r := range scope.owned {
		p.identityWork.drops++
		if r.owner != owner {
			continue
		}
		s := r.state
		if s.route != r {
			r.owner, r.page = nil, nil
		} else if owner.holds(p, r.declared) {
			owned = append(owned, r)
		} else {
			s.frame, s.declared, s.over = nil, false, false
			r.owner, r.page, r.rect = nil, nil, Rect{}
		}
	}
	clear(scope.owned[len(owned):])
	scope.owned = trimFlexCapacity(owned)
	if !owner.active {
		clear(scope.routes)
		scope.routes = nil
	}
	if len(scope.owned)+len(scope.routes) == 0 {
		owner.routes.drops = nil
	}
}
