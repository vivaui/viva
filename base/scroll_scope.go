package base

import "github.com/vivaui/viva/gfx"

// Input geometry belongs to the view, not to its current layout nodes. A Memo
// keeps the route fragment it painted, including the routes of retained children.
type scrollRoute struct {
	state           *ScrollState
	slot            *scrollSlot
	bounds, visible Rect
	root            int32
	manual          bool
	hovered         bool
}

type scrollScope struct {
	ids    []gfx.ID
	routes []scrollRoute
	at     Rect
	from   uint32
}

func (f *Frame) scrollRouteFor(state *ScrollState) *scrollRoute {
	for i := range f.scrollRoutes {
		if f.scrollRoutes[i].state == state {
			return &f.scrollRoutes[i]
		}
	}
	return nil
}

func (owner *identityOwner) scrollCount() int {
	scope := owner.scrollScope()
	if scope == nil {
		return 0
	}
	return len(scope.ids)
}

func (owner *identityOwner) scrollScope() *scrollScope {
	if owner.routes == nil {
		return nil
	}
	return owner.routes.scrolls
}

func (owner *identityOwner) makeScrollScope() *scrollScope {
	if owner.routes == nil {
		owner.routes = &routeScope{}
	}
	if owner.routes.scrolls == nil {
		owner.routes.scrolls = &scrollScope{}
	}
	return owner.routes.scrolls
}

func (f *Frame) registerScroll(i int32, state *ScrollState) {
	n := &f.Nodes[i]
	visible := n.Rect
	for parent := n.Parent; parent >= 0; parent = f.Nodes[parent].Parent {
		clip := &f.Nodes[parent]
		if clip.Flags&flagClip != 0 {
			visible = intersect(visible, clip.Rect)
		}
	}
	route := scrollRoute{
		state: state, bounds: n.Rect, visible: visible,
		root: f.rootOf(i), manual: f.Exts[n.Ext].scrollManual,
	}
	if slot := f.Scrolls.slots[state.ID]; slot != nil && &slot.state == state {
		route.slot = slot
	}
	if page := f.page; page != nil {
		route.hovered = page.PointerOver(n.Rect)
		if page.paintingMemo == nil {
			scope := page.rootScope.makeScrollScope()
			scope.routes = append(scope.routes, route)
		}
	}
	f.scrollRoutes = append(f.scrollRoutes, route)
}

func (p *Page) memoScrollsUnchanged(entry *memoEntry) bool {
	if scope := entry.scrollScope(); scope != nil {
		for _, route := range scope.routes {
			slot := route.slot
			if slot == nil || slot.state != slot.painted {
				return false
			}
			state := &slot.state
			hovered := p.PointerOver(route.bounds)
			if state.pull != 0 || state.touching || state.Dragging() ||
				state.bars && !state.barsAlways && (state.barLit || hovered || hovered != route.hovered) {
				return false
			}
		}
	}
	return true
}

func (p *Page) retainScrollAncestors() {
	for _, entry := range p.recording {
		if entry.routes == nil {
			entry.routes = &routeScope{}
		}
		if entry.routes.scrolls == nil {
			entry.routes.scrolls = &scrollScope{}
		}
	}
}

func (p *Page) keepScrollRoutes(entry *memoEntry, rect Rect) {
	scope := entry.scrollScope()
	if scope == nil {
		return
	}
	f := p.View.Frame
	routes := f.scrollRoutes[scope.from:]
	old := len(scope.routes)
	scope.routes = append(scope.routes[:0], routes...)
	if old > len(scope.routes) && old <= cap(scope.routes) {
		clear(scope.routes[len(scope.routes):old])
	}
	scope.routes = trimFlexCapacity(scope.routes)
	scope.at = rect
}

func (f *Frame) replayScrollRoutes(entry *memoEntry, i int32, rect Rect) {
	if scope := entry.scrollScope(); scope != nil && len(scope.routes) != 0 {
		from := len(f.scrollRoutes)
		f.scrollRoutes = append(f.scrollRoutes, scope.routes...)
		root := f.rootOf(i)
		for at := from; at < len(f.scrollRoutes); at++ {
			route := &f.scrollRoutes[at]
			route.bounds = route.bounds.Offset(rect.X-scope.at.X, rect.Y-scope.at.Y)
			route.visible = route.visible.Offset(rect.X-scope.at.X, rect.Y-scope.at.Y)
			route.root = root
		}
	}
}
