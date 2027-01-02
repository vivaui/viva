package base

// A ColorPicker keeps its open state and its staged color in the model, where
// the engine cannot see them: a scope that holds one compares what it declared
// with what the picker holds now, and declares again when they differ. An open
// panel holds the page's shortcuts, as any overlay does, and is placed from the
// trigger's rectangle, so a scope that moved is declared again.
type pickerScope struct {
	owned, routes []*pickerRoute
}

type pickerRoute struct {
	routeLife
	state  *ColorPickerState
	inputs pickerInputs
}

type pickerInputs struct {
	target                *Color
	draft                 ColorPickerValue
	open, showAlpha, live bool
	// applied and restoreFocus are one-shot: the application reads the first
	// and the painter takes the second, so a scope that ends its paint with
	// either still set has to declare again.
	applied, restoreFocus bool
}

func (s *ColorPickerState) pickerInputs() pickerInputs {
	return pickerInputs{
		target: s.target, draft: s.draft, open: s.open,
		showAlpha: s.showAlpha, live: s.live,
		applied: s.applied, restoreFocus: s.restoreFocus,
	}
}

func (owner *identityOwner) pickerScope() *pickerScope {
	if owner.routes == nil {
		return nil
	}
	return owner.routes.pickers
}

func (owner *identityOwner) makePickerScope() *pickerScope {
	if owner.routes == nil {
		owner.routes = &routeScope{}
	}
	if owner.routes.pickers == nil {
		owner.routes.pickers = &pickerScope{}
	}
	return owner.routes.pickers
}

func (owner *identityOwner) pickerCount() int {
	if scope := owner.pickerScope(); scope != nil {
		return len(scope.owned)
	}
	return 0
}

func (p *Page) keepPicker(s *ColorPickerState) {
	r := s.route
	if r == nil {
		r = &pickerRoute{state: s}
		s.route = r
	}
	moved, fresh := r.declare(p)
	if moved {
		scope := r.owner.makePickerScope()
		scope.owned = append(scope.owned, r)
	}
	if moved || fresh {
		p.pickers = append(p.pickers, r)
		for _, memo := range p.routeScopes() {
			scope := memo.makePickerScope()
			scope.routes = append(scope.routes, r)
		}
	}
}

// finishPickerOptions takes what the pickers of this paint were declared with,
// once the application has read what they report.
func (p *Page) finishPickerOptions() {
	for _, r := range p.pickers {
		r.inputs = r.state.pickerInputs()
	}
}

// finishPickerPaint takes the one-shots the painters took (the color a panel
// applied, the focus a closing panel gives back) after the paint: they are over
// then, and the scope need not declare again for them. Anything else a painter
// changed, the panel opening by a press on the trigger included, was not what
// the scope declared, and the scope declares again for it.
func (p *Page) finishPickerPaint() {
	for _, r := range p.pickers {
		if r.declared == p.epoch {
			s := r.state.pickerInputs()
			r.inputs.applied, r.inputs.restoreFocus = s.applied, s.restoreFocus
		}
	}
}

func (p *Page) keepMemoPickers(memo *memoEntry) {
	if scope := memo.pickerScope(); scope != nil && len(scope.routes) != 0 {
		for _, r := range scope.routes {
			// The part has no trigger element of its own in this paint: the
			// panel and the visibility check use the element that kept its place
			// and where the trigger lay in the part when it was last painted.
			r.state.placeNode, r.state.placeOffset = memo.keptNode, r.state.fieldOffset
			if r.state.open {
				p.overlay = true
				p.pickers = append(p.pickers, r)
			}
		}
		// A scope that is declared again holds the routes of the scopes it
		// keeps: they are recorded in it as they are declared.
		for _, m := range p.routeScopes() {
			s := m.makePickerScope()
			s.routes = append(s.routes, scope.routes...)
		}
	}
}

// pickersOutOfSight closes every ColorPicker of this paint whose trigger is
// scrolled out of sight, and reports whether any was: the panel hangs off its
// trigger while any of it can be seen, and with none of it in view it closes as
// a press outside closes it. A panel the trigger's painter closed this paint is
// reported so the paint is made again without its overlay.
func (p *Page) pickersOutOfSight() bool {
	f := p.ctx.f
	closed := false
	for _, r := range p.pickers {
		s := r.state
		if s.open {
			if s.placeNode >= 0 && int(s.placeNode) < len(f.Nodes) &&
				f.inSight(s.triggerRect(f), s.placeNode) {
				continue
			}
			s.ClosePanel()
			closed = true
			continue
		}
		if s.closedBySight {
			s.closedBySight = false
			closed = true
		}
	}
	return closed
}

func (p *Page) memoPickersUnchanged(memo *memoEntry) bool {
	if scope := memo.pickerScope(); scope != nil {
		for _, r := range scope.routes {
			s := r.state
			if s.route != r || r.owner == nil || !r.owner.current(p.epoch) ||
				r.inputs != s.pickerInputs() || r.inputs.applied || r.inputs.restoreFocus {
				return false
			}
		}
	}
	return true
}

func (p *Page) finishPickerOwner(owner *identityOwner) {
	scope := owner.pickerScope()
	if scope == nil {
		return
	}
	owned := scope.owned[:0]
	for _, r := range scope.owned {
		p.identityWork.pickers++
		if r.owner != owner {
			continue
		}
		if r.state.route != r {
			r.owner, r.page = nil, nil
		} else if owner.holds(p, r.declared) {
			owned = append(owned, r)
		} else {
			r.state.route = nil
			r.state.surface = nil
			r.owner, r.page = nil, nil
		}
	}
	clear(scope.owned[len(owned):])
	scope.owned = trimFlexCapacity(owned)
	if !owner.active {
		clear(scope.routes)
		scope.routes = nil
	}
	if len(scope.owned)+len(scope.routes) == 0 {
		owner.routes.pickers = nil
	}
}
