package base

import (
	"unsafe"

	"github.com/vivaui/viva/gfx"
)

type modalScope struct {
	owned []*modalRoute
}

// Overlay contents have their own declaration root. Its identity parent is the
// caller, but its layout, painting and routing are outside the caller's span.
type modalRoute struct {
	routeLife
	overlayContents
	scope gfx.Scope
	open  *bool
	title string
	spec  ModalSpec
}

func (owner *identityOwner) modalScope() *modalScope {
	if owner.routes == nil {
		return nil
	}
	return owner.routes.modals
}

func (owner *identityOwner) makeModalScope() *modalScope {
	if owner.routes == nil {
		owner.routes = &routeScope{}
	}
	if owner.routes.modals == nil {
		owner.routes.modals = &modalScope{}
	}
	return owner.routes.modals
}

func (owner *identityOwner) modalCount() int {
	if scope := owner.modalScope(); scope != nil {
		return len(scope.owned)
	}
	return 0
}

func (p *Page) declareModal(open *bool, title string, spec ModalSpec, body, footer func()) bool {
	c := current()

	if open == nil {
		panic("ui: Modal needs its open state")
	}
	p.rootKeepsState()
	if len(p.recording) == 0 {
		if !*open {
			return false
		}
		scope := p.BoundScope(pkModal, unsafe.Pointer(open))
		dialog := p.modalBox(scope, title, spec, body, footer)
		if spec.InitialFocus.IsZero() {
			c.f.focusFirstControl(dialog)
		}
		if dialog.Dismissed() {
			*open = false
			return true
		}
		return false
	}
	id := p.BoundScope(pkModal, unsafe.Pointer(open))
	if p.modalRoutes == nil {
		p.modalRoutes = make(map[gfx.Scope]*modalRoute)
	}
	r := p.modalRoutes[id]
	if r == nil {
		r = &modalRoute{open: open}
		r.overlayContents.init()
		p.modalRoutes[id] = r
		p.modalPeak = max(p.modalPeak, len(p.modalRoutes))
	}
	moved, fresh := r.declare(p)
	if moved {
		scope := r.owner.makeModalScope()
		scope.owned = append(scope.owned, r)
	}
	parent := p.recording[len(p.recording)-1]
	checkOnly := p.checkingMemos() && parent.checkedCopy && (parent.routes == nil || p.memoRoutesUnchanged(parent))
	if checkOnly && r.revision != 0 && (r.title != title || r.spec != spec || r.open != open) {
		panic("ui: MemoCheck: Modal inputs changed with the same parent value (" + p.tree.Text(parent.id) + ")")
	}
	r.title, r.spec, r.open = title, spec, open
	r.scope = id
	if !checkOnly {
		r.revision++
	}
	if moved || fresh {
		p.recordDeclarations([]declarationRoute{{overlay: r}})
	}
	return r.render(body, footer)
}

func (p *Page) modalBox(scope gfx.Scope, title string, spec ModalSpec, body, footer func()) Box {
	c := current()

	if title == "" {
		panic("ui: Modal needs a title: it is the dialog's name for assistive technology")
	}
	p.overlay = true
	dialog := c.f.Dialog(DialogSpec{
		Title: title, Description: spec.Description, Width: spec.Width, Height: spec.Height, NoClose: spec.NoClose,
		Scope: scope.At(0), DismissID: scope.At(1), CloseID: scope.At(2), InitialFocusID: spec.InitialFocus,
	})
	d := &WidgetsOf(c.f).dialogs[dialog.N().Aux]
	p.SetScope(d.body, scope)
	p.SetScope(d.footer, scope)
	if body != nil {
		dialog.Body(body)
	}
	if footer != nil {
		dialog.Footer(footer)
	}
	return dialog
}

// render declares the modal as it is now, body and footer being the caller's
// content. A kept caller has none to give: it is kept only while the modal is
// closed (keptWithoutCaller).
func (r *modalRoute) render(body, footer func()) bool {
	c := current()

	p := r.page
	if !*r.open {
		r.stop()
		return false
	}
	if r.title == "" {
		panic("ui: Modal needs a title: it is the dialog's name for assistive technology")
	}
	previous := r.begin(p, r.owner)
	defer r.restore(previous)
	var bodyPart, footerPart func()
	if body != nil {
		bodyPart = func() { r.declareBody(body) }
	}
	if footer != nil {
		footerPart = func() { r.declareFooter(footer) }
	}
	r.bodyFirst, r.footerFirst = gfx.ID{}, gfx.ID{}
	dialog := p.modalBox(r.scope, r.title, r.spec, bodyPart, footerPart)
	d := &WidgetsOf(c.f).dialogs[dialog.N().Aux]
	if r.spec.InitialFocus.IsZero() {
		first := r.firstFocus()
		if first.IsZero() {
			first = d.spec.CloseID
		}
		d.spec.InitialFocusID = first
	}
	r.finish()
	if dialog.Dismissed() {
		*r.open = false
		return true
	}
	return false
}

func (p *Page) finishModalOwner(owner *identityOwner) {
	scope := owner.modalScope()
	if scope == nil {
		return
	}
	owned := scope.owned[:0]
	for _, r := range scope.owned {
		p.identityWork.modals++
		if r.owner != owner {
			continue
		}
		if owner.holds(p, r.declared) {
			owned = append(owned, r)
		} else {
			r.stop()
			delete(p.modalRoutes, r.scope)
			r.owner, r.page, r.recording = nil, nil, nil
			r.host = nil
		}
	}
	clear(scope.owned[len(owned):])
	scope.owned = trimFlexCapacity(owned)
	if len(scope.owned) == 0 {
		owner.routes.modals = nil
	}
}

func (p *Page) trimModalRoutes() {
	if len(p.modalRoutes) == 0 {
		p.modalRoutes, p.modalPeak = nil, 0
		return
	}
	if p.modalPeak <= 128 || len(p.modalRoutes) > p.modalPeak/4 {
		return
	}
	next := make(map[gfx.Scope]*modalRoute, len(p.modalRoutes))
	for id, r := range p.modalRoutes {
		next[id] = r
	}
	p.modalRoutes, p.modalPeak = next, len(next)
}
