package base

import "github.com/vivaui/viva/gfx"

type listScope struct {
	owned  []*listLifetime
	routes []*ListState
}

type listLifetime struct {
	state    *ListState
	owner    *identityOwner
	page     *Page
	declared uint32
	painted  listInputs
}

// Callbacks and the data they read remain covered by Memo's explicit value.
// The framework owns selection, measurement and scroll-request inputs.
type listInputs struct {
	choice                            rowChoice
	selection                         *Selection
	selectionVersion                  uint64
	heightVersion                     uint64
	n                                 int
	scrollX                           float32
	rowWidth                          float32
	handle                            gfx.Scope
	glide                             gfx.Motion
	noTypeahead                       bool
	key, label, name, header, reorder bool
}

func (s *ListState) inputs() listInputs {
	in := &s.list
	inputs := listInputs{
		choice: in.choice, selection: s.Selection, heightVersion: s.heightVersion,
		n: in.n, scrollX: in.scrollX, rowWidth: s.RowWidth, handle: s.Handle,
		glide: s.Glide, noTypeahead: s.NoTypeahead,
		key: s.Key != nil, label: s.Label != nil, name: s.Name != nil,
		header: s.Header != nil, reorder: s.Reorder != nil,
	}
	if s.Selection != nil {
		inputs.selectionVersion = s.Selection.version
	}
	return inputs
}

func (owner *identityOwner) listScope() *listScope {
	if owner.routes == nil {
		return nil
	}
	return owner.routes.lists
}

func (owner *identityOwner) listCount() int {
	if scope := owner.listScope(); scope != nil {
		return len(scope.owned)
	}
	return 0
}

func (owner *identityOwner) makeListScope() *listScope {
	if owner.routes == nil {
		owner.routes = &routeScope{}
	}
	if owner.routes.lists == nil {
		owner.routes.lists = &listScope{}
	}
	return owner.routes.lists
}

func (p *Page) keepList(state *ListState) {
	p.keepListLifetime(state)
	p.appendListRoutes([]*ListState{state})
}

func (p *Page) keepListLifetime(state *ListState) {
	in := &state.list
	life := in.lifetime
	if life == nil {
		life = &listLifetime{state: state}
		in.lifetime = life
	}
	owner := p.identityOwner()
	moved := life.owner != owner
	if moved {
		if life.owner != nil {
			invalidateIdentityOwner(life.owner)
			life.page.queueIdentityOwner(life.owner)
		}
		scope := owner.makeListScope()
		scope.owned = append(scope.owned, life)
		life.owner, life.page = owner, p
	}
	if moved || life.declared != p.epoch {
		owner.touched++
	}
	life.declared, life.painted = p.epoch, state.inputs()
}

func (p *Page) appendListRoutes(states []*ListState) {
	p.listStates = append(p.listStates, states...)
	for _, entry := range p.routeScopes() {
		scope := entry.makeListScope()
		scope.routes = append(scope.routes, states...)
	}
}

func (p *Page) keepMemoLists(entry *memoEntry) {
	if scope := entry.listScope(); scope != nil && len(scope.routes) != 0 {
		for _, state := range scope.routes {
			state.list.f = p.View.Frame
			if canvas := state.list.f.Surface; canvas != nil && state.Glide.Duration > 0 {
				for _, row := range state.list.declared {
					canvas.RetainPose(row.ID, 0)
				}
			}
		}
		p.appendListRoutes(scope.routes)
	}
}

func (p *Page) memoListsUnchanged(entry *memoEntry) bool {
	if scope := entry.listScope(); scope != nil {
		for _, state := range scope.routes {
			in := &state.list
			life := in.lifetime
			if life == nil || life.owner == nil || !life.owner.current(p.epoch) ||
				life.painted != state.inputs() || in.changed || in.submitted ||
				in.pending != listScrollNone || in.followFrame != 0 || in.drag.pressed || in.drag.active {
				return false
			}
			if state.Glide.Duration > 0 && in.f != nil && in.f.Surface != nil {
				for _, row := range in.declared {
					if in.f.Surface.PoseAnimating(row.ID, 0) {
						return false
					}
				}
			}
		}
	}
	return true
}

func (p *Page) memoRoutesUnchanged(entry *memoEntry) bool {
	if entry.routes == nil {
		return true // a scope that registered no route has none that changed
	}
	return p.memoScrollsUnchanged(entry) && p.memoListsUnchanged(entry) && p.memoFieldsUnchanged(entry) && p.memoNumericUnchanged(entry) && p.memoFileDropsUnchanged(entry) && p.memoDragsUnchanged(entry) && p.memoTreesUnchanged(entry) && p.memoTablesUnchanged(entry) && p.memoFormsUnchanged(entry) && p.memoFocusBindingsUnchanged(entry) && p.memoEffectsUnchanged(entry) && p.memoCombosUnchanged(entry) && p.memoTextSelectionsUnchanged(entry) && p.memoPickersUnchanged(entry) && p.memoSelectsUnchanged(entry)
}

func (p *Page) finishListOwner(owner *identityOwner) {
	scope := owner.listScope()
	if scope == nil {
		return
	}
	owned := scope.owned[:0]
	for _, life := range scope.owned {
		p.identityWork.lists++
		if life.owner != owner {
			continue
		}
		state := life.state
		// A reset model has a new lifetime at the same address. Retire the
		// old registration without clearing the replacement's live routing.
		if state.list.lifetime != life {
			life.owner, life.page = nil, nil
			continue
		}
		if owner.holds(p, life.declared) {
			owned = append(owned, life)
		} else {
			life.owner, life.page = nil, nil
			in := &state.list
			in.f, in.Scroll = nil, nil
			in.declared, in.View, in.laidOut = nil, Rect{}, false
			in.changed, in.submitted = false, false
			in.typeahead = MenuTypeahead{}
			in.pendingAt, in.pendingFrame, in.followFrame = 0, 0, 0
			in.drag.reset()
		}
	}
	clear(scope.owned[len(owned):])
	scope.owned = trimFlexCapacity(owned)
	if !owner.active {
		clear(scope.routes)
		scope.routes = nil
	}
	if len(scope.owned) == 0 && len(scope.routes) == 0 {
		owner.routes.lists = nil
	}
}
