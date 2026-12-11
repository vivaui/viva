package base

import (
	"github.com/vivaui/viva/field"
	"github.com/vivaui/viva/gfx"
)

type formScope struct {
	owned, routes []*formRoute
}

type formRoute struct {
	routeLife
	state *FormFieldState
	saved *formInputs
}

type formInputs struct {
	error, description, message, label string
	forID                              gfx.ID
	orientation                        field.Orientation
	invalid, required                  bool
}

func (s *FormFieldState) inputs() formInputs {
	return formInputs{
		error: s.Error, description: s.Description, message: s.Message, label: s.Label,
		forID: s.For, orientation: s.Orientation, invalid: s.Invalid, required: s.Required,
	}
}

func (owner *identityOwner) formScope() *formScope {
	if owner.routes == nil {
		return nil
	}
	return owner.routes.forms
}

func (owner *identityOwner) makeFormScope() *formScope {
	if owner.routes == nil {
		owner.routes = &routeScope{}
	}
	if owner.routes.forms == nil {
		owner.routes.forms = &formScope{}
	}
	return owner.routes.forms
}

func (owner *identityOwner) formCount() int {
	if scope := owner.formScope(); scope != nil {
		return len(scope.owned)
	}
	return 0
}

func (p *Page) keepForm(state *FormFieldState) {
	r := state.route
	if r == nil {
		r = &formRoute{state: state}
		state.route = r
	}
	moved, fresh := r.declare(p)
	if moved {
		scope := r.owner.makeFormScope()
		scope.owned = append(scope.owned, r)
	}
	if r.saved == nil {
		r.saved = new(formInputs)
	}
	*r.saved = state.inputs()
	if moved || fresh {
		p.recordFormRoutes([]*formRoute{r})
	}
}

func (p *Page) recordFormRoutes(routes []*formRoute) {
	for _, memo := range p.routeScopes() {
		scope := memo.makeFormScope()
		scope.routes = append(scope.routes, routes...)
	}
}

func (p *Page) keepMemoForms(memo *memoEntry) {
	if scope := memo.formScope(); scope != nil {
		p.recordFormRoutes(scope.routes)
	}
}

func (p *Page) memoFormsUnchanged(memo *memoEntry) bool {
	if scope := memo.formScope(); scope != nil {
		for _, r := range scope.routes {
			if r.state.route != r || r.saved == nil || r.owner == nil ||
				!r.owner.current(p.epoch) || *r.saved != r.state.inputs() {
				return false
			}
		}
	}
	return true
}

func (p *Page) finishFormOwner(owner *identityOwner) {
	scope := owner.formScope()
	if scope == nil {
		return
	}
	owned := scope.owned[:0]
	for _, r := range scope.owned {
		p.identityWork.forms++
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
		owner.routes.forms = nil
	}
}
