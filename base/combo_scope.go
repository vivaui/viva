package base

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
)

type comboScope struct {
	owned, routes []*comboRoute
}

type comboRoute struct {
	routeLife
	state    *ComboState
	binding  comboValue
	saved    *comboInputs
	open     bool   // its list was open in the paint before this one
	rendered uint32 // the paint that last declared its list
}

type comboValue interface {
	unchanged() bool
}

type comboBinding[T comparable] struct {
	value *T
	seen  T
}

func (binding *comboBinding[T]) unchanged() bool { return *binding.value == binding.seen }

type comboInputs struct {
	query, value, synced string
	selection, marked    text.Range
	active               int
	scroll               float32
	open, composing      bool
}

func (s *ComboState) inputs() comboInputs {
	marked, composing := s.list.Query.Composition()
	return comboInputs{
		query: s.list.Query.String(), value: s.list.Value(), synced: s.synced,
		selection: s.list.Query.Selection(), marked: marked, composing: composing,
		active: s.list.Active, scroll: s.list.Scroll.Offset, open: s.list.Open,
	}
}

func (owner *identityOwner) comboScope() *comboScope {
	if owner.routes == nil {
		return nil
	}
	return owner.routes.combos
}

func (owner *identityOwner) makeComboScope() *comboScope {
	if owner.routes == nil {
		owner.routes = &routeScope{}
	}
	if owner.routes.combos == nil {
		owner.routes.combos = &comboScope{}
	}
	return owner.routes.combos
}

func (owner *identityOwner) comboCount() int {
	if scope := owner.comboScope(); scope != nil {
		return len(scope.owned)
	}
	return 0
}

func keepCombo[T comparable](p *Page, state *ComboState, value *T) {
	r := state.route
	if r == nil || r.state != state {
		r = &comboRoute{state: state}
		state.route = r
	}
	moved, fresh := r.declare(p)
	if moved {
		scope := r.owner.makeComboScope()
		scope.owned = append(scope.owned, r)
	}
	binding, ok := r.binding.(*comboBinding[T])
	if !ok {
		if r.binding != nil {
			panic("ui: a retained Combobox was declared with another value type")
		}
		binding = &comboBinding[T]{}
		r.binding = binding
	}
	binding.value, binding.seen = value, *value
	if r.saved == nil {
		r.saved = new(comboInputs)
	}
	if moved || fresh {
		p.appendComboRoutes([]*comboRoute{r})
	}
}

// render declares the list of a Combobox. The list is declared on every paint,
// whether or not the caller is: it holds the focus, the Escape target and the
// viewport backdrop, and it follows the pointer and the keys as they are, none
// of which a caller that is kept runs.
func (r *comboRoute) render() {
	s := r.state
	f := s.f
	if f == nil {
		return
	}
	p := f.page
	if p != nil && r.rendered == p.epoch {
		return // already declared in this paint
	}
	s.list.Choices() // what the user typed since the last paint opens the list
	open := s.list.Open && !s.disabled
	s.list.OpenPainted = r.open
	r.open = open
	if !open {
		return
	}
	if p != nil {
		r.rendered = p.epoch
		p.overlay = true
	}
	// The popup is the frame's own size: it is where the list's painter is
	// called, and the list is placed from the field's rectangle as it paints.
	popup := f.Popup()
	popup.At(f.bounds.X, f.bounds.Y).Size(f.bounds.Width, f.bounds.Height)
	popup.Draw(s.paintList)
}

// holdsOpenComboList reports whether the part holds an open Combobox list.
func (p *Page) holdsOpenComboList(entry *memoEntry) bool {
	for _, r := range p.openCombos {
		if r.owner == &entry.identityOwner {
			return true
		}
	}
	return false
}

// containsOpenCombo reports whether a scope inside the part holds an open
// Combobox list. Such a part is declared: the scope that holds the list is
// visited, so that the list is placed from where the layout puts its field.
func (p *Page) containsOpenCombo(entry *memoEntry) bool {
	for _, r := range p.openCombos {
		for owner := r.owner; owner != nil && owner != &entry.identityOwner; owner = owner.parent {
			if owner.parent == &entry.identityOwner {
				return true
			}
		}
	}
	return false
}

// holdsOpenCombo reports whether id is one of the hits of an open Combobox list
// the part holds or contains. The part reads what a press on the list chose, so
// it is declared for one.
func (p *Page) holdsOpenCombo(entry *memoEntry, id gfx.ID) bool {
	for _, r := range p.openCombos {
		ids := &r.state.ids
		if id != ids.input && id != ids.trigger && id != ids.dismiss && id != ids.clear && id != ids.Scroll {
			if _, ok := id.In(ids.options); !ok {
				continue
			}
		}
		for owner := r.owner; owner != nil; owner = owner.parent {
			if owner == &entry.identityOwner {
				return true
			}
		}
	}
	return false
}

func (p *Page) appendComboRoutes(routes []*comboRoute) {
	for _, r := range routes {
		p.combos = append(p.combos, r.state)
	}
	for _, memo := range p.routeScopes() {
		scope := memo.makeComboScope()
		scope.routes = append(scope.routes, routes...)
	}
}

func (p *Page) keepMemoCombos(memo *memoEntry) {
	if scope := memo.comboScope(); scope != nil {
		// The field has no element of its own in this paint: the list is placed
		// from the element that keeps the part's place, and from where the field
		// lay in the part when it was last painted.
		f := p.ctx.f
		for _, r := range scope.routes {
			s := r.state
			s.f, s.placeNode, s.placeOffset = f, memo.keptNode, s.fieldOffset
			if s.list.Open && !s.disabled {
				p.overlay = true // its open list holds the pointer and keys, as when declared
			}
		}
		p.appendComboRoutes(scope.routes)
	}
}

// finishComboOptions declares the list of every Combobox of this paint, once
// the Box methods that follow their declaration have had their say, and takes
// what they were declared with. A Combobox whose caller was kept is one of
// them: its list is declared all the same.
func (p *Page) finishComboOptions() {
	p.openCombos = p.openCombos[:0]
	for _, state := range p.combos {
		if r := state.route; r != nil && r.saved != nil {
			r.render()
			*r.saved = state.inputs()
			if state.list.Open && !state.disabled {
				p.openCombos = append(p.openCombos, r)
			}
		}
	}
}

// combosOutOfSight dismisses the list of every Combobox of this paint whose field is
// scrolled out of sight, and reports whether any was. A list hangs off its field and
// follows it while any of it can be seen; with none of it in view the list would
// float over what is not its field and take keys for choices no one sees, so it
// closes as a press outside closes it. It runs once the frame is laid out, and the
// paint that showed the list is made again with it closed.
func (p *Page) combosOutOfSight() bool {
	f := p.ctx.f
	closed := false
	for _, s := range p.combos {
		if s.disabled || f.inSight(s.fieldRect(f), s.placeNode) {
			continue
		}
		// The list's painter closes a list whose field it painted out of sight;
		// Dismiss still drops what was typed, as for a press outside. A list the
		// painter closed this paint was declared open by its route (route.open),
		// and the paint is made again with it closed.
		wasOpen := s.list.Open || s.route != nil && s.route.open
		if !wasOpen && s.list.Query.String() == "" {
			continue
		}
		s.list.Dismiss()
		closed = true
	}
	return closed
}

func (p *Page) memoCombosUnchanged(memo *memoEntry) bool {
	if scope := memo.comboScope(); scope != nil {
		for _, r := range scope.routes {
			s := r.state
			if s.route != r || r.owner == nil || !r.owner.current(p.epoch) || r.saved == nil ||
				!r.binding.unchanged() || *r.saved != s.inputs() || s.created != "" ||
				s.list.Value() != s.synced || s.list.FocusInput {
				return false
			}
			// An open list is declared on its own. The paint after it closes is
			// the caller's: the field gives the focus back then.
			if r.open && !(s.list.Open && !s.disabled) {
				return false
			}
		}
	}
	return true
}

func (p *Page) finishComboOwner(owner *identityOwner) {
	scope := owner.comboScope()
	if scope == nil {
		return
	}
	owned := scope.owned[:0]
	for _, r := range scope.owned {
		p.identityWork.combos++
		if r.owner != owner {
			continue
		}
		if owner.holds(p, r.declared) && r.state.route == r {
			owned = append(owned, r)
		} else {
			if r.state.route == r {
				r.state.route = nil
				r.state.f, r.state.gen, r.state.input.Editor = nil, 0, nil
				r.state.list.Dismiss()
				r.state.list.FocusInput, r.state.list.OpenPainted = false, false
			}
			r.owner, r.page, r.binding, r.saved, r.open = nil, nil, nil, nil, false
		}
	}
	clear(scope.owned[len(owned):])
	scope.owned = trimFlexCapacity(owned)
	if !owner.active {
		clear(scope.routes)
		scope.routes = nil
	}
	if len(scope.owned)+len(scope.routes) == 0 {
		owner.routes.combos = nil
	}
}
