package base

import (
	"unsafe"

	"github.com/vivaui/viva/gfx"
)

// Toasts paints into the canvas instead of declaring elements, and reads the
// clock: it is declared on every paint, as an overlay's contents are, so that a
// caller which is not declared still shows its toasts and takes them down.
type toastRoute struct {
	routeLife
	toaster *Toaster
	scope   gfx.Scope
	paint   func(*Toaster, gfx.Scope)
}

type toastScope struct {
	owned []*toastRoute
}

func (owner *identityOwner) toastScope() *toastScope {
	if owner.routes == nil {
		return nil
	}
	return owner.routes.toasts
}

func (owner *identityOwner) makeToastScope() *toastScope {
	if owner.routes == nil {
		owner.routes = &routeScope{}
	}
	if owner.routes.toasts == nil {
		owner.routes.toasts = &toastScope{}
	}
	return owner.routes.toasts
}

func (owner *identityOwner) toastCount() int {
	if scope := owner.toastScope(); scope != nil {
		return len(scope.owned)
	}
	return 0
}

// Toasts declares the toasts of t, painted by paint. It is declared once in a
// page, last; inside a Memo it is declared on every paint, whether or not the
// Memo is.
func (p *Page) Toasts(t *Toaster, paint func(*Toaster, gfx.Scope)) {
	if t == nil {
		panic("ui: Toasts needs its Toaster")
	}
	p.rootKeepsState()
	if len(p.recording) == 0 {
		t.SetScope(p.BoundScope(PKToaster, unsafe.Pointer(t)))
		paint(t, t.scope)
		return
	}
	id := p.BoundScope(PKToaster, unsafe.Pointer(t))
	if p.toastRoutes == nil {
		p.toastRoutes = make(map[gfx.Scope]*toastRoute)
	}
	r := p.toastRoutes[id]
	if r == nil {
		r = &toastRoute{}
		p.toastRoutes[id] = r
		p.toastPeak = max(p.toastPeak, len(p.toastRoutes))
	}
	moved, fresh := r.declare(p)
	if moved {
		scope := r.owner.makeToastScope()
		scope.owned = append(scope.owned, r)
	}
	r.toaster, r.scope, r.paint = t, id, paint
	if moved || fresh {
		p.recordDeclarations([]declarationRoute{{overlay: r}})
	}
	r.render()
}

func (r *toastRoute) render() {
	r.toaster.SetScope(r.scope)
	r.paint(r.toaster, r.scope)
}

func (p *Page) finishToastOwner(owner *identityOwner) {
	scope := owner.toastScope()
	if scope == nil {
		return
	}
	owned := scope.owned[:0]
	for _, r := range scope.owned {
		p.identityWork.toasts++
		if r.owner != owner {
			continue
		}
		if owner.holds(p, r.declared) {
			owned = append(owned, r)
		} else {
			delete(p.toastRoutes, r.scope)
			r.owner, r.page, r.toaster, r.paint = nil, nil, nil, nil
		}
	}
	clear(scope.owned[len(owned):])
	scope.owned = trimFlexCapacity(owned)
	if len(scope.owned) == 0 {
		owner.routes.toasts = nil
	}
}

func (p *Page) trimToastRoutes() {
	if len(p.toastRoutes) == 0 {
		p.toastRoutes, p.toastPeak = nil, 0
		return
	}
	if p.toastPeak <= 128 || len(p.toastRoutes) > p.toastPeak/4 {
		return
	}
	next := make(map[gfx.Scope]*toastRoute, len(p.toastRoutes))
	for id, r := range p.toastRoutes {
		next[id] = r
	}
	p.toastRoutes, p.toastPeak = next, len(next)
}
