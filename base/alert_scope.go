package base

import (
	"unsafe"

	"github.com/vivaui/viva/gfx"
)

type alertScope struct {
	owned []*alertRoute
}

type alertRoute struct {
	routeLife
	open  *bool
	spec  AlertDialogSpec
	scope gfx.Scope
	set   bool
}

func (owner *identityOwner) alertScope() *alertScope {
	if owner.routes == nil {
		return nil
	}
	return owner.routes.alerts
}

func (owner *identityOwner) makeAlertScope() *alertScope {
	if owner.routes == nil {
		owner.routes = &routeScope{}
	}
	if owner.routes.alerts == nil {
		owner.routes.alerts = &alertScope{}
	}
	return owner.routes.alerts
}

func (owner *identityOwner) alertCount() int {
	if scope := owner.alertScope(); scope != nil {
		return len(scope.owned)
	}
	return 0
}

func (p *Page) declareAlert(open *bool, spec AlertDialogSpec) bool {
	if open == nil {
		panic("ui: AlertDialog needs its open state")
	}
	p.rootKeepsState()
	if len(p.recording) == 0 {
		return p.alertBox(open, spec, 0)
	}
	id := p.BoundScope(pkAlertDialog, unsafe.Pointer(open))
	if p.alertRoutes == nil {
		p.alertRoutes = make(map[gfx.Scope]*alertRoute)
	}
	r := p.alertRoutes[id]
	if r == nil {
		r = &alertRoute{open: open}
		p.alertRoutes[id] = r
		p.alertPeak = max(p.alertPeak, len(p.alertRoutes))
	}
	moved, fresh := r.declare(p)
	if moved {
		scope := r.owner.makeAlertScope()
		scope.owned = append(scope.owned, r)
	}
	parent := p.recording[len(p.recording)-1]
	if p.checkingMemos() && parent.checkedCopy && (parent.routes == nil || p.memoRoutesUnchanged(parent)) &&
		r.set && (r.spec != spec || r.open != open) {
		panic("ui: MemoCheck: AlertDialog inputs changed with the same parent value (" + p.tree.Text(parent.id) + ")")
	}
	r.spec, r.set, r.open, r.scope = spec, true, open, id
	if moved || fresh {
		p.recordDeclarations([]declarationRoute{{overlay: r}})
	}
	return r.render()
}

func (r *alertRoute) render() bool {
	return r.page.alertBox(r.open, r.spec, r.scope)
}

func (p *Page) finishAlertOwner(owner *identityOwner) {
	scope := owner.alertScope()
	if scope == nil {
		return
	}
	owned := scope.owned[:0]
	for _, r := range scope.owned {
		p.identityWork.alerts++
		if r.owner != owner {
			continue
		}
		if owner.holds(p, r.declared) {
			owned = append(owned, r)
		} else {
			delete(p.alertRoutes, r.scope)
			r.owner, r.page = nil, nil
		}
	}
	clear(scope.owned[len(owned):])
	scope.owned = trimFlexCapacity(owned)
	if len(scope.owned) == 0 {
		owner.routes.alerts = nil
	}
}

func (p *Page) trimAlertRoutes() {
	if len(p.alertRoutes) == 0 {
		p.alertRoutes, p.alertPeak = nil, 0
		return
	}
	if p.alertPeak <= 128 || len(p.alertRoutes) > p.alertPeak/4 {
		return
	}
	next := make(map[gfx.Scope]*alertRoute, len(p.alertRoutes))
	for id, r := range p.alertRoutes {
		next[id] = r
	}
	p.alertRoutes, p.alertPeak = next, len(next)
}
