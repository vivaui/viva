package base

import "github.com/vivaui/viva/gfx"

type numericScope struct {
	sliders, sliderRoutes []*sliderRoute
	splits, splitRoutes   []*splitterRoute
}

type sliderRoute struct {
	routeLife
	state *SliderState
	saved *SliderState
}

type splitterRoute struct {
	routeLife
	state *SplitterState
	saved *SplitterState
}

func (owner *identityOwner) numericScope() *numericScope {
	if owner.routes == nil {
		return nil
	}
	return owner.routes.numeric
}

func (owner *identityOwner) makeNumericScope() *numericScope {
	if owner.routes == nil {
		owner.routes = &routeScope{}
	}
	if owner.routes.numeric == nil {
		owner.routes.numeric = &numericScope{}
	}
	return owner.routes.numeric
}

func (owner *identityOwner) numericCount() int {
	if scope := owner.numericScope(); scope != nil {
		return len(scope.sliders) + len(scope.splits)
	}
	return 0
}

func (p *Page) keepSlider(state *SliderState) {
	route := state.route
	if route == nil {
		route = &sliderRoute{state: state}
		state.route = route
	}
	moved, fresh := route.declare(p)
	if moved {
		scope := route.owner.makeNumericScope()
		scope.sliders = append(scope.sliders, route)
	}
	if !moved && !fresh {
		return
	}
	// The snapshot is compared when the scope that holds the slider or
	// splitter, or the page's root, asks whether it still holds what it
	// declared.
	if route.saved == nil {
		route.saved = new(SliderState)
	}
	p.appendSliderRoutes([]*sliderRoute{route})
}

func (p *Page) keepSplitter(state *SplitterState) {
	route := state.route
	if route == nil {
		route = &splitterRoute{state: state}
		state.route = route
	}
	moved, fresh := route.declare(p)
	if moved {
		scope := route.owner.makeNumericScope()
		scope.splits = append(scope.splits, route)
	}
	if !moved && !fresh {
		return
	}
	// The snapshot is compared when the scope that holds the slider or
	// splitter, or the page's root, asks whether it still holds what it
	// declared.
	if route.saved == nil {
		route.saved = new(SplitterState)
	}
	p.appendSplitRoutes([]*splitterRoute{route})
}

func (p *Page) appendSliderRoutes(routes []*sliderRoute) {
	for _, route := range routes {
		p.sliders = append(p.sliders, route.state)
	}
	for _, memo := range p.routeScopes() {
		scope := memo.makeNumericScope()
		scope.sliderRoutes = append(scope.sliderRoutes, routes...)
	}
}

func (p *Page) appendSplitRoutes(routes []*splitterRoute) {
	for _, route := range routes {
		p.splitters = append(p.splitters, route.state)
	}
	for _, memo := range p.routeScopes() {
		scope := memo.makeNumericScope()
		scope.splitRoutes = append(scope.splitRoutes, routes...)
	}
}

func (p *Page) keepMemoNumeric(memo *memoEntry) {
	if scope := memo.numericScope(); scope != nil {
		p.appendSliderRoutes(scope.sliderRoutes)
		p.appendSplitRoutes(scope.splitRoutes)
	}
}

func (p *Page) memoNumericUnchanged(memo *memoEntry) bool {
	if scope := memo.numericScope(); scope != nil {
		for _, route := range scope.sliderRoutes {
			s := route.state
			if s.route != route || route.saved == nil || !route.owner.current(p.epoch) ||
				s.dragging || s.moved || *route.saved != *s {
				return false
			}
		}
		for _, route := range scope.splitRoutes {
			s := route.state
			if s.route != route || route.saved == nil || !route.owner.current(p.epoch) ||
				s.dragging || *route.saved != *s {
				return false
			}
		}
	}
	return true
}

func (p *Page) finishNumericPaint() {
	for _, state := range p.sliders {
		if route := state.route; route != nil && route.declared == p.epoch && route.saved != nil {
			*route.saved = *state
		}
	}
	for _, state := range p.splitters {
		if route := state.route; route != nil && route.declared == p.epoch && route.saved != nil {
			*route.saved = *state
		}
	}
}

func (p *Page) replayNumericGeometry(memo *memoEntry, dx, dy float32) {
	if scope := memo.numericScope(); scope != nil {
		for _, route := range scope.sliderRoutes {
			state := route.state
			state.area.X, state.area.Y = state.area.X+dx, state.area.Y+dy
			*route.saved = *state
		}
	}
}

func (p *Page) finishNumericOwner(owner *identityOwner) {
	scope := owner.numericScope()
	if scope == nil {
		return
	}
	sliders := scope.sliders[:0]
	for _, route := range scope.sliders {
		p.identityWork.numeric++
		if route.owner != owner {
			continue
		}
		s := route.state
		if s.route != route {
			route.owner, route.page = nil, nil
		} else if owner.holds(p, route.declared) {
			sliders = append(sliders, route)
		} else {
			s.ID, s.area, s.dragging, s.moved, s.grab = gfx.ID{}, Rect{}, false, false, 0
			route.owner, route.page, route.saved = nil, nil, nil
		}
	}
	clear(scope.sliders[len(sliders):])
	scope.sliders = trimFlexCapacity(sliders)
	splits := scope.splits[:0]
	for _, route := range scope.splits {
		p.identityWork.numeric++
		if route.owner != owner {
			continue
		}
		s := route.state
		if s.route != route {
			route.owner, route.page = nil, nil
		} else if owner.holds(p, route.declared) {
			splits = append(splits, route)
		} else {
			s.ID, s.dragging = gfx.ID{}, false
			route.owner, route.page, route.saved = nil, nil, nil
		}
	}
	clear(scope.splits[len(splits):])
	scope.splits = trimFlexCapacity(splits)
	if !owner.active {
		clear(scope.sliderRoutes)
		clear(scope.splitRoutes)
		scope.sliderRoutes, scope.splitRoutes = nil, nil
	}
	if len(scope.sliders)+len(scope.splits)+len(scope.sliderRoutes)+len(scope.splitRoutes) == 0 {
		owner.routes.numeric = nil
	}
}
