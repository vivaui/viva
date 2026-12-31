package base

import (
	"fmt"
	"unsafe"

	"github.com/vivaui/viva/gfx"
)

// Containers. Each has a name in its parent, so what is declared inside it is
// named within it.

func Row() Box {
	c := current()
	return c.page.container(c.f.Row())
}
func Column() Box {
	c := current()
	return c.page.container(c.f.Column())
}
func Stack() Box {
	c := current()
	return c.page.container(c.f.Stack())
}

// Scroll is a scroll area whose offset is kept by the area's own name.
func Scroll() Box {
	c := current()

	p := c.page
	at, _ := p.Name(pkContainer)
	b := c.f.ScrollArea(p.ID(at))
	p.SetNode(b.i, at)
	return b
}

// ScrollAt is Scroll with the area's offset set when it is declared. The offset
// is clamped to the content at layout: read the settled value back from
// box.ScrollState().Offset in the same paint, after Draw, rather than keeping
// the ScrollState between paints.
// The application's Config.OnScroll owns wheel input for this area; the page
// must not change a position that the next declaration will overwrite.
func ScrollAt(offset float32) Box {
	b := Scroll()
	offset = max(offset, 0)
	b.ScrollState().ScrollTo(offset)
	b.f.Extra(b.i).scrollManual = true
	return b
}

// Leaves without identity.

func Text(Value string) Box {
	c := current()
	return c.f.Text(Value)
}

// Textf allocates its string in every paint.
func Textf(format string, args ...any) Box {
	c := current()
	return c.f.Text(fmt.Sprintf(format, args...))
}
func Spacer() Box {
	c := current()
	return c.f.Spacer()
}

// Divider draws a one-pixel separator line.
func Divider() Box {
	c := current()
	return c.f.Divider()
}
func Progress(fraction float32) Box {
	c := current()

	return c.f.Progress(c.page.ControlID(pkProgress), fraction)
}
func Spinner() Box {
	c := current()
	return c.f.Spinner()
}
func Icon(icon gfx.Icon) Box {
	c := current()
	return c.f.Icon(icon)
}
func Image(bitmap gfx.Bitmap) Box {
	c := current()
	return c.f.Image(bitmap)
}

// Paragraph is text that wraps to the width it gets, at most maxLines lines:
// zero or less takes as many lines as the width needs, as Box.MaxLines.
func Paragraph(Value string, MaxLines int) Box {
	c := current()
	return c.f.Paragraph(Value, MaxLines)
}

// Wrap is text that wraps to the width it gets, with no line limit: Paragraph
// without a maximum.
func Wrap(Value string) Box {
	c := current()
	return c.f.Wrap(Value)
}

// Slot reserves room for something painted by hand (Draw) or a native view
// (NativeView): Rect says where, once the page is laid out.
func Slot() Box {
	c := current()
	return c.f.Slot()
}

// Grid lays its children in equal cells at least minCell wide.
func Grid(minCell float32) Box {
	c := current()
	return c.page.container(c.f.Grid(minCell))
}

// Flow lays its children out left to right and wraps onto a new line when the next
// does not fit, as a Row that wraps; LineGap sets the space between lines.
func Flow() Box {
	c := current()
	return c.page.container(c.f.Flow())
}

// CustomLayout declares a container whose in-flow children layout measures and
// places: a masonry, a dock, a flow of cards, a layout of the application's own.
// The layout runs in four phases (see Layout); the page keeps identity, focus, hits,
// clipping and absolute children. The layout owns the children's sizes and positions,
// so Width, Height, Fill, Grow, Shrink and Margin on them are not applied here. Wrap
// it in Scroll, List or Tree for scrolling and virtualization. Inside a Memo,
// cover the layout's application data with the Memo value, like its children.
//
//	ui.CustomLayout(&m.masonry).FillWidth().Children(func() {
//		for _, card := range m.cards {
//			ui.Column().Height(card.height).Children(card.body)
//		}
//	})
func CustomLayout(layout Layout) Box {
	c := current()

	p := c.page
	if layout == nil {
		panic("ui: CustomLayout needs a Layout")
	}
	return p.container(c.f.customLayout(layout))
}

// Controls.

// Button adds a button; Clicked reports a click on it.
func Button(Label string) Box {
	c := current()

	id := c.page.ControlID(pkButton)
	b := c.f.Button(id, Label)
	c.page.Guard(b, id, Label)
	return b
}

// Checkbox adds a checkbox showing *value, flipped by a click, with label beside it.
// The click writes *value when Clicked or Changed is first read on the box, or else
// when the paint ends; reading *value earlier in that paint sees the previous value,
// and a Disabled declared after the box still holds. Invalid(true) gives it the
// destructive validation look.
func Checkbox(Value *bool, Label string) Box {
	c := current()

	b := c.f.Checkbox(c.page.boundID(pkCheckbox, unsafe.Pointer(Value)), *Value)
	if Label != "" {
		b.Caption(Label)
	}
	c.f.bindBool(b, Value)
	return b
}

// Switch is Checkbox's two-state switch. Like Checkbox, it writes *value when Clicked
// or Changed is first read on it, or else when the paint ends; reading *value earlier
// in that paint sees the previous value.
func Switch(Value *bool, Label string) Box {
	c := current()

	b := c.f.Switch(c.page.boundID(pkSwitch, unsafe.Pointer(Value)), *Value)
	if Label != "" {
		b.Caption(Label)
	}
	c.f.bindBool(b, Value)
	return b
}

// optionLabel is the label of an option: label's, or the option itself when
// label is nil and the options are strings.
func optionLabel[T comparable](option T, Label func(T) string) string {
	if Label != nil {
		return Label(option)
	}
	if text, ok := any(option).(string); ok {
		return text
	}
	panic("ui: options that are not strings need a label function")
}

// options writes the labels of options into the page's scratch, and returns them
// and the index of *value among the options (-1 when it is none of them).
func options[T comparable](p *Page, Value *T, options []T, Label func(T) string) ([]string, int) {
	first := len(p.labels)
	selected := -1
	for i, option := range options {
		p.labels = append(p.labels, optionLabel(option, Label))
		if option == *Value {
			selected = i
		}
	}
	return p.labels[first:len(p.labels):len(p.labels)], selected
}

// pick writes the option a click chose into *value, where the control is declared,
// and records whether it did for Changed.
func pick[T comparable](b Box, Value *T, options []T, index int, ok bool) {
	c := current()

	changed := ok && index < len(options) && options[index] != *Value
	if changed {
		*Value = options[index]
	}
	c.f.BindDone(b, changed)
}

// Choice is a segmented control over options, *value the chosen one; a click sets
// it. The options are of the value's type, so a choice of the wrong kind does not
// compile; label names them, or is nil for options that are strings. Mark an
// option as unavailable with DisabledOptions, one entry per choice:
//
//	ui.Choice(&m.theme, []Theme{Light, Dark}, Theme.String)
//	ui.Choice(&m.size, []string{"S", "M", "L"}, nil).DisabledOptions([]bool{false, false, true})
func Choice[T comparable](Value *T, choices []T, Label func(T) string) Box {
	c := current()

	p := c.page
	scope := p.BoundScope(pkChoice, unsafe.Pointer(Value))
	labels, selected := options(p, Value, choices, Label)
	b := c.f.Choice(scope, labels, selected)
	p.rove(c.f, b, scope, false)
	index, ok := b.ChosenIndex()
	pick(b, Value, choices, index, ok)
	return b
}

// Tabs is a tab strip over tabs, *value the active one; a click sets it. Declare
// what the active tab shows after it.
func Tabs[T comparable](Value *T, tabs []T, Label func(T) string) Box {
	c := current()

	p := c.page
	scope := p.BoundScope(pkTabs, unsafe.Pointer(Value))
	labels, selected := options(p, Value, tabs, Label)
	b := c.f.Tabs(scope, labels, selected)
	p.rove(c.f, b, scope, true)
	index, ok := b.TabClicked()
	pick(b, Value, tabs, index, ok)
	return b
}

// Select is a drop-down over choices, *value the chosen one (Placeholder shows while
// it is none of them); picking an option sets it. Whether its list is open is the
// Select's own state. Invalid(true) marks the value as failing validation and
// DisabledOptions marks options unavailable. WithID names a control the application
// already names: the trigger's hit is id, so a row's words can be its LabelFor and the
// application's key and focus routing can target it. The list's options keep the
// page's own identities.
func Select[T comparable](Value *T, choices []T, Label func(T) string, opts ...Option) Box {
	return selectOf(Value, choices, Label, nil, false, namedBy("Select", opts), groupsOf(opts))
}

// selectOf is Select, or SelectBase when base is set: the same control without
// the theme's look. icons are indexed by option like the labels; nil is the
// select without icons.
func selectOf[T comparable](Value *T, choices []T, Label func(T) string, icons []gfx.Icon, Base bool, ID gfx.ID, groups []SelectGroup) Box {
	c := current()

	p := c.page
	scope := p.BoundScope(pkSelect, unsafe.Pointer(Value))
	state := stateIn[SelectState](p, scope, "select") // its open list follows its value
	labels, selected := options(p, Value, choices, Label)
	var b Box
	if Base {
		b = c.f.SelectBase(scope, state, labels, selected)
	} else {
		b = c.f.Select(scope, state, labels, selected)
	}
	b.Icons(icons)
	if len(groups) > 0 {
		b.optionGroups(groups)
	}
	state.trigger = ID
	p.keepSelect(state)
	if p.selectRoute == nil {
		p.keyRoute, p.selectRoute = (*Page).RouteKey, (*Page).selectKey
	}
	index, ok := b.Picked()
	pick(b, Value, choices, index, ok)
	if state.Open {
		p.overlay = true // its open list holds the pointer and keys as a Popover does
	}
	return b
}

// Slider is a slider over state.Value; Range, Step and Changed are the frame's.
func Slider(state *SliderState) Box {
	c := current()

	b := c.f.Slider(c.page.boundID(pkSlider, unsafe.Pointer(state)), state)
	c.page.slides(state)
	return b
}

// Splitter is a draggable divider between the panes around it, at state.Pos. The
// page routes the arrow keys of the focused divider to SplitterState.Key, so they
// work without giving it to the window's key callback.
func Splitter(state *SplitterState) Box {
	c := current()

	b := c.f.Splitter(c.page.boundID(pkSplitter, unsafe.Pointer(state)), state)
	c.page.splits(state)
	return b
}

// SplitterBase is Splitter without a look: drawn by you with Draw, everything else the
// same. SplitterThickness is the room it takes.
//
//	ui.SplitterBase(&m.split).SplitterThickness(3).Draw(m.paintDivider)
func SplitterBase(state *SplitterState) Box {
	c := current()

	b := c.f.SplitterBase(c.page.boundID(pkSplitter, unsafe.Pointer(state)), state)
	c.page.splits(state)
	return b
}

// Table is a Table; its Rows and Header scopes are made from state when spec leaves
// them zero. It is a whole control as declared: the page gives it the keys that
// move its selection (TableState.Key) and Primary+A, a click on a row selects
// that row as a List's does (and, with TableState.Selection, extends or toggles
// the choice with Shift or Primary), TableState.Changed reports any of them in
// the paint that delivers it, and a table none of whose columns has a width
// shares its width between them.
func Table(state *TableState, spec TableSpec) Box {
	c := current()

	p := c.page
	if spec.Rows == 0 || spec.Header == 0 {
		scope := p.BoundScope(pkTable, unsafe.Pointer(state))
		if spec.Rows == 0 {
			spec.Rows = p.tree.Sub(scope, gfx.Index(0))
		}
		if spec.Header == 0 {
			spec.Header = p.tree.Sub(scope, gfx.Index(1))
		}
	}
	if p.tableKeyRoute == nil {
		p.keyRoute, p.tableKeyRoute = (*Page).RouteKey, (*Page).tableKey
	}
	if p.typeRoute == nil {
		p.typeRoute = (*Page).TypeKey // Primary+A, offered as a shortcut
	}
	if state.changedAt != p.epoch {
		state.changed = false
	}
	b := c.f.Table(state, spec)
	if state.ticked {
		state.markChanged(p.epoch)
	}
	if row, ok := b.RowClicked(); ok {
		info, _ := c.f.Surface.ClickInfo()
		state.click(row, info.Modifiers, p.epoch)
	}
	return b
}

// TextField adds a text field editing value, a string of the model or a Field; the
// page gives the platform its editor. Changed is true in the paint that finds it
// edited, and the string already holds the edit then. WithID names the field, for a
// window's own input routing, an initial focus or a test; Field.Bind gives it an
// editor the application keeps and reads itself.
//
//	ui.TextField(&m.name, "Name", "Your name")
//	ui.TextField(&m.query, "Search", "", ui.WithID(m.searchID))
func TextField[T TextValue](Value T, Label, placeholder string, opts ...Option) Box {
	c := current()

	b, field := textFieldOf(Value, Label, placeholder, false, namedBy("TextField", opts), opts)
	if hasEditMenu(opts) {
		c.page.addEditMenu(b, field, false)
	}
	return b
}

// textFieldOf is TextField, or TextFieldBase when base is set.
func textFieldOf[T TextValue](Value T, Label, placeholder string, Base bool, named gfx.ID, opts []Option) (Box, *Field) {
	c := current()

	p := c.page
	field, id := namedFieldOf(p, pkField, Value, named)
	field.selectAllOnFocus = selectAllOf(opts)
	maxRunes, count := limitsOf(opts)
	field.limit(maxRunes)
	var b Box
	if Base {
		b = c.f.FieldBase(field, id, Label, placeholder)
	} else {
		b = c.f.Field(field, id, Label, placeholder)
	}
	c.f.bindField(b, field)
	if count {
		b.Addons().SetEnd(InputGroupSlot{Kind: InputGroupSlotText, Text: field.countText()})
	}
	p.keepField(id, field, b.i, false)
	return b, field
}

// TextArea adds a text field of several rows editing field: Enter starts a new
// line, long lines wrap and the rows scroll to follow the caret. Give it a Height.
// The page gives the platform its editor, as for a TextField, and WithID names it
// the same way; it has no Submitted.
//
//	ui.TextArea(&m.notes, "Notes", "Anything to add").Height(120)
func TextArea[T TextValue](Value T, Label, placeholder string, opts ...Option) Box {
	c := current()

	p := c.page
	field, id := namedFieldOf(p, pkArea, Value, namedBy("TextArea", opts))
	maxRunes, count := limitsOf(opts)
	field.limit(maxRunes)
	b := c.f.FieldArea(field, id, Label, placeholder)
	for _, o := range opts {
		if o.scrollbar {
			if field.area.bar == nil {
				field.area.bar = new(ScrollState)
			}
			bar := field.area.bar
			bar.ID, bar.bars, bar.barsAlways = id, true, true
			break
		}
	}
	if count {
		WidgetsOf(c.f).textareas[b.N().Aux].Count = field.countText()
	}
	c.f.bindField(b, field)
	if p.areaKey == nil {
		p.keyRoute, p.areaKey = (*Page).RouteKey, (*Field).Key // Up and Down by row
	}
	p.keepField(id, field, b.i, true)
	if hasEditMenu(opts) {
		p.addEditMenu(b, field, true)
	}
	return b
}

// Popover shows the panel body declares, hanging off anchor, while *open: a press
// outside it or Escape sets *open to false (and the press goes on to what is under
// the pointer), and a press on the anchor only closes it, so the anchor that toggles
// it does not open it again. The focus goes back to where it was as it closes. It
// reports the paint that closed it, so a panel that must stay open sets *open back.
//
// spec gives the side, alignment, width and the rest of PopoverSpec; the Scope and
// DismissID it leaves zero are made from open. Its zero Align centers the panel on the
// anchor, and Start lines it up with the anchor's start.
//
//	more := ui.Button("More")
//	if more.Clicked() { m.menu = !m.menu }
//	ui.Popover(more, &m.menu, ui.PopoverSpec{Align: ui.Start}, func() { ... })
func Popover(Anchor Box, open *bool, spec PopoverSpec, body func()) bool {
	c := current()

	p := c.page
	if open == nil {
		panic("ui: Popover needs its open state")
	}
	p.rootKeepsState()
	if len(p.recording) != 0 {
		return p.declarePopover(Anchor, open, spec, body)
	}
	if !*open {
		return false
	}
	p.overlay = true
	p.directPopovers = append(p.directPopovers, directPopover{node: Anchor.i, open: open})
	scope := p.BoundScope(pkPopover, unsafe.Pointer(open))
	if spec.Scope.IsZero() {
		spec.Scope = scope.At(0)
	}
	if spec.DismissID.IsZero() && !spec.NoDismiss {
		spec.DismissID = scope.At(1)
	}
	panel := c.f.Popover(Anchor, spec)
	p.SetScope(panel.i, scope)
	panel.popoverPart(func() {
		if spec.Title != "" || spec.Description != "" {
			popoverHeader(spec)
		}
		body()
	})
	if panel.Dismissed() {
		*open = false
		return true
	}
	return false
}

// popoverHeader declares the title and description at the head of a Popover.
func popoverHeader(spec PopoverSpec) {
	c := current()

	// The panel's gap is GapItem; a header is a surface padding above its body, as
	// components.Popover has it.
	gap := c.f.Palette.Metrics
	bodyGap := spec.Padding
	if spec.NoPadding || bodyGap <= 0 {
		bodyGap = gap.PadSurface
	}
	weight := spec.TitleWeight
	if weight == 0 {
		weight = gfx.WeightMedium
	}
	Column().FillWidth().Gap(4).MarginBottom(bodyGap - gap.GapItem).Children(func() {
		if spec.Title != "" {
			Text(spec.Title).Weight(weight)
		}
		if spec.Description != "" {
			c.f.Wrap(spec.Description).Muted()
		}
	})
}

// ModalSpec declares a Modal beyond its title: a description, its size (448 wide
// and as tall as its body when zero), NoClose to leave out the close button, and
// InitialFocus, the control that takes the keyboard as it opens (the first control
// of the body when zero, as shadcn's Dialog).
type ModalSpec struct {
	Description   string
	Width, Height float32
	NoClose       bool
	InitialFocus  gfx.ID
}

// Modal shows a dialog titled title over the dimmed window while *open, with body
// declaring what is in it and footer, when not nil, its buttons (against the right
// edge in the order given). Escape, a press on the dim and the close button set
// *open to false. It keeps the keyboard while open, gives it to the first control as
// it opens and back to where it was as it closes, and reports the paint that closed
// it. The title is the dialog's name for assistive technology. body and footer may
// be nil. spec gives it a description, a size, no close button or an initial focus; the
// zero ModalSpec is the plain dialog.
func Modal(open *bool, title string, spec ModalSpec, body, footer func()) bool {
	c := current()

	return c.page.declareModal(open, title, spec, body, footer)
}

// Describe writes an identity of the page as its path, for test failures.
func (p *Page) Describe(ID gfx.ID) string { return p.tree.Text(ID) }

// focusFirstControl makes the first control declared in a Dialog's body, or its
// footer, the one that takes the keyboard as it opens; the close button when it has
// none.
func (f *Frame) focusFirstControl(dialog Box) {
	f.focusFirstControlOf(&WidgetsOf(f).dialogs[dialog.N().Aux])
}

func (f *Frame) focusFirstControlOf(d *DialogDecl) {
	for _, part := range [2]int32{d.body, d.footer} {
		if id := f.FirstControl(part); !id.IsZero() {
			d.spec.InitialFocusID = id
			return
		}
	}
	d.spec.InitialFocusID = d.spec.CloseID
}

// firstControl is the first element under i, in declaration order, with an identity
// the keyboard can take: a control, or a container given Hit.
func (f *Frame) FirstControl(i int32) gfx.ID {
	for c := f.Nodes[i].First; c >= 0; c = f.Nodes[c].Next {
		n := &f.Nodes[c]
		if n.Flags&flagDisabled != 0 {
			continue // an unavailable group has no autofocus candidate beneath it
		}
		if !n.ID.IsZero() {
			switch n.Kind {
			case kindButton, kindToggle, kindSplitButton, kindCheckbox, kindSwitch, kindInput, kindTextarea, kindSlider:
				return n.ID
			case kindContainer:
				if n.Flags&flagHasHit != 0 && n.Flags&flagLabelFor == 0 {
					return n.ID
				}
			}
		}
		if id := f.FirstControl(c); !id.IsZero() {
			return id
		}
	}
	return gfx.ID{}
}
