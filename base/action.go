package base

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
)

// Action is one thing an application can do, defined once and offered wherever
// it belongs: a button, a menu item, a shortcut. The three read the same value,
// so they show the same label and icon, answer or not together, and do the same
// thing.
//
//	type model struct {
//		canSave ui.Var[bool]
//		save    ui.Action
//	}
//
//	m.save = ui.Action{
//		Label:   "Save",
//		Key:     ui.ActionKey{Modifiers: ui.Primary, Key: "s"},
//		Enabled: &m.canSave,
//		Run:     m.save,
//	}
//
//	ui.ActionButton(m.save)
//	menu.Action(m.save)
//	ui.Actions(m.save, m.open)
//
// Enabled is a tracked value: the scopes that offer the action read it, so a
// change of it declares them again, and a disabled action answers no button, no
// menu item and no shortcut. Two page-wide shortcuts of one chord, one of them
// an Action's, are a mistake: the page's declaration panics once both are in
// force, since the later one would never run.
type Action struct {
	// Label names the action on its button and its menu item.
	Label string
	// Icon shows before the label; the zero Icon shows none.
	Icon gfx.Icon
	// Enabled says whether the action can run now. Nil is always enabled.
	Enabled *Var[bool]
	// Key is the shortcut that runs it, as Shortcut takes it. An empty Key is
	// no shortcut.
	Key ActionKey
	// Run does the action, on the window thread. It is kept in the model, as a
	// method value made once, not made in each paint.
	Run func()
}

// ActionKey is an action's shortcut: modifiers and a key as Shortcut takes them.
type ActionKey struct {
	Modifiers gfx.Modifiers
	Key       string
}

func (a Action) enabled() bool { return a.Enabled == nil || a.Enabled.Get() }

func (a Action) hasIcon() bool {
	return a.Icon.ViewBox > 0 && (len(a.Icon.Commands) > 0 || len(a.Icon.Layers) > 0)
}

// ActionButton adds a button that runs a: it shows the action's label and
// icon, and is disabled while the action is.
func ActionButton(a Action) Box {
	b := Button(a.Label)
	if a.hasIcon() {
		b = b.Icon(a.Icon)
	}
	if !a.enabled() {
		b = b.Disabled(true)
	}
	if b.Clicked() && a.Run != nil {
		a.Run()
	}
	return b
}

// Action adds an item that runs a: it shows the action's label, icon and
// shortcut, and is disabled while the action is.
func (m *MenuItems) Action(a Action) {
	item := m.Item(a.Label).Disabled(!a.enabled())
	if a.hasIcon() {
		item = item.Icon(a.Icon)
	}
	if a.Key.Key != "" {
		item = item.Keys(a.Key.Modifiers, a.Key.Key)
	}
	if item.Clicked() && a.Run != nil {
		a.Run()
	}
}

// Shortcut declares the action's shortcut for the page and reports whether
// this paint delivers it. It does nothing for an action without a key, or one
// that is disabled: the key goes on to whatever has the focus.
func (a Action) Shortcut() bool {
	c := current()

	if a.Key.Key == "" || !a.enabled() {
		return false
	}
	p := c.page
	chord, ok := keymap.Parse(a.Key.Modifiers, a.Key.Key)
	if !ok {
		panic("ui: Action " + a.Label + ": Shortcut " + a.Key.Key + ": not a key keymap.Parse names, nor one character")
	}
	id := p.ControlID(pkShortcut)
	owner := p.shortcutOwner()
	registration := shortcutEntry{
		modifiers: chord.Modifiers, char: chord.Char, key: chord.Key, button: chord.Button,
		ID: id, name: a.Label, action: true,
	}
	owner.register(registration)
	if chord.Button != gfx.PointerButtonNone {
		if p.pointerShortcutRoute == nil {
			p.pointerShortcutRoute = (*Page).matchPointerShortcut
		}
	} else if p.shortcutRoute == nil {
		p.keyRoute, p.shortcutRoute = (*Page).RouteKey, (*Page).matchShortcut
	}
	if c.f.Surface == nil || !c.f.Surface.Clicked(id) {
		return false
	}
	if a.Run != nil {
		a.Run()
	}
	return true
}

// Actions declares the shortcuts of several actions for the page, the shortcut
// table of an application, and reports whether one of them ran.
func Actions(actions ...Action) bool {
	ran := false
	for i := range actions {
		if actions[i].Shortcut() {
			ran = true
		}
	}
	return ran
}

// checkShortcutConflicts reports, once a paint has declared all it will, a
// page-wide shortcut that another page-wide registration in force already
// takes: the page's shortcuts are walked outermost first, and the first one
// keeps the chord, so the later one would never run. An Action registers a
// page-wide shortcut, and another page-wide registration is the only kind that
// can make it dead for good: an element's or a container's Shortcut of the same
// chord acts instead only while the focus is in it, as it does for a plain
// Shortcut. Two plain Shortcuts are not reported, as they never were. While an
// overlay is open no page-wide shortcut fires, so none is reported then.
//
// It runs where what is in force is known: a scope that was not declared again
// holds all it held, and one that was holds what it declared. A declaration
// cannot tell which of the scopes it has not reached will be kept.
func (p *Page) checkShortcutConflicts() {
	r := p.shortcuts
	if r == nil || !r.hasActions || p.overlay {
		return
	}
	wide := r.pageWide[:0]
	var walk func(scope *shortcutScope)
	walk = func(scope *shortcutScope) {
		for at := scope.first; at != 0; at = r.nodes[at-1].next {
			node := &r.nodes[at-1]
			if node.child != nil {
				walk(node.child)
				continue
			}
			entry := &node.entry
			if !entry.focus.IsZero() || entry.scope != 0 || entry.rows != 0 {
				continue
			}
			for i := range wide {
				if first := &wide[i]; first.modifiers == entry.modifiers && first.char == entry.char && first.key == entry.key && first.button == entry.button &&
					(entry.action || first.action) {
					panic(shortcutConflict(*entry, first, "page-wide, and the first in the page's order keeps it"))
				}
			}
			wide = append(wide, *entry)
		}
	}
	walk(&r.root)
	r.pageWide = wide
}

// shortcutConflict says which two declarations take one shortcut, and where.
func shortcutConflict(next shortcutEntry, entry *shortcutEntry, where string) string {
	other := "a Shortcut"
	if entry.action {
		other = "Action " + entry.name
		if entry.name == "" {
			other = "an Action"
		}
	}
	self := "a Shortcut"
	if next.action {
		self = "Action " + next.name
		if next.name == "" {
			self = "an Action"
		}
	}
	return "ui: " + self + " and " + other + " take the same shortcut " + where + "; give one of them another key"
}
