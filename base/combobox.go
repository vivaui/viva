package base

import (
	"strconv"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/window"
)

// Combobox is a field over choices that filters them as the user types, *value the
// chosen one: the arrows move through what matches, Enter or a click chooses, and
// Escape, Tab, a press outside or the field being scrolled out of sight closes the list
// and drops what was typed. It is Select for a list too long to scroll through, typed
// into with the platform's text service and input methods. label names it, for assistive
// technology and as its placeholder until Placeholder says otherwise; nameOf names the
// choices, or is nil for strings.
//
//	ui.Combobox(&m.timezone, zones, Zone.String, "Time zone").Width(240)
//
// Clearable adds a button that clears the choice, Empty says what the list shows
// when nothing matches, and Creatable offers what was typed as a new choice, which
// Created reports for the application to add. Describe gives choices a detail, text to
// search by and a disabled state. InitiallyOpen and InitialQuery start the list open
// with a search, once; Invalid marks the field as one whose value is wrong.
//
// The list hangs off the field, over the clips around it, and follows it while any
// part of the field can be seen: a page that scrolls under it moves the list with
// its field, and takes the list away with it.
//
// A Memo retains the field's input routes and its list: the open list is
// declared on its own each paint, with the focus, dismissal and viewport
// bookkeeping it holds.
func Combobox[T comparable](Value *T, choices []T, nameOf func(T) string, Label string) Box {
	return combobox(Value, choices, nameOf, Label)
}

// ComboboxOption describes one choice of a Combobox, as Describe gives it: Label is its
// name; Detail is shown after it in a muted face (an address, an account) and, with Search
// (extra text that is never shown, such as a group or an alias), is matched by what the
// user types; Disabled keeps the choice in the list, dimmed and not chosen by a click or
// the keys, so a search can still explain why it cannot be had.
//
// Leading and Trailing reserve room before the label and at the end of the row for what
// their Paint draws (a flag, a status dot, a badge), and Content paints the row's text
// itself in place of the label and detail. They draw only: a press on them chooses the
// option, and the field shows the chosen option's label and detail.
type ComboboxOption struct {
	Label, Detail, Search      string
	Disabled                   bool
	Leading, Trailing, Content ComboboxPaint
}

// ComboboxPaint is room in an option's row and what paints it: see ComboboxOption.
type ComboboxPaint = SingleSelectPaint

func combobox[T comparable](Value *T, choices []T, nameOf func(T) string, Label string) Box {
	c := current()

	p := c.page
	if Value == nil {
		panic("ui: Combobox needs its value")
	}
	if Label == "" {
		panic("ui: Combobox needs a label: it is the field's name for assistive technology")
	}
	scope := p.BoundScope(pkCombobox, unsafe.Pointer(Value))
	state := stateIn[ComboState](p, scope, "combobox")
	if state.paint == nil {
		state.paint = state.draw // made once: a method value made in each paint allocates
		state.list.LabelsOnly, state.list.MatchCaseInsensitive = true, true
	}
	f := c.f
	labels, selected := options(p, Value, choices, nameOf)
	state.setOptions(labels)
	key := ""
	if selected >= 0 {
		key = state.keys[selected]
	}
	if state.ids.options == 0 {
		state.ids = newComboIDs(p.tree, scope)
	}
	ids := &state.ids
	// What the user did since the last paint: a choice (made here or by Enter in
	// Key) is written to *value; a value the program changed is shown.
	if canvas := f.Surface; canvas != nil {
		switch id, delivering := canvas.ClickTarget(); {
		case !delivering:
		case id == ids.trigger:
			state.list.Open = !state.list.Open
			canvas.RequestFocus(ids.input)
		case id == ids.input:
			state.list.Open = true
		case id == ids.dismiss:
			state.list.Dismiss()
		case id == ids.clear:
			state.list.Clear()
		default:
			if at, ok := canvas.ClickedIn(ids.options); ok {
				state.list.Choose(at)
			}
		}
	}
	changed := false
	state.created = ""
	switch chosen := state.list.Value(); {
	case chosen != state.synced: // the user chose
		var zero T
		switch i, isKey := ComboKey(chosen); {
		case chosen == "": // cleared
			changed = *Value != zero
			*Value, key = zero, ""
		case isKey && i < len(choices):
			changed = *Value != choices[i]
			*Value, key = choices[i], chosen
		case !isKey: // typed and created: the application takes it into its choices
			state.created = chosen
			state.list.ForgetCreated()
			state.list.SetValue(key)
			chosen = key
		}
		state.synced = chosen
	case key != chosen: // the program set *value
		state.list.SetValue(key)
		state.synced = key
	}
	if state.list.Open && !state.disabled {
		p.overlay = true
	}
	state.f, state.Label, state.placeholder = f, Label, Label
	// Clearable, Empty and Creatable say these again for this paint, after the clicks
	// were taken with what the last paint showed.
	state.clearable, state.empty, state.list.AllowCreate, state.createPrefix = false, "", false, ""
	state.Invalid = false
	state.layer = f.WidgetLayer() + 1
	// The field declares its own hits as it paints; the element only places it, as
	// wide as its container, a control tall.
	b := f.Slot().Height(f.Palette.Metrics.ControlHeight)
	b.N().ID = ids.input // what Tooltip, Shortcut and AutoFocus name
	state.Node, state.gen, state.placeNode, state.placeOffset = b.i, b.gen, b.i, Rect{}
	b.Draw(state.paint)
	if state.paintList == nil {
		state.paintList = state.drawList // made once, as the field's painter is
	}
	f.BindDone(b, changed)
	keepCombo(p, state, Value)
	if p.comboRoute == nil {
		p.keyRoute, p.comboRoute = (*Page).RouteKey, (*Page).ComboKey
		p.wheelRoute, p.textRoute = (*Page).OverlayWheel, (*Page).ComboText
	}
	return b
}

// comboState is what a Combobox keeps between paints: the list's state, the search
// editor's platform input, and its options keyed by their index.
type ComboState struct {
	route     *comboRoute
	list      SingleSelectState
	input     window.TextInput
	ids       comboIDs
	labels    []string
	descs     []ComboboxOption // what Describe last gave, to tell a change
	scratch   []ComboboxOption
	keys      []string // keys[i] is the Value of option i: its index
	opts      []SingleSelectOption
	synced    string // the chosen key as *value and the list last agreed on it
	created   string // what the user created in this paint, for Created
	paint     func(*DrawContext)
	paintList func(*DrawContext) // the open list, declared on its own

	// Where the list is placed from. The element that holds the field's place
	// in this paint is placeNode: the field itself when its caller declared it,
	// the element that kept the caller's place when it did not, where the field
	// lies from that element's origin being what the field was last painted at
	// (fieldOffset, taken from the part's own element).
	placeNode   int32
	placeOffset Rect
	fieldOffset Rect
	disabled    bool // the field was painted disabled

	f                         *Frame
	Node                      int32
	gen                       uint32
	Label, placeholder, empty string
	// Invalid paints the field as one whose value is wrong, with the destructive
	// border and fill; it is set for each paint by Box.Invalid.
	Invalid                  bool
	clearLabel, clearLabelOf string // "Clear <label>", made once per label
	createPrefix             string
	clearable                bool
	layer                    uint16
	initialOpenSet           bool // Box.InitiallyOpen has had its one say
	initialQuerySet          bool // Box.InitialQuery has had its one say
}

// fieldRect is where the field lies once the frame is laid out: its own element, or
// the element that kept its caller's place, at the offset the field had in it when the
// caller last painted. The list hangs off it, as long as any of it can be seen.
func (s *ComboState) fieldRect(f *Frame) Rect {
	bounds := f.Nodes[s.placeNode].Rect.Offset(s.placeOffset.X, s.placeOffset.Y)
	if s.placeOffset.Width > 0 && s.placeOffset.Height > 0 {
		// The caller was kept: the element is the part that kept its place, and
		// the offset is where the field lies in it, with the field's own size.
		bounds.Width, bounds.Height = s.placeOffset.Width, s.placeOffset.Height
	}
	return bounds
}

// comboKeyPrefix starts the Value of each option: a byte no one types, so an option
// is told from a value the user created by typing it.
const comboKeyPrefix = "\x00"

// comboKey reads an option's index from a Value; isKey is false for a value the
// user created.
func ComboKey(Value string) (index int, isKey bool) {
	if len(Value) < 2 || Value[0] != 0 {
		return 0, false
	}
	i, err := strconv.Atoi(Value[1:])
	return i, err == nil
}

// comboIDs are a Combobox's identities, in the scope its value names.
type comboIDs struct {
	input, trigger, dismiss, focus, Scroll, clear gfx.ID
	options                                       gfx.Scope
}

func newComboIDs(tree *gfx.Tree, scope gfx.Scope) comboIDs {
	return comboIDs{
		input: scope.At(0), trigger: scope.At(1), dismiss: scope.At(2), focus: scope.At(3), Scroll: scope.At(4),
		clear: scope.At(6), options: tree.Sub(scope, gfx.Index(5)),
	}
}

// combo is the Combobox the box declares, or nil.
func (b Box) ComboState() *ComboState {
	b.N()
	if p := b.f.page; p != nil {
		for _, s := range p.combos {
			if s.f == b.f && s.Node == b.i && s.gen == b.gen {
				return s
			}
		}
	}
	return nil
}

// Clearable gives a Combobox a button that clears its choice, setting the value to
// its type's zero value.
func (b Box) Clearable() Box {
	if s := b.ComboState(); s != nil {
		s.clearable = true
	}
	return b
}

// Empty is what a Combobox's list says when nothing matches what was typed.
func (b Box) Empty(Text string) Box {
	if s := b.ComboState(); s != nil {
		s.empty = Text
	}
	return b
}

// Invalid paints a control as one whose value is wrong. A Combobox's field takes the
// destructive border and fill, while its list, if open, still shows the choices. A
// Checkbox, Switch, Toggle or Select marked this way wears the theme's destructive
// border and ring, as components give it; the control is still focusable, still
// clicked and still writes its value. Invalid(false) makes a condition the
// declaration's own. Other elements ignore it.
//
//	ui.Checkbox(&m.terms, "Accept terms").Invalid(!m.terms)
func (b Box) Invalid(invalid bool) Box {
	if s := b.ComboState(); s != nil {
		s.Invalid = invalid
		return b
	}
	switch b.N().Kind {
	case kindCheckbox, kindSwitch, kindToggle, kindSelect:
		if invalid {
			b.N().Flags |= FlagInvalid
		} else {
			b.N().Flags &^= FlagInvalid
		}
	}
	return b
}

// InitiallyOpen opens a Combobox's list on the first declaration that gives it
// this option, or keeps it closed. It applies once: a choice, Escape or a press
// outside closes the list afterwards and it stays closed, so the call is the
// starting state, not a value the application keeps writing.
func (b Box) InitiallyOpen(open bool) Box {
	s := b.ComboState()
	if s == nil || s.initialOpenSet {
		return b
	}
	s.initialOpenSet = true
	if !open {
		return b
	}
	s.list.Open = true
	if s.f != nil && s.f.page != nil && !s.disabled {
		s.f.page.overlay = true
	}
	return b
}

// InitialQuery puts query in a Combobox's search field on the first declaration
// that gives it this option, as if the user had typed it, so the list is filtered
// before the first paint. It applies once: what the user types afterwards stays.
// It does not open the list; pair it with InitiallyOpen.
func (b Box) InitialQuery(query string) Box {
	s := b.ComboState()
	if s == nil || s.initialQuerySet {
		return b
	}
	s.initialQuerySet = true
	s.list.Query = text.Editor{}
	s.list.Query.Insert(query)
	return b
}

// Creatable lets the user choose what they typed when it is no choice yet, in a
// row reading prefix and the text ("Create " when empty); Created reports it.
func (b Box) Creatable(prefix string) Box {
	if s := b.ComboState(); s != nil {
		if prefix == "" {
			prefix = "Create "
		}
		s.list.AllowCreate, s.createPrefix = true, prefix
	}
	return b
}

// Created reports what the user typed and chose as a new choice in this paint. The
// value is not changed: add it to the choices and set the value to it.
//
//	field := ui.Combobox(&m.group, m.groups, nil, "Group").Creatable("")
//	if name, ok := field.Created(); ok {
//		m.groups = append(m.groups, name)
//		m.group = name
//	}
func (b Box) Created() (string, bool) {
	if s := b.ComboState(); s != nil && s.created != "" {
		return s.created, true
	}
	return "", false
}

// comboKey gives the keys of a Combobox's field to its list: the arrows, Enter,
// Escape, Tab and Backspace on an empty search.
func (p *Page) ComboKey(event gfx.KeyEvent) (gfx.EventResult, bool) {
	var esc gfx.ID
	if event.Key == gfx.KeyEscape && p.View.Frame != nil && p.View.Frame.Surface != nil {
		esc = p.View.Frame.Surface.EscapeTarget()
	}
	for _, s := range p.combos {
		if event.Target != s.ids.input {
			continue
		}
		if event.Key == gfx.KeyEscape && s.list.Open && !esc.IsZero() && esc != s.ids.dismiss {
			continue
		}
		if result := s.list.Key(event); result.Handled || result.Repaint {
			return result, true
		}
	}
	return gfx.EventResult{}, false
}

// comboText is the platform's editor of a Combobox's search, for TextInput.
func (p *Page) ComboText(ID gfx.ID) *window.TextInput {
	for _, s := range p.combos {
		if s.ids.input == ID {
			s.input.Editor = &s.list.Query
			return &s.input
		}
	}
	return nil
}

// comboAtWheel is the open Combobox list the wheel is over, without scrolling it.
func (p *Page) comboAtWheel(event gfx.ScrollEvent) *ComboState {
	trap := gfx.ID{}
	if p.View.Frame != nil && p.View.Frame.Surface != nil {
		trap = p.View.Frame.Surface.TrappedFocusScope()
	}
	for _, s := range p.combos {
		if !trap.IsZero() && trap != s.ids.focus {
			continue
		}
		if _, inside := event.Target.In(s.ids.options); inside && s.list.Open {
			return s
		}
	}
	return nil
}

// ComboWheel scrolls the open list of a Combobox the wheel is over.
func (p *Page) ComboWheel(event gfx.ScrollEvent) (gfx.EventResult, bool) {
	if s := p.comboAtWheel(event); s != nil {
		return gfx.EventResult{Handled: true, Repaint: s.list.Wheel(event)}, true
	}
	return gfx.EventResult{}, false
}

// overlayWheel scrolls the open Menu or Combobox list the wheel is over.
func (p *Page) OverlayWheel(event gfx.ScrollEvent) (gfx.EventResult, bool) {
	if len(p.menus) > 0 {
		if result, ok := p.MenuWheel(event); ok {
			return result, true
		}
	}
	if len(p.combos) > 0 {
		return p.ComboWheel(event)
	}
	return gfx.EventResult{}, false
}

// sameAs reports whether two descriptions give the same row. Painters are functions and
// cannot be compared, so a row that has one is taken as changed in every paint: its
// list is rebuilt, which costs the options' slice and nothing else.
func (o ComboboxOption) SameAs(p ComboboxOption) bool {
	if o.Leading.Paint != nil || o.Trailing.Paint != nil || o.Content.Paint != nil ||
		p.Leading.Paint != nil || p.Trailing.Paint != nil || p.Content.Paint != nil {
		return false
	}
	return o.Label == p.Label && o.Detail == p.Detail && o.Search == p.Search && o.Disabled == p.Disabled &&
		o.Leading.Width == p.Leading.Width && o.Trailing.Width == p.Trailing.Width && o.Content.Width == p.Content.Width
}

// setOptions gives the list the labels when they are not the ones it has.
func (s *ComboState) setOptions(labels []string) {
	same := len(labels) == len(s.labels)
	for i := 0; same && i < len(labels); i++ {
		same = labels[i] == s.labels[i]
	}
	if same {
		return
	}
	s.labels = append(s.labels[:0], labels...)
	for len(s.keys) < len(labels) {
		s.keys = append(s.keys, comboKeyPrefix+strconv.Itoa(len(s.keys)))
	}
	s.opts = s.opts[:0]
	for i, label := range labels {
		s.opts = append(s.opts, SingleSelectOption{Value: s.keys[i], Label: label})
	}
	s.list.SetOptions(s.opts)
}

// Describe gives a Combobox's choices more than a name: describe(i) is choice i's
// ComboboxOption, whose Label, when set, replaces the name nameOf gave. It is called for
// every choice in every paint, so keep it to reading fields. It goes by position, since a
// method cannot take the choice type.
//
//	ui.Combobox(&m.host, hosts, Host.String, "Host").Describe(func(i int) ui.ComboboxOption {
//		h := hosts[i]
//		return ui.ComboboxOption{Detail: h.Address, Search: h.Group, Disabled: !h.Online}
//	})
func (b Box) Describe(describe func(i int) ComboboxOption) Box {
	s := b.ComboState()
	if s == nil || describe == nil {
		return b
	}
	n := len(s.GetLabels())
	same := n == len(s.GetDescs())
	s.SetScratch(s.GetScratch()[:0])
	for i := 0; i < n; i++ {
		d := describe(i)
		if d.Label == "" {
			d.Label = s.GetLabels()[i]
		}
		s.SetScratch(append(s.GetScratch(), d))
		same = same && s.GetDescs()[i].SameAs(d)
	}
	if same {
		return b
	}
	s.SetDescs(append(s.GetDescs()[:0], s.GetScratch()...))
	s.SetOpts(s.GetOpts()[:0])
	for i, d := range s.GetDescs() {
		s.SetOpts(append(s.GetOpts(), SingleSelectOption{Value: s.GetKeys()[i], Label: d.Label, Detail: d.Detail, Search: d.Search, Disabled: d.Disabled, Leading: d.Leading, Trailing: d.Trailing, Content: d.Content}))
	}
	s.ListPtr().SetOptions(s.GetOpts())
	return b
}
