package base

import "github.com/vivaui/viva/gfx"

type focusScope struct {
	owned, routes []*groupStop
}

func (owner *identityOwner) focusScope() *focusScope {
	if owner.routes == nil {
		return nil
	}
	return owner.routes.groups
}

func (owner *identityOwner) makeFocusScope() *focusScope {
	if owner.routes == nil {
		owner.routes = &routeScope{}
	}
	if owner.routes.groups == nil {
		owner.routes.groups = &focusScope{}
	}
	return owner.routes.groups
}

func (owner *identityOwner) focusGroupCount() int {
	if scope := owner.focusScope(); scope != nil {
		return len(scope.owned)
	}
	return 0
}

func (p *Page) keepFocusGroup(key, stop gfx.ID, axis FocusAxis, order FocusOrder, members []gfx.ID) {
	if p.groupStops == nil {
		p.groupStops = make(map[gfx.ID]*groupStop)
	}
	r := p.groupStops[key]
	if r == nil {
		r = &groupStop{key: key}
		p.groupStops[key] = r
		p.groupPeak = max(p.groupPeak, len(p.groupStops))
	}
	owner := p.identityOwner()
	moved := r.owner != owner
	if moved {
		if r.owner != nil {
			invalidateIdentityOwner(r.owner)
			p.queueIdentityOwner(r.owner)
		}
		scope := owner.makeFocusScope()
		scope.owned = append(scope.owned, r)
		r.owner = owner
	}
	if moved || r.epoch != p.epoch {
		owner.touched++
	}
	r.ID, r.epoch, r.axis, r.order = stop, p.epoch, axis, order
	old := len(r.ids)
	r.ids = append(r.ids[:0], members...)
	if len(r.ids) < old {
		clear(r.ids[len(r.ids):old])
	}
	r.ids = trimFlexCapacity(r.ids)
	start := len(p.groupIDs) - len(members)
	p.groups = append(p.groups, focusGroup{axis: axis, order: order, start: int32(start), end: int32(len(p.groupIDs))})
	p.recordFocusGroup(r)
}

// Groups register after their children paint. Keep this postorder in every
// enclosing Memo so nested groups take their keys before enclosing groups.
func (p *Page) recordFocusGroup(r *groupStop) {
	for memo := p.paintingMemo; memo != nil; memo = memo.parent {
		scope := memo.makeFocusScope()
		scope.routes = append(scope.routes, r)
	}
}

func (p *Page) replayFocusGroups(memo *memoEntry) {
	if scope := memo.focusScope(); scope != nil {
		for _, r := range scope.routes {
			start := int32(len(p.groupIDs))
			p.groupIDs = append(p.groupIDs, r.ids...)
			p.groups = append(p.groups, focusGroup{axis: r.axis, order: r.order, start: start, end: int32(len(p.groupIDs))})
			p.recordFocusGroup(r)
		}
	}
}

func (p *Page) finishFocusOwner(owner *identityOwner) {
	scope := owner.focusScope()
	if scope == nil {
		return
	}
	owned := scope.owned[:0]
	for _, r := range scope.owned {
		p.identityWork.groups++
		if r.owner != owner {
			continue
		}
		if owner.holds(p, r.epoch) {
			owned = append(owned, r)
		} else {
			delete(p.groupStops, r.key)
			r.owner, r.order, r.ids = nil, nil, nil
		}
	}
	clear(scope.owned[len(owned):])
	scope.owned = trimFlexCapacity(owned)
	if !owner.active {
		clear(scope.routes)
		scope.routes = nil
	}
	if len(scope.owned)+len(scope.routes) == 0 {
		owner.routes.groups = nil
	}
}

func (p *Page) trimFocusGroups() {
	if len(p.groupStops) == 0 {
		p.groupStops, p.groupPeak = nil, 0
		return
	}
	if p.groupPeak <= 128 || len(p.groupStops) > p.groupPeak/4 {
		return
	}
	next := make(map[gfx.ID]*groupStop, len(p.groupStops))
	for key, r := range p.groupStops {
		next[key] = r
	}
	p.groupStops, p.groupPeak = next, len(next)
}
