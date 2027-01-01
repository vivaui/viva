package base

import (
	"slices"

	"github.com/vivaui/viva/gfx"
)

// A Select's key and wheel handlers read what its last declaration gave it. A
// scope that holds one keeps the Select in the page's routes while it is not
// declared, and declares again when what it would declare now differs, or when
// a key chose an option that its declaration has yet to report.
type selectScope struct {
	owned, routes []*selectRoute
}

type selectRoute struct {
	routeLife
	state *SelectState
	saved *selectInputs
}

type selectInputs struct {
	trigger                          gfx.ID
	labels                           []string
	disabled                         []bool
	selected, first, visible, chosen int
	open                             bool
	listMaxWidth, listMaxHeight      float32
}

func (saved *selectInputs) capture(s *SelectState) {
	saved.trigger, saved.selected, saved.first, saved.visible, saved.chosen = s.trigger, s.selected, s.First, s.Visible, s.chosen
	saved.open, saved.listMaxWidth, saved.listMaxHeight = s.Open, s.listMaxWidth, s.listMaxHeight
	saved.labels = append(saved.labels[:0], s.labels...)
	saved.disabled = append(saved.disabled[:0], s.disabled...)
}

func (s *SelectState) sameInputs(saved *selectInputs) bool {
	return saved.open == s.Open && saved.first == s.First && saved.visible == s.Visible &&
		saved.selected == s.selected && saved.chosen == s.chosen && saved.trigger == s.trigger &&
		saved.listMaxWidth == s.listMaxWidth && saved.listMaxHeight == s.listMaxHeight &&
		slices.Equal(saved.labels, s.labels) && slices.Equal(saved.disabled, s.disabled)
}

func (owner *identityOwner) selectScope() *selectScope {
	if owner.routes == nil {
		return nil
	}
	return owner.routes.selects
}

func (owner *identityOwner) makeSelectScope() *selectScope {
	if owner.routes == nil {
		owner.routes = &routeScope{}
	}
	if owner.routes.selects == nil {
		owner.routes.selects = &selectScope{}
	}
	return owner.routes.selects
}

func (owner *identityOwner) selectCount() int {
	if scope := owner.selectScope(); scope != nil {
		return len(scope.owned)
	}
	return 0
}

func (p *Page) keepSelect(s *SelectState) {
	r := s.route
	if r == nil || r.state != s {
		r = &selectRoute{state: s}
		s.route = r
	}
	moved, fresh := r.declare(p)
	if moved {
		scope := r.owner.makeSelectScope()
		scope.owned = append(scope.owned, r)
	}
	if r.saved == nil {
		r.saved = new(selectInputs)
	}
	if moved || fresh {
		p.appendSelectRoutes([]*selectRoute{r})
	}
}

func (p *Page) appendSelectRoutes(routes []*selectRoute) {
	for _, r := range routes {
		p.selects = append(p.selects, r.state)
	}
	for _, memo := range p.routeScopes() {
		scope := memo.makeSelectScope()
		scope.routes = append(scope.routes, routes...)
	}
}

// selectsOutOfSight closes the list of every Select of this paint whose trigger is
// scrolled out of sight, and reports whether any was, as combosOutOfSight does for a
// Combobox: a list follows its trigger while any of it can be seen, and closes with
// none of it in view. The paint that showed the list is made again with it closed.
// A Select whose caller is kept is declared all the same while its list is open.
func (p *Page) selectsOutOfSight() bool {
	f := p.ctx.f
	closed := false
	for i := range WidgetsOf(f).selects {
		d := &WidgetsOf(f).selects[i]
		if d.state.Open && !f.Visible(&f.Nodes[d.node]) {
			d.state.Open = false
			closed = true
		}
	}
	return closed
}

// finishSelectOptions takes what the Selects of this paint were declared with,
// once the Box methods that follow their declaration have had their say.
func (p *Page) finishSelectOptions() {
	for _, s := range p.selects {
		if s.entering {
			s.entering = false
			// Only now are the disabled options known. The list traps the focus, so
			// without this its keys would reach nobody.
			if at := s.enter(); at >= 0 && s.Open && p.ctx.f.Surface != nil {
				s.reveal(at)
				p.ctx.f.Surface.RequestFocusOnce(s.scope.At(at))
			}
		}
		if r := s.route; r != nil && r.declared == p.epoch && r.saved != nil {
			r.saved.capture(s)
		}
	}
}

func (p *Page) keepMemoSelects(memo *memoEntry) {
	if scope := memo.selectScope(); scope != nil && len(scope.routes) != 0 {
		p.appendSelectRoutes(scope.routes)
		for _, r := range scope.routes {
			if r.state.Open {
				p.overlay = true // its open list holds the pointer and keys, as when declared
			}
		}
	}
}

func (p *Page) memoSelectsUnchanged(memo *memoEntry) bool {
	if scope := memo.selectScope(); scope != nil {
		for _, r := range scope.routes {
			s := r.state
			if s.route != r || r.owner == nil || !r.owner.current(p.epoch) || r.saved == nil ||
				!s.sameInputs(r.saved) || s.chosen != 0 {
				return false
			}
		}
	}
	return true
}

func (p *Page) finishSelectOwner(owner *identityOwner) {
	scope := owner.selectScope()
	if scope == nil {
		return
	}
	owned := scope.owned[:0]
	for _, r := range scope.owned {
		p.identityWork.selects++
		if r.owner != owner {
			continue
		}
		if owner.holds(p, r.declared) && r.state.route == r {
			owned = append(owned, r)
		} else {
			if r.state.route == r {
				r.state.route = nil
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
		owner.routes.selects = nil
	}
}
