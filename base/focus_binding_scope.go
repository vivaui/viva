package base

import "github.com/vivaui/viva/gfx"

type focusOwnerLife struct {
	owner    *identityOwner
	state    focusState
	declared uint32
	at       gfx.ID
}

type focusBindingScope struct {
	owned, routes []*focusOwnerLife
}

func (owner *identityOwner) focusBindingScope() *focusBindingScope {
	if owner.routes == nil {
		return nil
	}
	return owner.routes.focusBindings
}

func (owner *identityOwner) makeFocusBindingScope() *focusBindingScope {
	if owner.routes == nil {
		owner.routes = &routeScope{}
	}
	if owner.routes.focusBindings == nil {
		owner.routes.focusBindings = &focusBindingScope{}
	}
	return owner.routes.focusBindings
}

func (owner *identityOwner) focusBindingCount() int {
	if scope := owner.focusBindingScope(); scope != nil {
		return len(scope.owned)
	}
	return 0
}

func (p *Page) recordFocusBindings(routes []*focusOwnerLife) {
	for _, memo := range p.routeScopes() {
		scope := memo.makeFocusBindingScope()
		scope.routes = append(scope.routes, routes...)
	}
}

func (p *Page) keepMemoFocusBindings(memo *memoEntry) {
	if scope := memo.focusBindingScope(); scope != nil {
		for _, life := range scope.routes {
			life.state.keep(p, life)
		}
		p.recordFocusBindings(scope.routes)
	}
}

func (p *Page) memoFocusBindingsUnchanged(memo *memoEntry) bool {
	if scope := memo.focusBindingScope(); scope != nil {
		for _, life := range scope.routes {
			if life.owner == nil || life.state == nil || !life.owner.current(p.epoch) {
				return false
			}
		}
	}
	return true
}

func (p *Page) finishFocusBindingOwner(owner *identityOwner) {
	scope := owner.focusBindingScope()
	if scope == nil {
		return
	}
	owned := scope.owned[:0]
	for _, life := range scope.owned {
		p.identityWork.focusBindings++
		if life.owner != owner {
			continue
		}
		if owner.holds(p, life.declared) {
			owned = append(owned, life)
		} else {
			life.state.drop(p, life)
		}
	}
	clear(scope.owned[len(owned):])
	scope.owned = trimFlexCapacity(owned)
	if !owner.active {
		clear(scope.routes)
		scope.routes = nil
	}
	if len(scope.owned)+len(scope.routes) == 0 {
		owner.routes.focusBindings = nil
	}
}

func (p *Page) trimFocusFields() {
	if len(p.focusFields) == 0 {
		p.focusFields, p.focusPeak = nil, 0
		return
	}
	if p.focusPeak <= 128 || len(p.focusFields) > p.focusPeak/4 {
		return
	}
	next := make(map[any]any, len(p.focusFields))
	for field, state := range p.focusFields {
		next[field] = state
	}
	p.focusFields, p.focusPeak = next, len(next)
}
