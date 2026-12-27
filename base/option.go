package base

import "github.com/vivaui/viva/gfx"

// Option is a setting a control takes after its fixed arguments, written at the
// call. It is a small value, not a function, so passing one costs no allocation.
type Option struct {
	id        gfx.ID
	maxRunes  int
	count     bool
	scrollbar bool // ShowScrollbar on a TextArea
	plain     bool // WithoutEditMenu
	selectAll bool // SelectAllOnFocus
	groups    []SelectGroup
}

// WithID names the control with an identity the application already holds, so the
// page's input routing, an initial focus or a test can address it. A control given
// no WithID takes the name its bound value or its place gives it.
//
//	ui.TextField(&m.query, "Search", "", ui.WithID(m.searchID))
func WithID(id gfx.ID) Option { return Option{id: id} }

// SelectGroups puts a heading row in a Select's list before the first option of each
// group, for options that belong in sets ("Recent", "All hosts"). The choices must be in
// group order; a group whose From is past the last option is left out. A heading is not an
// option: it takes no focus, no click and no type-ahead, and the indexes DisabledOptions,
// Icons and Part use stay the choices' own. The slice is the caller's, read until the
// paint ends; keep it in the model.
//
//	ui.Select(&m.host, hosts, hostName, ui.SelectGroups(m.groups))
func SelectGroups(groups []SelectGroup) Option { return Option{groups: groups} }

// groupsOf is the groups opts give a Select.
func groupsOf(opts []Option) []SelectGroup {
	for _, o := range opts {
		if len(o.groups) > 0 {
			return o.groups
		}
	}
	return nil
}

// MaxLength caps a TextField or TextArea at n runes: what is typed, pasted or
// composed beyond it is cut off the end, and text already longer is left alone,
// as text.Editor.Restrict does. Zero or less is no cap.
//
//	ui.TextField(&m.name, "Name", "", ui.MaxLength(32))
func MaxLength(n int) Option { return Option{maxRunes: n} }

// SelectAllOnFocus selects the whole value of a TextField when the keyboard
// enters it: the press that puts the keyboard in it, a Tab, or an initial focus.
// The value is ready to be typed or pasted over, and a press in the field after
// that places the caret as it always does. Drag, Shift-click, double click and
// input-method composition stay the field's own. The option is off by default
// and a field declared without it keeps the ordinary caret placement; a TextArea
// ignores it. Every entry of the keyboard selects the value again: a Tab away
// and back, or a field declared again after a dialog has closed.
//
//	ui.TextField(&m.path, "Path", "", ui.SelectAllOnFocus())
func SelectAllOnFocus() Option { return Option{selectAll: true} }

// ShowCount shows how many runes a TextField or TextArea holds, and of how many
// when MaxLength caps it ("12/32"): at the end of a TextField, in the place of an
// Action, and at the end of a row of its own under a TextArea's text.
//
//	ui.TextField(&m.title, "Title", "", ui.MaxLength(80), ui.ShowCount())
func ShowCount() Option { return Option{count: true} }

// ShowScrollbar gives a TextArea a draggable vertical scrollbar when its
// wrapped rows overflow. Dragging, the wheel and the caret share one offset.
func ShowScrollbar() Option { return Option{scrollbar: true} }

// selectAllOf reports whether opts ask a text field to select its whole value
// when the keyboard enters it.
func selectAllOf(opts []Option) bool {
	for _, o := range opts {
		if o.selectAll {
			return true
		}
	}
	return false
}

// limitsOf is the cap and the count opts ask a text control for.
func limitsOf(opts []Option) (maxRunes int, count bool) {
	for _, o := range opts {
		if o.maxRunes != 0 {
			maxRunes = o.maxRunes
		}
		count = count || o.count
	}
	return max(maxRunes, 0), count
}

// namedBy is the identity opts give a control, zero when they give none. A control
// has one name, so a second WithID is a mistake in the call.
func namedBy(control string, opts []Option) gfx.ID {
	var id gfx.ID
	for _, o := range opts {
		if o.id.IsZero() {
			continue
		}
		if !id.IsZero() {
			panic("ui: " + control + " takes one WithID")
		}
		id = o.id
	}
	return id
}

// namedFieldOf is fieldOf for a field that may carry the application's name. A
// named field keeps its editor under the name its value is given, as fieldOf keeps
// it; only the element takes the application's identity. A *Field is the editor
// itself, so naming it declares nothing for it in the page.
func namedFieldOf[T TextValue](p *Page, Kind uint8, Value T, named gfx.ID) (*Field, gfx.ID) {
	if named.IsZero() {
		return fieldOf(p, Kind, Value)
	}
	if v, ok := any(Value).(*Field); ok {
		return v, named
	}
	field, _ := fieldOf(p, Kind, Value)
	return field, named
}
