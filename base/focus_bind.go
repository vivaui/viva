package base

import "github.com/vivaui/viva/gfx"

// FocusBind binds the keyboard focus of box to a comparable value in field.
// While *field equals value the box asks for the focus; when the user focuses
// the box, *field is set to value; when the user moves the focus away, the field
// follows the focus if it lands on another element bound to the same field.
//
// The field is the application's: set it to a value to move the focus there.
// The request is edge-triggered -- changing *field is what asks -- and waits
// while the element is not declared (a hidden page, a control not shown yet). A
// value set while handling a click or a shortcut takes effect in the repaint that
// follows it.
// An element that disappears and comes back asks again if the field still names
// it. Values must be unique among the elements bound to one field; the field
// belongs to one window at a time, so give each window its own. The element
// needs an identity: a control, or a container after Hit.
//
//	a := ui.FocusBind(ui.TextField(&m.query, "Search", ""), &m.focus, focusSearch)
//
// where focusSearch is a value of the application's own (such as
// const focusSearch = "search"); *field holds a value of that type.
//
// A Memo retains the bindings it declared. Use FocusedValue to read the
// focus that is committed, rather than the request.
func FocusBind[T comparable](Box Box, field *T, Value T) Box {
	n := Box.N()
	if field == nil {
		panic("ui: FocusBind needs a non-nil field")
	}
	if n.ID.IsZero() {
		panic("ui: FocusBind needs an element with an identity: a control, or a container given Hit before FocusBind")
	}
	p := Box.f.page
	if p == nil {
		panic("ui: FocusBind is for a page, not a frame of the application's")
	}
	if p.focusFields == nil {
		p.focusFields = map[any]any{}
	}
	state, ok := p.focusFields[field].(*focusBindings[T])
	if !ok {
		if p.focusFields[field] != nil {
			panic("ui: FocusBind: one field is bound with two value types")
		}
		state = &focusBindings[T]{field: field}
		p.focusFields[field] = state
		p.focusPeak = max(p.focusPeak, len(p.focusFields))
	}
	state.bind(p, focusBinding[T]{ID: n.ID, Value: Value})
	return Box
}

// FocusedValue returns the value bound to the element that has the keyboard
// focus, or the zero value of T if the focus is on no element bound to field.
// It is the committed focus, not a request waiting for a hidden element; call it
// after the elements of the field were declared in this paint.
func FocusedValue[T comparable](field *T) T {
	c := current()

	var zero T
	if c == nil || c.page == nil || field == nil {
		return zero
	}
	state, ok := c.page.focusFields[field].(*focusBindings[T])
	if !ok || state.epoch != c.page.epoch {
		return zero
	}
	canvas := c.f.Surface
	if canvas == nil {
		return zero
	}
	focused := canvas.Focused()
	for i := range state.bindings {
		if state.bindings[i].ID == focused {
			return state.bindings[i].Value
		}
	}
	return zero
}

// focusState is a field's bindings without the value type, so the page can
// settle them after a paint.
type focusState interface {
	settle(Surface *gfx.Canvas, Focused gfx.ID)
	keep(*Page, *focusOwnerLife)
	drop(*Page, *focusOwnerLife)
}

type focusBinding[T comparable] struct {
	ID    gfx.ID
	Value T
}

type focusBindings[T comparable] struct {
	field     *T
	Last      T
	set       bool
	pending   bool // the desired value is not declared yet
	missing   bool // the desired value's element was not declared since the page last painted
	actual    gfx.ID
	actualSet bool
	epoch     uint32
	bindings  []focusBinding[T]
	owners    map[*identityOwner]*focusOwner[T]
	validated map[T]gfx.ID
	changed   []*focusOwner[T]
	peak      int
}

type focusOwner[T comparable] struct {
	life               focusOwnerLife
	bindings, previous []focusBinding[T]
	checking           bool
}

func (s *focusBindings[T]) begin(p *Page) {
	if s.epoch == p.epoch {
		return
	}
	if s.epoch != 0 && s.epoch+1 != p.epoch {
		s.missing = true
	}
	s.epoch = p.epoch
	clear(s.bindings)
	s.bindings = s.bindings[:0]
	clear(s.validated)
	clear(s.changed)
	s.changed = s.changed[:0]
	p.focusPaint = append(p.focusPaint, s)
}

func (s *focusBindings[T]) append(binding focusBinding[T]) {
	if s.validated == nil {
		s.validated = make(map[T]gfx.ID)
	}
	if old, exists := s.validated[binding.Value]; exists && old != binding.ID {
		panic("ui: FocusBind values must be unique among one field's elements")
	}
	s.validated[binding.Value] = binding.ID
	s.peak = max(s.peak, len(s.validated))
	s.bindings = append(s.bindings, binding)
}

func (s *focusBindings[T]) bind(p *Page, binding focusBinding[T]) {
	s.begin(p)
	owner := p.identityOwner()
	if s.owners == nil {
		s.owners = make(map[*identityOwner]*focusOwner[T])
	}
	group := s.owners[owner]
	if group == nil {
		group = &focusOwner[T]{life: focusOwnerLife{owner: owner, state: s, at: binding.ID}}
		s.owners[owner] = group
		scope := owner.makeFocusBindingScope()
		scope.owned = append(scope.owned, &group.life)
	}
	if group.life.declared != p.epoch {
		group.checking = false
		if n := len(p.recording); n != 0 {
			memo := p.recording[n-1]
			group.checking = p.checkingMemos() && memo.checkedCopy
			group.life.at = memo.id
		}
		clear(group.previous)
		group.previous = group.previous[:0]
		if group.checking {
			group.previous = append(group.previous, group.bindings...)
		}
		clear(group.bindings)
		group.bindings = group.bindings[:0]
		group.life.declared = p.epoch
		owner.touched++
		s.changed = append(s.changed, group)
		p.recordFocusBindings([]*focusOwnerLife{&group.life})
	}
	group.bindings = append(group.bindings, binding)
	s.append(binding)
}

func (s *focusBindings[T]) keep(p *Page, life *focusOwnerLife) {
	group := s.owners[life.owner]
	if group == nil || &group.life != life {
		panic("ui: retained FocusBind lost its declaration owner")
	}
	s.begin(p)
	for _, binding := range group.bindings {
		s.append(binding)
	}
}

func (s *focusBindings[T]) drop(p *Page, life *focusOwnerLife) {
	group := s.owners[life.owner]
	if group == nil || &group.life != life {
		return
	}
	delete(s.owners, life.owner)
	if len(s.owners) == 0 {
		delete(p.focusFields, s.field)
	}
	life.owner, life.state = nil, nil
}

// settle moves the focus to the value the application asked for, or writes the
// focus the user moved to back into the field.
func (s *focusBindings[T]) settle(Surface *gfx.Canvas, Focused gfx.ID) {
	for _, group := range s.changed {
		if group.life.owner == nil || s.owners[group.life.owner] != group {
			continue
		}
		if group.checking {
			if len(group.previous) != len(group.bindings) {
				panic("ui: MemoCheck: FocusBind membership changed with the same value (" + Surface.Tree().Text(group.life.at) + ")")
			}
			for i := range group.previous {
				if group.previous[i] != group.bindings[i] {
					panic("ui: MemoCheck: FocusBind values changed with the same value (" + Surface.Tree().Text(group.life.at) + ")")
				}
			}
		}
		group.bindings = trimFlexCapacity(group.bindings)
		group.previous = trimFlexCapacity(group.previous)
	}
	clear(s.changed)
	s.changed = trimFlexCapacity(s.changed)[:0]
	s.bindings = trimFlexCapacity(s.bindings)
	if s.peak > 128 && len(s.validated) <= s.peak/4 {
		next := make(map[T]gfx.ID, len(s.validated))
		for value, id := range s.validated {
			next[value] = id
		}
		owners := make(map[*identityOwner]*focusOwner[T], len(s.owners))
		for owner, group := range s.owners {
			owners[owner] = group
		}
		s.owners = owners
		s.validated, s.peak = next, len(next)
	}
	desired := *s.field
	focusChanged := !s.actualSet || Focused != s.actual
	s.actual, s.actualSet = Focused, true

	var focusedValue T
	focusedBound := false
	for i := range s.bindings {
		if s.bindings[i].ID == Focused {
			focusedValue, focusedBound = s.bindings[i].Value, true
			break
		}
	}
	desiredID, desiredBound := s.validated[desired]

	if !s.set || desired != s.Last {
		s.Last, s.set = desired, true
		s.pending, s.missing = !desiredBound, false
		if desiredBound && Focused != desiredID {
			Surface.RequestFocus(desiredID)
		}
		return
	}
	if desiredBound && (s.pending || s.missing) {
		s.pending, s.missing = false, false
		if Focused != desiredID {
			Surface.RequestFocus(desiredID)
		}
		return
	}
	if !desiredBound {
		s.missing = true
	}
	if focusChanged && focusedBound && focusedValue != desired {
		*s.field = focusedValue
		s.Last, s.set = focusedValue, true
		s.pending, s.missing = false, false
	}
}

// settleFocus applies the focus bindings of the paint that just ended: a request
// the application made, or the focus the user moved back into its field.
func (p *Page) settleFocus() {
	canvas := p.ctx.f.Surface
	if canvas != nil {
		focused := canvas.Focused()
		for _, state := range p.focusPaint {
			state.settle(canvas, focused)
		}
	}
	p.trimFocusFields()
}
