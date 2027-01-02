package ui

import (
	"github.com/vivaui/viva/base"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/style"
)

// The engine is base's; ui keeps it under the names applications use.

// PopoverSide is the edge of an anchor a popover opens on.
type PopoverSide = style.PopoverSide

const (
	PopoverBottom = style.PopoverBottom
	PopoverTop    = style.PopoverTop
	PopoverRight  = style.PopoverRight
	PopoverLeft   = style.PopoverLeft
)

type AlertDialogDecl = base.AlertDialogDecl
type AlertDialogSpec = base.AlertDialogSpec
type Align = base.Align
type Angle = base.Angle
type Box = base.Box
type ColorPickerLook = base.ColorPickerLook
type ColorPickerState = base.ColorPickerState
type ComboState = base.ComboState
type ComboboxOption = base.ComboboxOption
type ComboboxPaint = base.ComboboxPaint
type ControlView = base.ControlView
type DialogDecl = base.DialogDecl
type DialogSpec = base.DialogSpec
type DimKind = base.DimKind
type Dimension = base.Dimension
type Direction = base.Direction
type DragState = base.DragState

// FileDropState is one area that takes files dragged from the system.
type FileDropState = base.FileDropState
type DrawContext = base.DrawContext
type DrawerDeclaration = base.DrawerDeclaration
type DrawerRects = base.DrawerRects
type DrawerSide = base.DrawerSide
type DrawerSpec = base.DrawerSpec
type DrawerSwipe = base.DrawerSwipe
type Extra = base.Extra
type Field = base.Field
type FieldAddons = base.FieldAddons
type FocusAxis = base.FocusAxis
type FocusOrder = base.FocusOrder
type FormFieldState = base.FormFieldState
type Frame = base.Frame
type Handlers = base.Handlers
type Host = base.Host
type IconHover = base.IconHover
type Kind = base.Kind
type Layout = base.Layout
type LayoutContext = base.LayoutContext
type ListAlign = base.ListAlign
type ListRow = base.ListRow

// TextLink is a run of a Text, Paragraph or Wrap that is a link; see Box.Links.
type TextLink = base.TextLink
type ListState = base.ListState
type Look = base.Look
type MenuEntry = base.MenuEntry
type MenuItem = base.MenuItem
type MenuItemParts = base.MenuItemParts
type MenuItems = base.MenuItems
type MenuRow = base.MenuRow
type MenuRowKind = base.MenuRowKind
type ModalSpec = base.ModalSpec
type Node = base.Node
type OverflowWrap = base.OverflowWrap
type OverlaySpec = base.OverlaySpec
type Page = base.Page
type PageConfig = base.PageConfig
type PaginationDecl = base.PaginationDecl
type PaginationItem = base.PaginationItem
type PaginationKind = base.PaginationKind
type Place = base.Place
type PopoverDecl = base.PopoverDecl
type PopoverSpec = base.PopoverSpec
type ScrollState = base.ScrollState

// RangeSliderState is the two values and range of a RangeSlider.
type RangeSliderState = base.RangeSliderState

// ScrollAreaGeometry is the complete deterministic layout of one scroll area:
// its viewport, translated content, tracks, thumbs and corner.
type ScrollAreaGeometry = base.ScrollAreaGeometry

// ScrollAreaLayout is how those bars are laid out, for LayoutScrollArea.
type ScrollAreaLayout = base.ScrollAreaLayout
type SelectDecl = base.SelectDecl
type SelectState = base.SelectState
type Selection = base.Selection
type SliderDecl = base.SliderDecl
type SliderState = base.SliderState
type SplitButtonDecl = base.SplitButtonDecl
type SplitButtonSpec = base.SplitButtonSpec
type SplitDecl = base.SplitDecl
type SplitterState = base.SplitterState
type Styles = base.Styles
type TableDecl = base.TableDecl
type TableRows = base.TableRows
type TableSource = base.TableSource
type TableSpec = base.TableSpec
type TableState = base.TableState
type TabsDecl = base.TabsDecl
type TextValue = base.TextValue
type ToastID = base.ToastID
type ToastKind = base.ToastKind
type ToastPosition = base.ToastPosition
type ToastConfig = base.ToastConfig
type Toaster = base.Toaster

// Action is one thing an application can do, defined once and offered by a
// button, a menu item and a shortcut. See base.Action.
type Action = base.Action

// ActionKey is an action's shortcut: modifiers and a key as Shortcut takes them.
type ActionKey = base.ActionKey

// Key names the next element by key: a row of a list, so it and what is in it
// keep their names, focus and state as rows come, go and move.
func Key(key string) { base.Key(key) }

// KeyInt is Key for a number, a record's ID.
func KeyInt(key int) { base.KeyInt(key) }

// Part names the next element by a word of the program.
func Part(Name string) { base.Part(Name) }

// After runs fn after the paint that delivers a click or a pointer event, then
// repaints.
func After(fn func()) { base.After(fn) }

// PageTheme is the page's theme. Read it; do not keep it.
func PageTheme() *Theme { return base.PageTheme() }

// PageBounds is the rectangle the page is laid out in, as the window gave it.
func PageBounds() Rect { return base.PageBounds() }

// TitlebarInsets is how much of the titlebar strip the window buttons cover.
func TitlebarInsets() (leading, trailing float32) { return base.TitlebarInsets() }

// Canvas is the page's canvas, for measuring text or reading pointer state.
func Canvas() *gfx.Canvas { return base.Canvas() }

// SizeClass is the window size class the page's width is in.
func SizeClass() Breakpoint { return base.SizeClass() }

// AtLeast reports whether the page is at least as wide as bp.
func AtLeast(bp Breakpoint) bool { return base.AtLeast(bp) }

// CurrentPage is the page being declared or painted on this thread.
func CurrentPage() *Page { return base.CurrentPage() }

// CurrentFrame is the frame of the page being declared or painted on this
// thread, for the layer above the engine.
func CurrentFrame() *Frame { return base.CurrentFrame() }

// Var is a value the engine tracks: a scope that reads one is declared again
// when it changes. See base.Var.
type Var[T any] = base.Var[T]

// Computed is a value derived from tracked values with an equality gate; see
// base.Computed and Derived.
type Computed[T comparable] = base.Computed[T]
type TooltipSide = base.TooltipSide
type TreeDrop = base.TreeDrop

type TreeHighlight = base.TreeHighlight
type TreeMove = base.TreeMove
type TreeNode = base.TreeNode
type TreeRow = base.TreeRow
type TreeState = base.TreeState
type View = base.View
type Widgets = base.Widgets

const (
	Auto               = base.Auto
	AxisX              = base.AxisX
	AxisY              = base.AxisY
	CaptionGap         = base.CaptionGap
	Center             = base.Center
	DimAuto            = base.DimAuto
	DimPx              = base.DimPx
	DrawerBottom       = base.DrawerBottom
	DrawerLeft         = base.DrawerLeft
	DrawerTop          = base.DrawerTop
	End                = base.End
	FlagChecked        = base.FlagChecked
	FlagDialog         = base.FlagDialog
	FlagDisabled       = base.FlagDisabled
	FlagHasColor       = base.FlagHasColor
	FlagInvalid        = base.FlagInvalid
	FlagMixed          = base.FlagMixed
	FlagMono           = base.FlagMono
	FlagPopover        = base.FlagPopover
	FlagSmall          = base.FlagSmall
	FlagThemed         = base.FlagThemed
	IndeterminateShare = base.IndeterminateShare
	KindBadge          = base.KindBadge
	KindButton         = base.KindButton
	KindCheckbox       = base.KindCheckbox
	KindInput          = base.KindInput
	KindPagination     = base.KindPagination
	KindProgress       = base.KindProgress
	KindSegmented      = base.KindSegmented
	KindSelect         = base.KindSelect
	KindSlider         = base.KindSlider
	KindSpinner        = base.KindSpinner
	KindSplitButton    = base.KindSplitButton
	KindSplitter       = base.KindSplitter
	KindSwitch         = base.KindSwitch
	KindTable          = base.KindTable
	KindTabs           = base.KindTabs
	KindTextarea       = base.KindTextarea
	MenuBar            = base.MenuBar
	MenuBeside         = base.MenuBeside
	MenuDismiss        = base.MenuDismiss
	MenuFocus          = base.MenuFocus
	MenuRowContent     = base.MenuRowContent
	MenuRowItem        = base.MenuRowItem
	MenuRowLabel       = base.MenuRowLabel
	MenuRowSeparator   = base.MenuRowSeparator
	MenuRowsPart       = base.MenuRowsPart
	PKToaster          = base.PKToaster
	ProgressHeight     = base.ProgressHeight
	ProgressWidth      = base.ProgressWidth
	ProgressRing       = base.ProgressRing
	ScrollbarLinger    = base.ScrollbarLinger
	SpinnerStep        = base.SpinnerStep
	TabIndicator       = base.TabIndicator
	ToastAction        = base.ToastAction
	ToastClose         = base.ToastClose
	ToastError         = base.ToastError
	ToastInfo          = base.ToastInfo
	ToastLayer         = base.ToastLayer
	ToastLoading       = base.ToastLoading
	ToastSuccess       = base.ToastSuccess
	ToastWarning       = base.ToastWarning
	TooltipLayer       = base.TooltipLayer
)

var stack = base.Stack

type DrawerDecl = base.DrawerDeclaration

const (
	MenuRowPageContent  = base.MenuRowPageContent
	SlotScrollbarFade   = base.SlotScrollbarFade
	KindInputGroup      = base.KindInputGroup
	SplitButtonTrigger  = base.SplitButtonTrigger
	IndeterminatePeriod = base.IndeterminatePeriod
)

var (
	PopoverFocusAskFor = base.PopoverFocusAskFor
	ClockEpoch         = base.ClockEpoch
)
