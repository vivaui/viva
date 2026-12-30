package base

import "github.com/vivaui/viva/gfx"

type textSelectionScope struct {
	owned, routes []*textSelectionRoute
}

type textSelectionRoute struct {
	routeLife
	state *TextSelectionState
	saved *textSelectionInputs
}

type textSelectionInputs struct {
	selection         TextSelection
	focused           gfx.ID
	scroll            float32
	pressed, moved    bool
	menuOpen, menuWas bool
}

func (s *TextSelectionState) inputs() textSelectionInputs {
	inputs := textSelectionInputs{
		selection: s.Selection, pressed: s.pressed, moved: s.moved,
		menuOpen: s.menuOpen, menuWas: s.menuWas,
	}
	if s.canvas != nil {
		inputs.focused = s.canvas.Focused()
	}
	if s.scroll != nil {
		inputs.scroll = s.scroll.Offset
	}
	return inputs
}

func (owner *identityOwner) textSelectionScope() *textSelectionScope {
	if owner.routes == nil {
		return nil
	}
	return owner.routes.textSelections
}

func (owner *identityOwner) makeTextSelectionScope() *textSelectionScope {
	if owner.routes == nil {
		owner.routes = &routeScope{}
	}
	if owner.routes.textSelections == nil {
		owner.routes.textSelections = &textSelectionScope{}
	}
	return owner.routes.textSelections
}

func (owner *identityOwner) textSelectionCount() int {
	if scope := owner.textSelectionScope(); scope != nil {
		return len(scope.owned)
	}
	return 0
}

func (p *Page) keepTextSelection(state *TextSelectionState) {
	r := state.route
	if r == nil || r.state != state {
		r = &textSelectionRoute{state: state}
		state.route = r
	}
	moved, fresh := r.declare(p)
	if moved {
		scope := r.owner.makeTextSelectionScope()
		scope.owned = append(scope.owned, r)
	}
	if r.saved == nil {
		r.saved = new(textSelectionInputs)
	}
	if moved || fresh {
		p.recordTextSelections([]*textSelectionRoute{r})
	}
}

func (p *Page) recordTextSelections(routes []*textSelectionRoute) {
	for _, memo := range p.routeScopes() {
		scope := memo.makeTextSelectionScope()
		scope.routes = append(scope.routes, routes...)
	}
}

func (p *Page) keepMemoTextSelections(memo *memoEntry) {
	if scope := memo.textSelectionScope(); scope != nil {
		for _, r := range scope.routes {
			r.state.canvas, r.state.page, r.state.scrollNode = p.ctx.f.Surface, p, -1
		}
		p.recordTextSelections(scope.routes)
	}
}

func (p *Page) memoTextSelectionsUnchanged(memo *memoEntry) bool {
	if scope := memo.textSelectionScope(); scope != nil {
		for _, r := range scope.routes {
			s := r.state
			if s.route != r || r.owner == nil || !r.owner.current(p.epoch) || r.saved == nil ||
				*r.saved != s.inputs() || s.pressed || s.menuOpen != s.menuWas {
				return false
			}
		}
	}
	return true
}

func (p *Page) finishTextSelectionOptions() {
	for _, state := range p.ctx.f.textAreas {
		if r := state.route; r != nil && r.declared == p.epoch && r.saved != nil {
			*r.saved = state.inputs()
		}
	}
}

func (p *Page) replayTextSelectionGeometry(memo *memoEntry, dx, dy float32) {
	if scope := memo.textSelectionScope(); scope != nil {
		for _, r := range scope.routes {
			s := r.state
			for i := range s.texts {
				s.texts[i].bounds = s.texts[i].bounds.Offset(dx, dy)
			}
			for i := range s.lines {
				s.lines[i].bounds = s.lines[i].bounds.Offset(dx, dy)
			}
			if s.scroll != nil {
				if route := p.View.Frame.scrollRouteFor(s.scroll); route != nil {
					s.scrollRect = route.bounds
				}
			}
		}
	}
}

func (p *Page) finishTextSelectionOwner(owner *identityOwner) {
	scope := owner.textSelectionScope()
	if scope == nil {
		return
	}
	owned := scope.owned[:0]
	for _, r := range scope.owned {
		p.identityWork.textSelections++
		if r.owner != owner {
			continue
		}
		if owner.holds(p, r.declared) && r.state.route == r {
			owned = append(owned, r)
		} else {
			if s := r.state; s.route == r {
				s.route, s.canvas, s.page, s.scroll = nil, nil, nil, nil
				s.scrollNode = -1
				s.pressed, s.moved, s.menuOpen, s.menuWas, s.focused = false, false, false, false, false
				// The slices are given up, not zeroed: a state copied by value
				// shares them with the copy that holds the texts now.
				s.texts, s.lines = nil, nil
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
		owner.routes.textSelections = nil
	}
}

func (f *Frame) inTextSelectionArea() bool {
	if len(f.textAreas) == 0 {
		return false
	}
	for node := f.Parent; node >= 0; node = f.Nodes[node].Parent {
		if ext := f.Nodes[node].Ext; ext != 0 && f.Exts[ext].textArea != 0 {
			return true
		}
	}
	return false
}
