package base

import (
	"unsafe"

	"github.com/vivaui/viva/gfx"
)

// The Bases of a page are its controls without their look: what each does, as an element
// that takes the calls any element takes, for a design of your own. A Base is focusable,
// is clicked by the pointer and the keyboard, and reaches assistive technology as the
// control it is; its Background, Border, Radius, Ring, Hover, Pressed and Focus looks, the
// elements it is built from as children, and Draw and DrawOver are yours. The control
// with the theme's look declares what its Base declares (a test compares them), so a
// restyled control never copies a behavior, and a component library of your own has the
// keys, the focus, the value binding and the popups of the ones that ship.
//
//	on := ui.SwitchBase(&m.dark, "Dark mode")
//	on.Radius(999).Background(track(on.State())).Draw(m.paintThumb)
//
// They are declared like their dressed forms: a CheckboxBase, SwitchBase or ToggleBase
// writes *value when Clicked or Changed is first read on it, or else when the paint
// ends, so reading *value before that sees the previous value and a Disabled declared
// after the control still holds; RadioBase and TabBase write where they are declared.

// ButtonBase is Button without a look: a row centering its children that is clicked by
// the pointer, Enter and Space. label is its accessible name.
func ButtonBase(Label string) Box {
	c := current()

	id := c.page.ControlID(pkButton)
	b := c.f.ButtonBase(id, Label)
	c.page.Guard(b, id, Label)
	return b
}

// CheckboxBase is Checkbox without a look: the box, which flips *value and is drawn by
// you. label is its accessible name. *value is written when Clicked or Changed is first
// read on the box, or else when the paint ends; reading *value before that sees the
// previous value, and a Disabled declared after the box still holds.
func CheckboxBase(Value *bool, Label string) Box {
	c := current()

	b := c.f.CheckboxBase(c.page.boundID(pkCheckbox, unsafe.Pointer(Value)), *Value).Label(Label)
	c.f.bindBool(b, Value)
	return b
}

// SwitchBase is Switch without a look: the track, which flips *value and is drawn by
// you. *value is written when Clicked or Changed is first read on the track, or else
// when the paint ends; reading *value before that sees the previous value, and a
// Disabled declared after the track still holds.
func SwitchBase(Value *bool, Label string) Box {
	c := current()

	b := c.f.SwitchBase(c.page.boundID(pkSwitch, unsafe.Pointer(Value)), *Value).Label(Label)
	c.f.bindBool(b, Value)
	return b
}

// ToggleBase is a two-state button without a look: it flips *value, and to assistive
// technology it is a button that is pressed or not. *value is written when Clicked or
// Changed is first read on it, or else when the paint ends; reading *value before that
// sees the previous value, and a Disabled declared after it still holds.
func ToggleBase(Value *bool, Label string) Box {
	c := current()

	b := c.f.ToggleBase(c.page.boundID(pkToggle, unsafe.Pointer(Value)), Label, *Value)
	c.f.bindBool(b, Value)
	return b
}

// Toggle is a two-state button with the theme's look: it flips *value, and to
// assistive technology it is a button that is pressed or not. Outline chooses
// the bordered treatment; Invalid(true) gives it the destructive validation look;
// ToggleBase is the same without a look.
func Toggle(Value *bool, Label string) Box {
	c := current()

	b := c.f.Toggle(c.page.boundID(pkToggle, unsafe.Pointer(Value)), Label, *Value).Label(Label)
	c.f.bindBool(b, Value)
	return b
}

// DisclosureBase is a disclosure header without a look: it flips *value and, to
// assistive technology, is a button that is expanded or not. The caller paints the
// trigger and declares the content under it; *value is written when Clicked or
// Changed is first read on the header, or else when the paint ends.
func DisclosureBase(Value *bool, Label string) Box {
	c := current()

	b := c.f.DisclosureBase(c.page.boundID(pkDisclosure, unsafe.Pointer(Value)), Label, *Value).Label(Label)
	c.f.bindBool(b, Value)
	return b
}

// RadioBase is one option of a radio group or a segmented control without a look: a click
// sets *value to option, and it is a radio button that is chosen while *value is option.
// Name it with a Key when the options are reordered.
func RadioBase[T comparable](Value *T, option T, Label string) Box {
	c := current()

	id := c.page.ControlID(pkRadio)
	b := c.f.RadioBase(id, Label, *Value == option)
	choose(b, Value, option)
	return b
}

// TabBase is one tab of a strip without a look: a click sets *value to tab, and it is a
// tab that is selected while *value is tab. Between tabs the arrow keys are a
// FocusGroup's (FocusHorizontal), or components.TabsKeyDown's.
func TabBase[T comparable](Value *T, tab T, Label string) Box {
	c := current()

	id := c.page.ControlID(pkTab)
	b := c.f.TabBase(id, Label, *Value == tab)
	choose(b, Value, tab)
	return b
}

// choose writes option into *value when b is clicked, and records whether it changed.
func choose[T comparable](b Box, Value *T, option T) {
	c := current()

	changed := c.f.Surface != nil && b.N().Flags&(flagVeto|flagDisabled) == 0 && c.f.Surface.Clicked(b.N().ID) && *Value != option
	if changed {
		*Value = option
	}
	c.f.BindDone(b, changed)
}

// SliderBase is Slider without a look: it sets state.Value from the pointer across it
// and the keys, and is drawn by you; state.Fraction says how far along the range it is.
func SliderBase(state *SliderState) Box {
	c := current()

	b := c.f.SliderBase(c.page.boundID(pkSlider, unsafe.Pointer(state)), state)
	c.page.slides(state)
	return b
}

// SelectBase is Select without a look: the state, the trigger, the open list and its
// keys (the arrows highlight, Enter chooses, type-ahead, Escape) are Select's, and
// nothing of it is painted. Draw on it paints the trigger in Rect; its Popup is the open
// list's element, whose Draw paints the panel, with Part(i) the rectangle of option i.
//
//	sel := ui.SelectBase(&m.size, sizes, nil).Draw(m.paintTrigger)
//	if list, ok := sel.Popup(); ok {
//		list.Draw(m.paintPanel) // option i is in sel.Part(i)
//	}
func SelectBase[T comparable](Value *T, choices []T, Label func(T) string) Box {
	return selectOf(Value, choices, Label, nil, true, gfx.ID{}, nil)
}

// TextFieldBase is TextField without a look: the editable text, with no padding,
// background, border or corners of its own. It takes the options of TextField.
func TextFieldBase[T TextValue](Value T, Label, placeholder string, opts ...Option) Box {
	b, _ := textFieldOf(Value, Label, placeholder, true, namedBy("TextFieldBase", opts), opts)
	return b
}
