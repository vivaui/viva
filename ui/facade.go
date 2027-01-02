package ui

import (
	"context"

	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/window"
)

// The engine and its declarations moved to package base; the functions here
// are their names in package ui, so a page keeps importing ui alone.

// EffectState is base's; a page names it when it holds an Effect's work.
type EffectState[T any, K comparable] = base.EffectState[T, K]

// The words of a page that base declares as constants.

const (
	Alt                   = base.Alt
	Baseline              = base.Baseline
	Between               = base.Between
	Ctrl                  = base.Ctrl
	DimFill               = base.DimFill
	DimPercent            = base.DimPercent
	DirectionColumn       = base.DirectionColumn
	DirectionCustom       = base.DirectionCustom
	DirectionFlow         = base.DirectionFlow
	DirectionGrid         = base.DirectionGrid
	DirectionRow          = base.DirectionRow
	DirectionStack        = base.DirectionStack
	DrawerRight           = base.DrawerRight
	FlagAlertDialog       = base.FlagAlertDialog
	FlagBasis             = base.FlagBasis
	FlagChildren          = base.FlagChildren
	FlagClip              = base.FlagClip
	FlagDrawer            = base.FlagDrawer
	FlagGrowSet           = base.FlagGrowSet
	FlagHasHit            = base.FlagHasHit
	FlagHasRadius         = base.FlagHasRadius
	FlagLabelFor          = base.FlagLabelFor
	FlagOpen              = base.FlagOpen
	FlagOutline           = base.FlagOutline
	FlagScroll            = base.FlagScroll
	FlagSelected          = base.FlagSelected
	FlagSetBackground     = base.FlagSetBackground
	FlagSetBorder         = base.FlagSetBorder
	FlagSetPad            = base.FlagSetPad
	FlagSetShadow         = base.FlagSetShadow
	FlagShrinkSet         = base.FlagShrinkSet
	FlagTextCenter        = base.FlagTextCenter
	FlagVeto              = base.FlagVeto
	FlagWrap              = base.FlagWrap
	FocusBoth             = base.FocusBoth
	FocusHorizontal       = base.FocusHorizontal
	FocusVertical         = base.FocusVertical
	KindContainer         = base.KindContainer
	KindToggle            = base.KindToggle
	KindIcon              = base.KindIcon
	KindImage             = base.KindImage
	KindSlot              = base.KindSlot
	KindSpacer            = base.KindSpacer
	KindText              = base.KindText
	ListCenter            = base.ListCenter
	ListEnd               = base.ListEnd
	ListStart             = base.ListStart
	OverflowWrapAnywhere  = base.OverflowWrapAnywhere
	OverflowWrapBreakWord = base.OverflowWrapBreakWord
	PaginationEllipsis    = base.PaginationEllipsis
	PaginationNext        = base.PaginationNext
	PaginationPage        = base.PaginationPage
	PaginationPrevious    = base.PaginationPrevious
	Shift                 = base.Shift
	Start                 = base.Start
	Stretch               = base.Stretch
	ScrollAreaBarSize     = base.ScrollAreaBarSize
	ToBottom              = base.ToBottom
	ToBottomLeft          = base.ToBottomLeft
	ToBottomRight         = base.ToBottomRight
	ToLeft                = base.ToLeft
	ToRight               = base.ToRight
	ToTop                 = base.ToTop
	ToTopLeft             = base.ToTopLeft
	ToTopRight            = base.ToTopRight
	ToastBottomCenter     = base.ToastBottomCenter
	ToastBottomLeft       = base.ToastBottomLeft
	ToastBottomRight      = base.ToastBottomRight
	ToastDefault          = base.ToastDefault
	ToastTopCenter        = base.ToastTopCenter
	ToastTopLeft          = base.ToastTopLeft
	ToastTopRight         = base.ToastTopRight
	TooltipBottom         = base.TooltipBottom
	TooltipLeft           = base.TooltipLeft
	TooltipRight          = base.TooltipRight
	TooltipTop            = base.TooltipTop
	TreeDropAfter         = base.TreeDropAfter
	TreeDropBefore        = base.TreeDropBefore
	TreeDropInside        = base.TreeDropInside
)

// Primary is the modifier of a platform's own shortcuts: Command on macOS,
// Control elsewhere. It is a variable because the browser build reads the page's
// platform at startup.
var Primary = base.Primary

// Leaves and layout.

func Row() Box { return base.Row() }

func Column() Box { return base.Column() }

func Stack() Box { return base.Stack() }

func Divider() Box { return base.Divider() }

func Spacer() Box { return base.Spacer() }

func Slot() Box { return base.Slot() }

func Flow() Box { return base.Flow() }

func Grid(minCell float32) Box { return base.Grid(minCell) }

// Container is a Column that Width breakpoints inside it measure; its width
// comes from where it is placed, never from what it holds.
func Container() Box { return base.Container() }

// Width is the breakpoint at which the nearest Container is n logical pixels wide.
func Width(n float32) Breakpoint { return base.Width(n) }

func CustomLayout(layout Layout) Box { return base.CustomLayout(layout) }

func Scroll() Box { useScroll(); return base.Scroll() }

func ScrollAt(offset float32) Box { useScroll(); return base.ScrollAt(offset) }

func Textf(format string, args ...any) Box { return base.Textf(format, args...) }

func Text(Value string) Box { return base.Text(Value) }

func Paragraph(Value string, MaxLines int) Box { return base.Paragraph(Value, MaxLines) }

func Wrap(Value string) Box { return base.Wrap(Value) }

func Icon(icon gfx.Icon) Box { return base.Icon(icon) }

func Image(bitmap gfx.Bitmap) Box { return base.Image(bitmap) }

func Progress(fraction float32) Box { useIndicators(); return base.Progress(fraction) }

func Spinner() Box { useIndicators(); return base.Spinner() }

func Kbd(keys ...string) Box { return base.Kbd(keys...) }

// Controls and their bases.

func Badge(Label string) Box { useBadge(); return base.Badge(Label) }

func Button(Label string) Box { useButton(); return base.Button(Label) }

func ButtonBase(Label string) Box { useButton(); return base.ButtonBase(Label) }

// ActionButton adds a button that runs a: it shows the action's label and icon,
// and is disabled while the action is.
func ActionButton(a Action) Box { useButton(); return base.ActionButton(a) }

// Actions declares the shortcuts of several actions for the page and reports
// whether one of them ran.
func Actions(actions ...Action) bool { return base.Actions(actions...) }

func Checkbox(Value *bool, Label string) Box {
	useCheckbox()
	return base.Checkbox(Value, Label)
}

func CheckboxBase(Value *bool, Label string) Box {
	useCheckbox()
	return base.CheckboxBase(Value, Label)
}

func Switch(Value *bool, Label string) Box { useSwitch(); return base.Switch(Value, Label) }

func SwitchBase(Value *bool, Label string) Box {
	useSwitch()
	return base.SwitchBase(Value, Label)
}

func ToggleBase(Value *bool, Label string) Box {
	useToggle()
	return base.ToggleBase(Value, Label)
}

func Toggle(Value *bool, Label string) Box { useToggle(); return base.Toggle(Value, Label) }

func DisclosureBase(Value *bool, Label string) Box {
	useToggle()
	return base.DisclosureBase(Value, Label)
}

func Control(Label string, h *Handlers) Box { return base.Control(Label, h) }

func FormField(state *FormFieldState, Label string) Box {
	return base.FormField(state, Label)
}

func Choice[T comparable](Value *T, choices []T, Label func(T) string) Box {
	useSegmented()
	return base.Choice(Value, choices, Label)
}

func Radio[T comparable](Value *T, option T, Label string, opts ...Option) Box {
	useCheckbox()
	return base.Radio(Value, option, Label, opts...)
}

func RadioBase[T comparable](Value *T, option T, Label string) Box {
	useCheckbox()
	return base.RadioBase(Value, option, Label)
}

func RadioGroup() Box { return base.RadioGroup() }

func TabBase[T comparable](Value *T, tab T, Label string) Box {
	useTabs()
	return base.TabBase(Value, tab, Label)
}

func Tabs[T comparable](Value *T, tabs []T, Label func(T) string) Box {
	useTabs()
	return base.Tabs(Value, tabs, Label)
}

func Select[T comparable](Value *T, choices []T, Label func(T) string, opts ...Option) Box {
	useSelect()
	return base.Select(Value, choices, Label, opts...)
}

func SelectBase[T comparable](Value *T, choices []T, Label func(T) string) Box {
	useSelect()
	return base.SelectBase(Value, choices, Label)
}

func Combobox[T comparable](Value *T, choices []T, nameOf func(T) string, Label string) Box {
	useCombo()
	return base.Combobox(Value, choices, nameOf, Label)
}

func ComboKey(Value string) (index int, isKey bool) { return base.ComboKey(Value) }

func ColorSwatch(Color Color, selected bool, Label string) Box {
	useColor()
	return base.ColorSwatch(Color, selected, Label)
}

func ColorPicker(state *ColorPickerState, Color *Color, Label string, opts ...Option) Box {
	useColor()
	return base.ColorPicker(state, Color, Label, opts...)
}

func Slider(state *SliderState) Box { useSlider(); return base.Slider(state) }

func SliderBase(state *SliderState) Box { useSlider(); return base.SliderBase(state) }

// NewRangeSliderState returns a range slider holding low and high.
func NewRangeSliderState(low, high float32) *RangeSliderState {
	return base.NewRangeSliderState(low, high)
}

// RangeSlider is a two-thumb slider over one track: Low and High are the
// values, Min, Max and Step the range. It is a Control, so its thumbs take the
// focus and the keyboard.
func RangeSlider(state *RangeSliderState) Box {
	if state == nil {
		panic("ui: RangeSlider needs its RangeSliderState")
	}
	if state.Handlers.Key == nil {
		state.Handlers.Key = state.Key
		state.Handlers.Pointer = state.Pointer
	}
	if state.Paint == nil {
		state.Paint = func(d *base.DrawContext) { paintRangeSlider(d, state) }
	}
	return Control("Range", &state.Handlers).
		Height(base.PageTheme().Metrics.ControlHeight).
		Draw(state.DrawFunc())
}

func Splitter(state *SplitterState) Box { useSplitter(); return base.Splitter(state) }

// SplitterBase is Splitter without a look, drawn by the application.
func SplitterBase(state *SplitterState) Box { useSplitter(); return base.SplitterBase(state) }

func SplitButton(spec SplitButtonSpec) Box { useSplitButton(); return base.SplitButton(spec) }

func Pagination(Items []PaginationItem) Box { usePagination(); return base.Pagination(Items) }

// Fields and text entry.

func TextField[T TextValue](Value T, Label, placeholder string, opts ...Option) Box {
	useField()
	useEditMenu()
	return base.TextField(Value, Label, placeholder, opts...)
}

func TextFieldBase[T TextValue](Value T, Label, placeholder string, opts ...Option) Box {
	useField()
	return base.TextFieldBase(Value, Label, placeholder, opts...)
}

func TextArea[T TextValue](Value T, Label, placeholder string, opts ...Option) Box {
	useField()
	useEditMenu()
	return base.TextArea(Value, Label, placeholder, opts...)
}

func Fields(fields ...*Field) func(window.TextInputContext) *window.TextInput {
	useField()
	return base.Fields(fields...)
}

func FocusBind[T comparable](Box Box, field *T, Value T) Box {
	return base.FocusBind(Box, field, Value)
}

func FocusedValue[T comparable](field *T) T { return base.FocusedValue(field) }

func BindIconHover(state *base.IconHoverState, ID gfx.ID) IconHover {
	return base.BindIconHover(state, ID)
}

// Dialogs, menus and other overlays.

func Dialog(spec DialogSpec) Box { useDialog(); return base.Dialog(spec) }

func AlertDialog(open *bool, spec AlertDialogSpec) bool {
	useAlert()
	return base.AlertDialog(open, spec)
}

func Drawer(open *bool, title string, spec DrawerSpec, body, footer func()) bool {
	useDrawer()
	return base.Drawer(open, title, spec, body, footer)
}

func Modal(open *bool, title string, spec ModalSpec, body, footer func()) bool {
	useDialog()
	return base.Modal(open, title, spec, body, footer)
}

// WatchAnchor closes a popup like a HoverCard when no part of its anchor can be
// seen after the frame is laid out: close runs then and the paint is made again.
func WatchAnchor(anchor Box, close func()) { base.WatchAnchor(anchor, close) }

func Popover(Anchor Box, open *bool, spec PopoverSpec, body func()) bool {
	usePopover()
	return base.Popover(Anchor, open, spec, body)
}

func Menu(Anchor Box, open *bool, body func(*MenuItems)) {
	useMenu()
	base.Menu(Anchor, open, body)
}

func MenuAt(open *bool, anchor Rect, body func(*MenuItems)) {
	useMenu()
	base.MenuAt(open, anchor, body)
}

func ContextMenu(target Box, body func(*MenuItems)) {
	useMenu()
	base.ContextMenu(target, body)
}

func ContextMenuAt(target Box, open *bool, at gfx.Point, body func(*MenuItems)) {
	useMenu()
	base.ContextMenuAt(target, open, at, body)
}

func Overlay(spec OverlaySpec) Box { return base.Overlay(spec) }

func PopupLayer(layer uint16) { base.PopupLayer(layer) }

// Lists, tables, trees and effects.

func List(state *ListState, n int, row func(ListRow)) Box {
	useScroll()
	return base.List(state, n, row)
}

func Table(state *TableState, spec TableSpec) Box {
	useTable()
	return base.Table(state, spec)
}

func Tree(state *TreeState, n int, Label func(i int) string, Content func(i int)) Box {
	useTree()
	return base.Tree(state, n, Label, Content)
}

// Memo declares a part that is declared again only when a tracked value (Var,
// Derived) it read changes. Name it with Key or KeyInt before it, or let it be
// named by its place. A list's rows are Each's: a loop of Memos still runs the
// loop and keeps an element for every row, where Each in a scroll area lays out
// only the rows that changed and those near the view.
func Memo(fn func()) Box { return base.Memo(fn) }

// MemoOn is Memo for a part that also reads plain values: value is compared
// with == to the last paint's.
func MemoOn[V comparable](value V, fn func()) Box { return base.MemoOn(value, fn) }

func MemoCheck(on bool) { base.MemoCheck(on) }

// Derived declares a value computed from tracked values, with an equality gate:
// the scopes that read it are declared again only when its result changes.
func Derived[T comparable](fn func() T) *Computed[T] { return base.Derived(fn) }

// Each gives every item of a list a scope of its own, named by its key.
func Each[T comparable, K comparable](items []T, key func(T) K, row func(T)) {
	base.Each(items, key, row)
}

func State[T any](Name string) *T { return base.State[T](Name) }

func NewEffect[T any, K comparable](run func(context.Context) (T, error)) *EffectState[T, K] {
	return base.NewEffect[T, K](run)
}

func NewEffectKeyed[T any, K comparable](run func(context.Context, K) (T, error)) *EffectState[T, K] {
	return base.NewEffectKeyed[T, K](run)
}

func Effect[T any, K comparable](state *EffectState[T, K], key K) {
	base.Effect(state, key)
}

// LayoutScrollArea computes a scroll area's bars without painting them: the
// component and ScrollState.BarGeometry use the same layout.
func LayoutScrollArea(bounds gfx.Rect, content gfx.Size, layout ScrollAreaLayout) ScrollAreaGeometry {
	return base.LayoutScrollArea(bounds, content, layout)
}

// Tree navigation.

type TreeNavigationItem = base.TreeNavigationItem

type TreeNavigationAction = base.TreeNavigationAction

const (
	TreeNavigationNone     = base.TreeNavigationNone
	TreeNavigationMove     = base.TreeNavigationMove
	TreeNavigationExpand   = base.TreeNavigationExpand
	TreeNavigationCollapse = base.TreeNavigationCollapse
)

func NavigateTree(items []TreeNavigationItem, current int, key gfx.Key, pageRows int) (int, TreeNavigationAction, bool) {
	return base.NavigateTree(items, current, key, pageRows)
}

// Identity and input.

func ID() gfx.ID { return base.ID() }

// WithID names a control with an identity the application holds; see base.WithID.
func WithID(id gfx.ID) Option { return base.WithID(id) }

// SelectGroups puts group headings in a Select's list; see base.SelectGroups.
func SelectGroups(groups []SelectGroup) Option { return base.SelectGroups(groups) }

// MaxLength caps a text control at n runes; see base.MaxLength.
func MaxLength(n int) Option { return base.MaxLength(n) }

// SelectAllOnFocus selects a TextField's whole value when the keyboard enters it;
// see base.SelectAllOnFocus.
func SelectAllOnFocus() Option { return base.SelectAllOnFocus() }

// ShowCount shows the rune count at the end of a text field; see base.ShowCount.
func ShowCount() Option { return base.ShowCount() }

// ShowScrollbar adds a draggable vertical bar to a TextArea while its rows
// overflow. The wheel works over the bar as well as over the text.
//
//	ui.TextArea(&notes, "Notes", "", ui.ShowScrollbar()).Height(120)
func ShowScrollbar() Option {
	useScroll()
	return base.ShowScrollbar()
}

func NewPage(config PageConfig) *Page {
	useTooltip()
	return base.NewPage(config)
}

func Shortcut(modifiers gfx.Modifiers, key string) bool {
	return base.Shortcut(modifiers, key)
}
