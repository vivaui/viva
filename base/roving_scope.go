package base

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
)

type rovingScope struct {
	owned, routes []*rover
}

func (owner *identityOwner) rovingScope() *rovingScope {
	if owner.routes == nil {
		return nil
	}
	return owner.routes.roving
}

func (owner *identityOwner) makeRovingScope() *rovingScope {
	if owner.routes == nil {
		owner.routes = &routeScope{}
	}
	if owner.routes.roving == nil {
		owner.routes.roving = &rovingScope{}
	}
	return owner.routes.roving
}

func (owner *identityOwner) rovingCount() int {
	if scope := owner.rovingScope(); scope != nil {
		return len(scope.owned)
	}
	return 0
}

func (p *Page) keepRover(f *Frame, box Box, scope gfx.Scope, tabs bool) {
	if p.rovingRoutes == nil {
		p.rovingRoutes = make(map[gfx.Scope]*rover)
	}
	r := p.rovingRoutes[scope]
	if r == nil {
		r = &rover{scope: scope}
		p.rovingRoutes[scope] = r
		p.rovingPeak = max(p.rovingPeak, len(p.rovingRoutes))
	}
	owner := p.identityOwner()
	moved := r.owner != owner
	if moved {
		if r.owner != nil {
			invalidateIdentityOwner(r.owner)
			p.queueIdentityOwner(r.owner)
		}
		owned := owner.makeRovingScope()
		owned.owned = append(owned.owned, r)
		r.owner = owner
	}
	if !moved && r.epoch == p.epoch {
		return
	}
	r.f, r.Node, r.tabs, r.epoch = f, box.i, tabs, p.epoch
	owner.touched++
	p.appendRoverRoutes([]*rover{r})
}

func (p *Page) appendRoverRoutes(routes []*rover) {
	p.rovers = append(p.rovers, routes...)
	for _, memo := range p.routeScopes() {
		scope := memo.makeRovingScope()
		scope.routes = append(scope.routes, routes...)
	}
}

func (p *Page) keepMemoRovers(memo *memoEntry) {
	if scope := memo.rovingScope(); scope != nil {
		p.appendRoverRoutes(scope.routes)
	}
}

func (p *Page) finishRoverOptions() {
	for _, r := range p.rovers {
		if r.epoch != p.epoch {
			continue
		}
		n := &r.f.Nodes[r.Node]
		r.disabled = r.f.Disabled(n)
		r.orientation = TabsHorizontal
		old := len(r.options)
		options := r.options[:0]
		if r.tabs {
			d := &WidgetsOf(r.f).tabs[n.Aux]
			if d.vertical {
				r.orientation = TabsVertical
			}
			for i := range d.labels {
				options = append(options, style.SegmentOption{ID: d.scope.At(i), Disabled: r.disabled})
			}
		} else {
			for _, option := range WidgetsOf(r.f).segmented[n.Aux].options {
				options = append(options, style.SegmentOption{ID: option.ID, Disabled: option.Disabled || r.disabled})
			}
		}
		if len(options) < old {
			clear(options[len(options):old])
		}
		r.options = trimFlexCapacity(options)
	}
}

func (p *Page) finishRovingOwner(owner *identityOwner) {
	scope := owner.rovingScope()
	if scope == nil {
		return
	}
	owned := scope.owned[:0]
	for _, r := range scope.owned {
		p.identityWork.roving++
		if r.owner != owner {
			continue
		}
		if owner.holds(p, r.epoch) {
			owned = append(owned, r)
		} else {
			delete(p.rovingRoutes, r.scope)
			r.owner, r.f, r.options = nil, nil, nil
		}
	}
	clear(scope.owned[len(owned):])
	scope.owned = trimFlexCapacity(owned)
	if !owner.active {
		clear(scope.routes)
		scope.routes = nil
	}
	if len(scope.owned)+len(scope.routes) == 0 {
		owner.routes.roving = nil
	}
}

func (p *Page) trimRovingRoutes() {
	if len(p.rovingRoutes) == 0 {
		p.rovingRoutes, p.rovingPeak = nil, 0
		return
	}
	if p.rovingPeak <= 128 || len(p.rovingRoutes) > p.rovingPeak/4 {
		return
	}
	next := make(map[gfx.Scope]*rover, len(p.rovingRoutes))
	for scope, r := range p.rovingRoutes {
		next[scope] = r
	}
	p.rovingRoutes, p.rovingPeak = next, len(next)
}
