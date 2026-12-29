package base

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
)

// The modifiers of a Shortcut. Primary is Command on macOS and Control elsewhere,
// the modifier of a platform's own shortcuts (Primary+S saves); Ctrl is Control on
// every platform (Ctrl+Tab).
const (
	Shift = gfx.ModifierShift
	Alt   = gfx.ModifierAlt
	Ctrl  = gfx.ModifierControl
)

// Primary is a variable because the browser build reads the page's platform at
// startup; native builds keep their target's value.
var Primary = keymap.Primary

// shortcutEntry is a Shortcut owned by a declaration scope: its chord, the identity its
// click is delivered to, and where the focus must be for it (an element's identity,
// or a container's scope; neither for a page-wide one).
type shortcutEntry struct {
	// The chord's fields, not a keymap.Chord: the Page's type would keep that
	// type's methods in every program, Shortcut or not.
	modifiers gfx.Modifiers
	char      byte
	key       gfx.Key
	button    gfx.PointerButton
	ID        gfx.ID
	focus     gfx.ID
	scope     gfx.Scope
	rows      gfx.Scope // a List's or a Tree's rows, which its box's Shortcut also covers
	// own is the identity of a container that names a place and has a hit of its
	// own, as a tab holding an icon and a close button does: the focus or a press
	// on the container itself is on the element, though its identity is not in
	// the place it names.
	own gfx.ID
	// action says an Action declared the shortcut; name is the Action's label.
	// Either is empty for a plain Shortcut.
	action bool
	name   string
}

// Shortcut reports whether this paint delivers the chord modifiers+key pressed
// anywhere in the page: a window's Save or Find, declared next to what it does.
// key is a character ("s", "/"), a key's name ("enter", "escape", "delete",
// "f2", "up") or a mouse button's ("mouse_middle", "mouse_back",
// "mouse_forward"; see keymap.Parse).
//
//	if ui.Shortcut(ui.Primary, "s") {
//		m.save()
//	}
//
// A Shortcut acts as a click does, in the paint that delivers it; a focus it
// requests (Canvas.RequestFocus, AutoFocus or a FocusBind field) takes effect in
// the repaint that follows. It is matched before the keys reach the control with
// the focus, except that a chord without Primary, Control or Alt is left to a text
// field, Combobox or terminal being typed in. While an overlay is open, a page-wide Shortcut does not act
// (the overlay has the keyboard); Box.Shortcut on an element in it does.
//
// A mouse button's Shortcut acts on the press of the button, anywhere in the page,
// before the press reaches the element under the pointer: a page-wide
// "mouse_back" goes back wherever the pointer is. While an overlay is open it
// does not act.
func Shortcut(modifiers gfx.Modifiers, key string) bool {
	c := current()

	return c.page.shortcut(modifiers, key, gfx.ID{}, 0, 0, gfx.ID{})
}

// Shortcut is ui.Shortcut for while the keyboard focus is on the element or in it: a
// list's Delete acts on the list being worked in, a panel's Primary+F searches it.
// Where Shortcuts of one chord nest, the innermost one with the focus acts. The
// element is a control, or a container of the page; the rows of a List or a Tree
// count as inside the box List or Tree returns, so its Shortcut acts while a row
// has the focus.
//
//	list := ui.Column().Children(rows)
//	if list.Shortcut(0, "delete") {
//		m.removeSelected()
//	}
//
// A mouse button's Shortcut on an element acts on a press of the button on the
// element or in it, where the keyboard focus is does not matter: a tab's
// "mouse_middle" closes the tab pressed. It wins over a page-wide one of the same
// chord, and the innermost of nested ones acts.
func (b Box) Shortcut(modifiers gfx.Modifiers, key string) bool {
	p := b.f.page
	if p == nil {
		panic("ui: Box.Shortcut needs a page: it is for an element a page declares")
	}
	if int(b.i) < len(p.Nodes) && p.Nodes[b.i].named {
		return p.shortcut(modifiers, key, gfx.ID{}, p.resolve(b.i), p.listRowScope(b.i), b.N().ID)
	}
	if id := b.N().ID; !id.IsZero() {
		return p.shortcut(modifiers, key, id, 0, 0, gfx.ID{})
	}
	panic("ui: Box.Shortcut is for a control or a container: the element must be able to hold the focus or have it inside")
}

func (p *Page) shortcut(modifiers gfx.Modifiers, key string, focus gfx.ID, scope, rows gfx.Scope, own gfx.ID) bool {
	c := current()

	chord, ok := keymap.Parse(modifiers, key)
	if !ok {
		panic("ui: Shortcut " + key + ": not a key keymap.Parse names, nor one character")
	}
	id := p.ControlID(pkShortcut)
	owner := p.shortcutOwner()
	registration := shortcutEntry{modifiers: chord.Modifiers, char: chord.Char, key: chord.Key, button: chord.Button, ID: id, focus: focus, scope: scope, rows: rows, own: own}
	owner.register(registration)
	if chord.Button != gfx.PointerButtonNone {
		if p.pointerShortcutRoute == nil {
			p.pointerShortcutRoute = (*Page).matchPointerShortcut
		}
	} else if p.shortcutRoute == nil {
		p.keyRoute, p.shortcutRoute = (*Page).RouteKey, (*Page).matchShortcut
	}
	return c.f.Surface != nil && c.f.Surface.Clicked(id)
}

// matchShortcut finds the Shortcut the key event presses where the focus is, and
// returns the result that delivers it.
func (p *Page) matchShortcut(event gfx.KeyEvent) (gfx.EventResult, bool) {
	if event.Release || p.shortcuts == nil || p.shortcuts.root.count == 0 {
		return gfx.EventResult{}, false
	}
	chord, ok := keymap.FromEvent(event)
	if !ok {
		return gfx.EventResult{}, false
	}
	if chord.Modifiers&(keymap.Primary|gfx.ModifierControl|gfx.ModifierAlt) == 0 && p.typing(event.Target) {
		return gfx.EventResult{}, false // the key types, or edits, in the field
	}
	return p.deliverShortcut(chord, event.Target)
}

// matchPointerShortcut finds the mouse button's Shortcut a press makes where it
// lands, and returns the result that delivers it.
func (p *Page) matchPointerShortcut(event gfx.PointerEvent) (gfx.EventResult, bool) {
	if event.Kind != gfx.PointerDown || p.shortcuts == nil || p.shortcuts.root.count == 0 {
		return gfx.EventResult{}, false
	}
	chord, ok := keymap.FromPointer(event)
	if !ok {
		return gfx.EventResult{}, false
	}
	return p.deliverShortcut(chord, event.Target)
}

// deliverShortcut finds the Shortcut of chord nearest target, the focus for a key
// and the element pressed for a mouse button, and returns the result that
// delivers it.
func (p *Page) deliverShortcut(chord keymap.Chord, target gfx.ID) (gfx.EventResult, bool) {
	// A page-wide Shortcut acts with the target in the page, or with none in a
	// window the page fills; not while an overlay has the keyboard.
	pageWide := !p.overlay && (p.owns(target) || target.IsZero() && p.window)
	best := p.findShortcut(&p.shortcuts.root, chord, target, pageWide, nil)
	if best == nil {
		return gfx.EventResult{}, false
	}
	return gfx.EventResult{Handled: true, Activate: best.ID}, true
}

func (p *Page) findShortcut(scope *shortcutScope, chord keymap.Chord, target gfx.ID, pageWide bool, best *shortcutEntry) *shortcutEntry {
	for at := scope.first; at != 0; at = p.shortcuts.nodes[at-1].next {
		node := &p.shortcuts.nodes[at-1]
		if node.child != nil {
			best = p.findShortcut(node.child, chord, target, pageWide, best)
			continue
		}
		entry := &node.entry
		if entry.modifiers != chord.Modifiers || entry.char != chord.Char || entry.key != chord.Key || entry.button != chord.Button {
			continue
		}
		switch {
		case !entry.focus.IsZero():
			if entry.focus != target {
				continue
			}
		case entry.scope != 0:
			if target.IsZero() || target != entry.own && !p.shortcutCovers(entry, target.Scope()) {
				continue
			}
		case !pageWide:
			continue
		}
		if best == nil || p.narrower(entry, best) {
			best = entry
		}
	}
	return best
}

// narrower reports whether a is nearer the focus than b, both matching it: an
// element's own beats a container's, an inner container's an outer's, and any a
// page-wide one. Of two as near, the one declared first stays.
func (p *Page) narrower(a, b *shortcutEntry) bool {
	switch {
	case !b.focus.IsZero():
		return false
	case !a.focus.IsZero():
		return true
	case b.scope == 0:
		return a.scope != 0 || a.rows != 0
	case a.scope == 0 && a.rows == 0:
		return false
	}
	if a.scope == b.scope && a.rows == b.rows {
		return false
	}
	return a.scope != b.scope && p.tree.Within(a.scope, b.scope) ||
		a.rows != 0 && a.rows != b.rows && p.tree.Within(a.rows, b.scope)
}

// shortcutCovers reports whether scope is inside the element the entry belongs
// to: the place the element names, or, for a List, the place its rows are named
// in. The rows are not inside the area's scope, since row identities outlive the
// area they are shown through, so they are covered by their own scope.
func (p *Page) shortcutCovers(entry *shortcutEntry, scope gfx.Scope) bool {
	return p.tree.Within(scope, entry.scope) ||
		entry.rows != 0 && p.tree.Within(scope, entry.rows)
}

// typing reports whether the control named id takes typing: a text field, a
// Combobox, or a Control, or a part of one, that is a text field or a terminal.
func (p *Page) typing(ID gfx.ID) bool {
	if ID.IsZero() {
		return false
	}
	for _, entry := range p.fields {
		if entry.ID == ID {
			return true
		}
	}
	for _, s := range p.combos {
		if s.ids.input == ID {
			return true
		}
	}
	if h := p.control(ID); h != nil {
		return typed(h.Role)
	}
	return p.controlOf(ID) != nil && p.partTypes(ID)
}

// typed reports whether what has the role takes typing as text.
func typed(role gfx.Role) bool { return role == gfx.RoleTextField || role == gfx.RoleTerminal }

// partTypes reports whether the part of a Control named ID takes typing. Only the last
// paint knows what a part is: a Control that is a group may declare a text field in it.
func (p *Page) partTypes(ID gfx.ID) bool {
	if p.View.Frame == nil || p.View.Frame.Surface == nil {
		return false
	}
	hits := p.View.Frame.Surface.Hits()
	for index := range hits {
		if hits[index].ID == ID && typed(hits[index].Role) {
			return true
		}
	}
	return false
}

// onShortcut is the Config's OnShortcut, where a window offers the chords of
// printable keys (Primary+S), and a printable key itself when nothing edits text:
// an open Menu's typeahead, then a Shortcut's, then base's. On a multi-select
// List, the host gets first chance at Primary+A before the List selects every row.
func (p *Page) onShortcut(event gfx.KeyEvent) gfx.EventResult {
	p.inputs++
	if isSelectAll(event) {
		if list := p.listForSelectAll(event); list != nil {
			if p.baseShortcut != nil {
				if result := p.baseShortcut(event); result != (gfx.EventResult{}) {
					return result
				}
			}
			list.selectAll(p.epoch + 1)
			return gfx.EventResult{Handled: true, Repaint: true}
		}
	}
	if p.menuRoute != nil && event.Modifiers&^gfx.ModifierShift == 0 {
		// A printable key, when nothing edits text: an open Menu's typeahead.
		if result, ok := p.menuRoute(p, event); ok {
			return result
		}
	}
	if p.typeRoute != nil {
		// A Tree's or a List's typeahead, and the List's Primary+A.
		if result, ok := p.typeRoute(p, event); ok {
			return result
		}
	}
	if h := p.controlOf(event.Target); h != nil && h.Key != nil && event.Modifiers&^gfx.ModifierShift == 0 &&
		event.Text != "" && !typed(h.Role) && !p.typing(event.Target) {
		// A printable key reaches a window as a shortcut when nothing edits text; a
		// control that takes keys has the one typed while it has the focus.
		if result := h.Key(event); result.Handled {
			return result
		}
	}
	if p.shortcutRoute != nil {
		if result, ok := p.shortcutRoute(p, event); ok {
			return result
		}
	}
	if p.baseShortcut != nil {
		return p.baseShortcut(event)
	}
	return gfx.EventResult{}
}
