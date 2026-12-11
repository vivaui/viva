package base

type effectOwnerLife struct {
	owner    *identityOwner
	state    effectState
	declared uint32
}

type effectScope struct {
	owned, routes []*effectOwnerLife
}

func (owner *identityOwner) effectScope() *effectScope {
	if owner.routes == nil {
		return nil
	}
	return owner.routes.effects
}

func (owner *identityOwner) makeEffectScope() *effectScope {
	if owner.routes == nil {
		owner.routes = &routeScope{}
	}
	if owner.routes.effects == nil {
		owner.routes.effects = &effectScope{}
	}
	return owner.routes.effects
}

func (owner *identityOwner) effectCount() int {
	if scope := owner.effectScope(); scope != nil {
		return len(scope.owned)
	}
	return 0
}

func (p *Page) recordEffects(routes []*effectOwnerLife) {
	for _, memo := range p.routeScopes() {
		scope := memo.makeEffectScope()
		scope.routes = append(scope.routes, routes...)
	}
}

func (p *Page) keepMemoEffects(memo *memoEntry) {
	if scope := memo.effectScope(); scope != nil {
		for _, life := range scope.routes {
			life.state.keep(p, life)
		}
		p.recordEffects(scope.routes)
	}
}

func (p *Page) memoEffectsUnchanged(memo *memoEntry) bool {
	if scope := memo.effectScope(); scope != nil {
		for _, life := range scope.routes {
			if life.owner == nil || life.state == nil || !life.owner.current(p.epoch) || !life.state.unchanged(p, life) {
				return false
			}
		}
	}
	return true
}

func (p *Page) finishEffectOwner(owner *identityOwner) {
	scope := owner.effectScope()
	if scope == nil {
		return
	}
	owned := scope.owned[:0]
	for _, life := range scope.owned {
		p.identityWork.effects++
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
		owner.routes.effects = nil
	}
}
