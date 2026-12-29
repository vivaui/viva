package base

// One way to declare a window: an application's page and a component are both
// plain functions, so a component of an application's own reads like the ones
// Viva ships.
//
//	func (m *model) page() {
//		ui.Column().Fill().Pad(24).Gap(12).Children(func() {
//			ui.TextField(&m.name, "Name", "")
//			ui.Switch(&m.sync, "Sync")
//			for i := range m.hosts {
//				h := &m.hosts[i]
//				ui.KeyInt(h.ID)
//				ui.Row().Children(func() {
//					ui.Checkbox(&h.Done, h.Name)
//					if ui.Button("Delete").Clicked() { ui.After(func() { m.remove(h.ID) }) }
//				})
//			}
//		})
//	}
//
//	desktop.Run(app.Config{Title: "Hosts", Width: 480, Height: 360}, ui.PageConfig{View: m.page})
//
// Identity has one rule a user needs: an element is named by its place among the
// elements of its kind in its parent, and a Key names a row, so that the row and
// what is in it keep their focus and state as rows come, go and move. A control
// bound to a value keeps its name while the value moves (a field appearing above
// a password field does not take its typing), and a copy bound in every paint
// works as its place does. Names are exact paths in a gfx.Tree, such as
// "page/~k0/#0", which the headless driver and the logs print.
//
// The engine underneath is not part of the application model: a page does not
// expose it, and the frame and view types are unexported. A component is a
// function; a preview draws a Page.

import (
	"context"
	"fmt"
	"sync/atomic"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/window"
)

// The contexts in effect on this thread: of the page that is declaring, and of
// the page that is declaring or painting. They are set for those phases only
// (see paintOnce), and are the one state outside a page the engine keeps: what
// a declaration names its elements in once no context is passed to it.
var declaringCtx, paintingCtx *declCtx

// current returns the declaration context of the page being declared on this
// thread. An element declared outside a page's declaration has no context to
// belong to, and panics here, where it is made.
func current() *declCtx {
	if c := declaringCtx; c != nil {
		return c
	}
	panic("ui: an element was declared outside a page's declaration: " +
		"elements exist only while the page's view declares them, not in a Draw callback or after End")
}

// pageCtx returns the context of the page being declared or painted on this
// thread: what a read of the page's theme, bounds or canvas needs. It panics
// outside both.
func pageCtx() *declCtx {
	c := declaringCtx
	if c == nil {
		c = paintingCtx
	}
	if c == nil {
		panic("ui: the page's theme, bounds and canvas were read outside its declaration or paint")
	}
	return c
}

// Key names the next element by key: a row of a list, so it and what is in it
// keep their names, focus and state as rows come, go and move. Keys are unique
// among their siblings in a paint.
//
//	ui.Key(host.ID)
//	ui.Row().Children(...)
//
// routeScopes is what a route declared now belongs to: the scopes being
// declared, or the page's root scope when none is. The root is a scope too: it
// keeps its routes and the checks that tell they changed, as a Memo does.
func (p *Page) routeScopes() []*memoEntry {
	if len(p.recording) != 0 {
		return p.recording
	}
	if p.rootRecording == nil {
		p.rootRecording = []*memoEntry{&p.rootScope}
	}
	return p.rootRecording
}

// beginRootPaint clears what a scope's paint hook clears before it paints, for
// the root scope: the lists its painters fill.
func (p *Page) beginRootPaint() {
	root := &p.rootScope
	if scope := root.scrollScope(); scope != nil {
		clear(scope.routes)
		scope.routes = scope.routes[:0]
	}
	if scope := root.dragScope(); scope != nil {
		clear(scope.painted)
		scope.painted = scope.painted[:0]
	}
	if scope := root.tableScope(); scope != nil {
		clear(scope.routes)
		scope.routes = scope.routes[:0]
		scope.next = 0
	}
}

// rootKeepsState records that the page's root itself declares something that
// keeps state. A paint that replays the page runs none of the checks that tell
// such state changed, so a page whose root keeps state is declared every paint.
func (p *Page) rootKeepsState() {
	if len(p.recording) == 0 {
		p.rootStateful = true
	}
}

func Key(key string) { current().key(key) }

// KeyInt is Key for a number, a record's ID.
func KeyInt(key int) { current().keyInt(key) }

// Part names the next element by a word of the program: the parts of a component
// (its trigger, its list), which a test can address by that word.
//
// Key, KeyInt and Part name a container or a control. Text, Textf, Paragraph,
// Wrap, Icon, Image, Spacer, Divider and Spinner have no identity and take no
// name: a dev build stops on one given a name, a release build drops it, and
// viva vet reports it (named-leaf). Name the row around them instead.
func Part(Name string) { current().part(Name) }

// After runs fn after the paint that delivers a click or a pointer event (a drop),
// outside any paint, then repaints: for a handler that changes the list being
// declared.
func After(fn func()) {
	c := pageCtx()
	page := c.page
	c.after(func() {
		page.rootScope.dirty = true
		fn()
	})
}

// PageTheme is the page's theme. Read it; do not keep it.
func PageTheme() *Theme { return &pageCtx().f.Palette }

// PageBounds is the rectangle the page is laid out in, as the window gave it.
func PageBounds() Rect { return pageCtx().f.Bounds() }

// TitlebarInsets is how much of the titlebar strip the window buttons cover, at
// its leading and trailing ends: zero for a system titlebar and in full screen.
// A page that draws a WindowCustomTitlebar keeps its strip's content clear of it.
func TitlebarInsets() (leading, trailing float32) { return pageCtx().f.Surface.TitlebarInsets() }

// Canvas is the page's canvas, for measuring text or components before declaring
// them and for reading pointer/focus state. Declare elements and paint through
// Draw; do not paint from here.
func Canvas() *gfx.Canvas { return pageCtx().f.Canvas() }

// CurrentPage is the page being declared or painted on this thread.
func CurrentPage() *Page { return pageCtx().page }

// CurrentFrame is the frame of the page being declared or painted on this
// thread, for the layer above the engine.
func CurrentFrame() *Frame { return pageCtx().f }

// declCtx is the declaration context of a Page: what current() returns while the
// page declares. It is valid only then; a *Page lives across paints, and the Boxes
// of one paint do not.
type declCtx struct {
	page *Page
	f    *Frame
	// next names the next element instead of its place: a Key, an index or a part.
	Next       protoName
	nextSet    bool
	freshMemos bool // a failed ancestor cache must declare its whole subtree on retry
	// nextAt is how many elements the frame held when Next was set: the element
	// added at that index is the one Next names, and one added after it while
	// Next is still unused means the named element had no identity to take it.
	nextAt   int32
	stateSeq map[stateName]uint32 // reset each paint: the States of each name asked for in each scope
}

type protoName struct {
	key    keyKey
	part   string
	index  int
	kindOf uint8 // 1 key, 2 part, 3 index
}

// Key names the next element by key: a row of a list, so it and what is in it keep
// their names, focus and state as rows come, go and move. Keys are unique among
// their siblings in a paint.
func (c *declCtx) key(key string) *declCtx {
	c.Next, c.nextSet = protoName{key: keyKey{Text: key, isText: true}, kindOf: 1}, true
	c.nextAt = int32(len(c.f.Nodes))
	return c
}

// KeyInt is Key for a number, a record's ID.
func (c *declCtx) keyInt(key int) *declCtx {
	c.Next, c.nextSet = protoName{key: keyKey{number: key}, kindOf: 1}, true
	c.nextAt = int32(len(c.f.Nodes))
	return c
}

// Part names the next element by a word of the program: the parts of a component
// (its trigger, its list), which a test can address by that word.
//
// Key, KeyInt and Part name a container or a control. Text, Textf, Paragraph,
// Wrap, Icon, Image, Spacer, Divider and Spinner have no identity and take no
// name: a dev build stops on one given a name, a release build drops it, and
// viva vet reports it (named-leaf). Name the row around them instead.
func (c *declCtx) part(Name string) *declCtx {
	checkName("Part", Name)
	c.Next, c.nextSet = protoName{part: Name, kindOf: 2}, true
	c.nextAt = int32(len(c.f.Nodes))
	return c
}

// After runs fn after the paint that delivers a click or a pointer event (a drop),
// outside any paint, then repaints: for a handler that changes the list being
// declared.
func (c *declCtx) after(fn func()) {
	if c.f.Surface != nil {
		c.f.Surface.AfterPaint(fn)
	}
}

// ID is the identity of a control of the application's own declared next (one
// made with the frame, or a recipe taking an ID): named by its number among such
// controls in the container being filled, or by the Key or Part set before it.
func ID() gfx.ID {
	c := current()
	return c.page.ControlID(pkCustom)
}

// Theme is the page's theme. Read it; do not keep it.
func (c *declCtx) theme() *Theme { return &c.f.Palette }

// Bounds is the rectangle the page is laid out in, as the window gave it.
func (c *declCtx) bounds() Rect { return c.f.Bounds() }

// TitlebarInsets is how much of the titlebar strip the window buttons cover, at
// its leading and trailing ends: zero for a system titlebar and in full screen.
// A page that draws a WindowCustomTitlebar keeps its strip's content clear of it.
func (c *declCtx) titlebarInsets() (leading, trailing float32) { return c.f.Surface.TitlebarInsets() }

// Canvas is the page's canvas, for measuring text or components before declaring
// them and for reading pointer/focus state. Declare elements and paint
// through Draw; do not paint from here.
func (c *declCtx) canvas() *gfx.Canvas { return c.f.Canvas() }

// PopupLayer raises the popups the page declares (menus, combobox lists,
// dialogs) to layer, as frame.PopupLayer does for a frame's popups: a widget's
// popup uses the higher of its own layer plus two and this one.
func PopupLayer(layer uint16) {
	c := current()
	c.f.PopupLayer(layer)
}

// element kinds, numbered apart in each parent.
const (
	pkContainer uint8 = iota
	pkButton
	pkCheckbox
	pkSwitch
	pkChoice
	pkField
	pkPopover
	pkModal
	pkMemo
	pkTabs
	pkSelect
	pkSlider
	pkSplitter
	pkTable
	pkCustom
	pkControl
	pkArea
	pkShortcut
	pkMenu
	pkCombobox
	PKToaster
	pkDrawer
	pkTree
	pkToggle
	pkRadio
	pkTab
	pkList
	pkDisclosure
	pkProgress
	pkAlertDialog
	pkTextSelection
	pkEach
	pkLinks
	pkKinds
)

// protoScope is what a page keeps for one scope between paints: its rows' keys and
// its buttons' labels for the guard.
type protoScope struct {
	epoch     uint32
	keySub    gfx.Scope
	keys      slotPool
	labels    []string
	ids       []gfx.ID // the identity of each of labels, in the same order
	prev      []string
	prevEpoch uint32
}

// nameUse is what a page knows of a name it gave a bound value: the paint it was
// last handed out in, and, for a place's name, when the value holding it was born.
type nameUse struct {
	seen, born uint32
	owner      *identityOwner
}

type protoBound struct {
	ID          gfx.ID
	born, epoch uint32
	positional  bool
	owner       *identityOwner
}

// PageConfig says how a Page paints.
type PageConfig struct {
	// View declares the page. It is what Paint draws.
	View func()
	// OnRetry runs when a paint is taken back and drawn again because a Memo
	// could not reuse its previous paint or a container query changed.
	OnRetry func()
	// Tree is the identity tree the page names its elements in. Nil takes the one
	// of the app.Config given to Configure, or else one of the page's own. A window
	// that paints more than one Page gives each its Tree and a Root of its own.
	Tree *gfx.Tree
	// Root is the name of the page's top scope in Tree, "page" when empty.
	Root string
	// Theme is what the page is painted with. Nil takes the light or dark theme
	// following the system's appearance when the page first paints a window (Paint);
	// a page that only Draws into a region another paint owns takes the light one.
	Theme *Theme
	// FollowSystemTheme, with a nil Theme, watches the system's appearance and
	// repaints in the other theme when it switches (app.WatchSystemAppearance). It
	// is off by default: watching costs a listener on some desktops.
	FollowSystemTheme bool
	// Appearance reports the system's appearance, for FollowSystemTheme. Nil is
	// the light theme; the facade sets it from the platform.
	Appearance func() window.Appearance
	// Background is the color Paint fills the window with, the theme's Background
	// when nil. Draw fills nothing.
	Background *Color
	// ScrollbarSize is the thickness of the scrollbars the page declares with
	// Scrollbars and of self-scrolling Tables, unless a bar sets its own; zero
	// keeps the thin hover default. It is the page's one place for the weight its
	// bars share.
	ScrollbarSize float32
	// BarStyle is the geometry of the scrollbars every scroll area of this page draws, so
	// lists, trees and tables share one look without repeating Bars on each. Zero fields
	// keep Viva's defaults; a ScrollbarSize on the page or on one bar still wins.
	BarStyle ScrollBarStyle
	// EllipsisTooltips shows the complete value of text shortened with an
	// ellipsis in a tooltip while the pointer rests on it: a Text cut by Ellipsis
	// or MaxLines, and the labels components shorten themselves, such as Table
	// cells, Select values and menu items. It is off by default, which paints
	// such text as before; Box.EllipsisTooltip turns it on or off for part of the
	// page. The tooltip opens below the text, or beside the side
	// Box.EllipsisTooltipOn gives. Over the text, this tooltip takes the place of
	// the Tooltip of the element the text is in. Only the pointer shows it, not
	// keyboard focus; it is not in the accessibility tree, where a control keeps
	// its complete name and value whatever its drawing shortens.
	EllipsisTooltips bool
	// Invalidator wakes the window the page is drawn in when an Effect of the page
	// finishes. Configure uses it instead of the app.Config's; a page the application
	// draws into a window of its own (Draw, not Paint) needs it, since only Config
	// would otherwise supply one. The interface lets a page depend on the window
	// contract rather than on the platform loop.
	Invalidator window.Invalidator
	// MemoCheck makes every Memo of this page declare its part and panic where a
	// copy of the last paint would have differed, as MemoCheck(true) does for every
	// page. It is for tests.
	MemoCheck bool
	// Styles replaces the recipes the page's styled controls paint with; nil uses
	// the theme's. See Styles. It is for an application with a look of its own
	// that keeps using Button, Checkbox, Switch, Input and Textarea rather than
	// their Bases, and it does not affect a control given a look of its own.
	Styles *Styles
	// EditMenu points at the words of the menu a TextField or TextArea opens on a
	// secondary press, as Theme points at the colors: the application changes them
	// when its language does. Nil, and a label left empty, are English.
	EditMenu *EditMenuLabels
	// OnClipboardError handles a failed clipboard action from a page menu.
	OnClipboardError func(error)
	// CanvasMenus keeps the menu of a TextField or TextArea the page's own, drawn
	// in the window, where the platform would show the system's.
	CanvasMenus bool
}

// Page is a window's declaration: one tree for the whole window. A Page lives
// across paints, as its Box and frame values do not.
type Page struct {
	config     PageConfig
	checkMemos bool
	tree       *gfx.Tree
	root       gfx.Scope
	View       View
	ctx        declCtx
	Palette    Theme
	themeSet   bool
	themeEpoch uint32
	themed     bool
	window     bool        // the page paints a window of its own, and so asks the system for its look
	stale      atomic.Bool // the system appearance changed since the theme was chosen
	epoch      uint32
	unswept    bool // the last declaration was a click's alone and swept nothing

	clipboardEdit *pendingClipboardEdit

	effects       []effectState      // the Effects of the last paint, which their work belongs to
	effectContext context.Context    // what their runs derive from; cancelled when the page closes
	effectCancel  context.CancelFunc // cancels effectContext
	invalidator   window.Invalidator // wakes the window when work finishes, when the page has one
	clipboard     window.Clipboard   // the system's text clipboard, when the host offers it
	threadOf      func() int64       // the host's ThreadID, which the window thread is checked by
	drawing       int                // Draw is running: what reads a tracked value runs on the window thread

	scopes              []*protoScope     // by scope: Scopes are dense indexes into the Tree
	Nodes               []protoNode       // each container of the frame, by node index
	mixedCounts         [][pkKinds]uint32 // scratch for containers naming more than one kind
	nodeTail            int
	keys                map[keyKey]keyEntry
	intKeys             map[intKey]keyEntry
	Bound               map[boundKey]protoBound
	names               map[gfx.ID]nameUse // the names bound values were given
	fresh               slotPool
	freshAt             gfx.Scope
	kindName            [pkKinds]gfx.Name
	keyName             gfx.Name
	menuName            gfx.Name // the place of a ContextMenu inside its target (contextMenu)
	held                [2]armedButton
	States              map[protoStateKey]protoState
	identities          identityOwner
	identityDirty       []*identityOwner
	identityExpiry      [3][]identityExpiry
	identityWork        identityWork
	memoRoots           memoList
	detachedRoots       int
	modalRoutes         map[gfx.Scope]*modalRoute
	modalPeak           int
	drawerRoutes        map[gfx.Scope]*drawerRoute
	drawerPeak          int
	alertRoutes         map[gfx.Scope]*alertRoute
	alertPeak           int
	dialogRoutes        map[gfx.ID]*dialogRoute
	dialogPeak          int
	dialogPending       []*dialogRoute
	menuDeclarations    map[gfx.Scope]*menuDeclaration
	menuDeclarationPeak int
	layoutAnchors       []*layoutAnchor
	anchorNames         map[gfx.ID]*layoutAnchor
	anchorNamePeak      int
	popupAnchors        map[int32]*layoutAnchor
	popupAnchorPeak     int
	popoverRoutes       map[gfx.Scope]*popoverRoute
	popoverPeak         int
	directPopovers      []directPopover
	anchorWatches       []anchorWatch
	toastRoutes         map[gfx.Scope]*toastRoute
	toastPeak           int
	pickers             []*pickerRoute // the ColorPickers of the last paint
	replayRetention     *gfx.PreviousRetention
	fields              []*fieldEntry
	fieldRoutes         map[gfx.ID]*fieldEntry
	fieldPeak           int
	focusFields         map[any]any
	focusPeak           int
	focusPaint          []focusState
	texts               map[gfx.ID]*boundText // the Fields of the TextFields bound to strings
	textPeak            int
	controls            map[gfx.ID]controlEntry // the Controls owned by declaration scopes
	controlPeak         int
	claims              []gfx.ID          // the Controls whose Handlers claim parts, oldest first
	shortcuts           *shortcutRegistry // the Shortcuts owned by declaration scopes
	menus               []*MenuItems      // the open Menus of the last paint
	rovers              []*rover          // the Choices and Tabs of the last paint
	rovingRoutes        map[gfx.Scope]*rover
	rovingPeak          int
	sliders             []*SliderState        // the Sliders of the last paint
	groups              []focusGroup          // the FocusGroups of the last paint
	groupIDs            []gfx.ID              // their members, in order
	groupStops          map[gfx.ID]*groupStop // scope-owned group routes and their last Tab stop
	groupPeak           int
	dragRoutes          map[dragRouteKey]*dragRoute
	dragPeak            int
	contexts            []contextTarget  // the ContextMenus of the last paint, which Shift+F10 opens
	editMenusFn         func(*Page)      // installed by the first field with an edit menu, including memoized fields
	editFocus           gfx.ID           // the field whose edit menu item was chosen, which takes the keyboard in the next paint
	combos              []*ComboState    // the Comboboxes of the last paint
	trees               []*TreeState     // the Trees of the last paint
	drags               []*DragState     // the DragStates of the last paint
	drag                *DragState       // the one following a press, if any
	fileDrops           []*FileDropState // the areas of the last paint that take files from the system
	listStates          []*ListState     // the Lists of the last paint
	splitters           []*SplitterState // the Splitters of the last paint
	tables              []tableRoute     // the Tables of the last paint, for the wheel and keys under the pointer
	pointer             gfx.Point        // where the pointer was at the last pointer event
	pointerIn           bool             // a pointer event put it there, and no exit has taken it away
	hoverArea           gfx.ID           // the scroll area or self-scrolling table the pointer is on
	hoverText           gfx.HoverHint    // the hint under the pointer at the last paint or pointer event; changes wake a page even when text has no pointer target
	pointerDown         bool
	pinchRoute          pinchRoute
	pinchControl        gfx.ID
	pinchHandlers       *Handlers
	pinchTarget         gfx.ID
	pinchLast           gfx.PinchEvent
	selects             []*SelectState // the Selects of the last paint, which Wheel scrolls
	labels              []string       // scratch for Choice's labels
	memos               map[gfx.ID]*memoEntry
	memoBoxes           []memoBox
	memoCaptures        []*memoCapture
	sparePaint          *memoPaintSlot
	recycledPaint       *memoPaintSlot
	copied              []*memoEntry // the parts the last paint copied, in paint order
	// declareShown says the pointer came over a part the last declaration
	// copied: this one declares the parts near the view that take the pointer.
	declareShown  bool
	memoChecks    []memoCheckOf
	menuPaints    []*MenuItems               // the Menu popups this paint compares, in declaration order
	menuRetained  bool                       // a Menu declared now is one a scope holds, with its own declaration root
	openCombos    []*comboRoute              // the Comboboxes whose list was open when the page was last declared
	menuCompare   bool                       // a Menu declared now is one MemoCheck compares with its last paint
	checkFocus    map[*memoEntry]*checkFocus // MemoCheck only: the one-shot focus requests of each scope
	rootSpan      gfx.Span                   // what the last declaration painted, all of it
	quiet         bool                       // the last declaration may be replayed as it is
	tracked       bool                       // a scope of the page read a tracked value
	rootStateful  bool                       // the root itself declares something that keeps state
	rootRecording []*memoEntry               // the root scope alone, as the scopes a route belongs to
	rootReplays   int                        // the paints that replayed the page, for tests
	// rootScope is the page's view as a scope: what it reads outside any Memo.
	// reader is the derived value being computed, suspended stops reads from
	// being recorded, and declaring says a declaration is open. thread is the
	// thread that paints the page, which is the only one tracked values are
	// read and written on.
	rootScope     memoEntry
	reader        varReader
	suspended     int
	declaring     bool
	closed        bool
	closers       []func() // what OnClose asked to run when the page closes
	thread        int64
	staleDeriveds []*derivedCore
	// kept is what the last declaration leaves for the paints that do not
	// declare, and inputs counts the events the page's handlers took (reuse.go).
	kept         keptDeclaration
	revealed     gfx.ID // the focus the last paint had: a new one is scrolled into view
	peaks        shrinkPeaks
	recent       shrinkPeaks // the peaks of the window of quiet paints under way
	quietPaints  int         // the quiet paints of that window
	inputs       uint64
	recording    []*memoEntry // the Memos being declared, outermost first
	paintingMemo *memoEntry   // the Memo whose Draw callbacks are running
	retry        bool         // a Memo's copy failed, or a container query was answered wrong: the paint is done again
	// containers are this paint's Containers, answers the container queries
	// asked of them, and containerWidths the Containers' widths at the last
	// layout, which the queries read (responsive.go).
	containers, containerWidths []containerWidth
	answers                     []containerAnswer
	overlay                     bool // the last paint declared an open Popover, Modal, Menu or Select
	lists                       []listDecl
	listRows                    []int32 // the row containers of this paint's Lists

	baseText     window.TextInputProvider
	baseScroll   func(gfx.ScrollEvent) gfx.EventResult
	basePinch    func(gfx.PinchEvent) gfx.EventResult
	baseKey      func(gfx.KeyEvent) gfx.EventResult
	basePointer  func(gfx.PointerEvent) gfx.EventResult
	baseShortcut func(gfx.KeyEvent) gfx.EventResult
	baseFileDrop func(gfx.FileDropEvent) gfx.EventResult
	// keyRoute, pointerRoute, areaKey and shortcutRoute are set by the first
	// Control, TextArea or Shortcut a page declares, so a page without them does
	// not link what routes their input.
	keyRoute      func(*Page, gfx.KeyEvent) (gfx.EventResult, bool)
	fieldKeyRoute func(*Page, gfx.KeyEvent) (gfx.EventResult, bool) // the focused field's Box.OnKey
	pointerRoute  func(*Page, gfx.PointerEvent) (gfx.EventResult, bool)
	areaKey       func(*Field, gfx.KeyEvent) gfx.EventResult
	shortcutRoute func(*Page, gfx.KeyEvent) (gfx.EventResult, bool)
	// pointerShortcutRoute is set by the first mouse button's Shortcut.
	pointerShortcutRoute func(*Page, gfx.PointerEvent) (gfx.EventResult, bool)
	menuRoute            func(*Page, gfx.KeyEvent) (gfx.EventResult, bool)
	roveRoute            func(*Page, gfx.KeyEvent) (gfx.EventResult, bool) // arrow keys in a Choice or Tabs
	groupRoute           func(*Page, gfx.KeyEvent) (gfx.EventResult, bool) // arrow keys in a FocusGroup
	sliderRoute          func(*Page, gfx.KeyEvent) (gfx.EventResult, bool) // the keys of a Slider
	splitRoute           func(*Page, gfx.KeyEvent) (gfx.EventResult, bool) // the keys of a Splitter
	tableKeyRoute        func(*Page, gfx.KeyEvent) (gfx.EventResult, bool) // moves the selection of a Table
	selectRoute          func(*Page, gfx.KeyEvent) (gfx.EventResult, bool) // opens and moves the list of a Select
	comboRoute           func(*Page, gfx.KeyEvent) (gfx.EventResult, bool)
	treeRoute            func(*Page, gfx.KeyEvent) (gfx.EventResult, bool)
	listRoute            func(*Page, gfx.KeyEvent) (gfx.EventResult, bool) // moves and chooses rows of a List
	wheelXRoute          func(*Page, gfx.ScrollEvent) (moved, only bool)   // the sideways wheel of a List with RowWidth
	typeRoute            func(*Page, gfx.KeyEvent) (gfx.EventResult, bool) // a Tree's typeahead, from OnShortcut
	wheelRoute           func(*Page, gfx.ScrollEvent) (gfx.EventResult, bool)
	textRoute            func(*Page, gfx.ID) *window.TextInput
}

// protoNode is a container of the frame: where it is named (in the container at
// parentNode, or in parentScope for a keyed row), how many elements of each kind it
// has, and the scope its name makes, made only once something needs it.
type protoNode struct {
	parentNode  int32
	parentScope gfx.Scope
	Name        gfx.Name
	scope       gfx.Scope
	// Most nodes name no children or just one kind of child. Only
	// mixed scopes need an independent counter for every kind.
	counts *[pkKinds]uint32
	count  uint32
	kind   uint8
	named  bool
}

// place is where an element is named: in a container, by a name.
type Place struct {
	Node  int32
	scope gfx.Scope // set when known: a keyed or named element's
	Name  gfx.Name
}

// intKey is a KeyInt row: compared without a string.
type intKey struct {
	Parent gfx.Scope
	number int
}

// stateName is a State's name in a scope; protoStateKey adds which of that name it
// is, for a component declared twice in one container.
type stateName struct {
	scope gfx.Scope
	Name  string
	// typ is a nil *T: two States of one name and different types are two
	// states, not one that each paint would reset to the other's type.
	typ any
}

type protoStateKey struct {
	stateName
	n uint32
}

type protoState struct {
	Value any
	epoch uint32
	owner *identityOwner
}

// NewPage makes the Page a window keeps. Give its Config to the window, or call
// Draw from a paint of your own to put the page in a region of it.
func NewPage(config PageConfig) *Page {
	if config.Root != "" {
		checkName("PageConfig.Root", config.Root)
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Page{config: config, checkMemos: config.MemoCheck, effectContext: ctx, effectCancel: cancel, invalidator: config.Invalidator}
}

func (p *Page) init(tree *gfx.Tree) {
	if p.tree != nil {
		return
	}
	switch {
	case p.config.Tree != nil:
		p.tree = p.config.Tree
	case tree != nil:
		p.tree = tree
	default:
		p.tree = new(gfx.Tree)
	}
	root := p.config.Root
	if root == "" {
		root = "page"
	}
	p.root = p.tree.Feature(root)
	for kind := range pkKinds {
		p.kindName[kind] = p.tree.Name(fmt.Sprintf("~k%d", kind))
	}
	p.keyName = p.tree.Name("~key")
	p.menuName = p.tree.Name("~menu")
	p.freshAt = p.tree.Sub(p.root, p.tree.Name("~new"))
	p.keys = map[keyKey]keyEntry{}
	p.intKeys = map[intKey]keyEntry{}
	p.Bound = map[boundKey]protoBound{}
	p.names = map[gfx.ID]nameUse{}
	p.memos = map[gfx.ID]*memoEntry{}
	p.States = map[protoStateKey]protoState{}
	p.ctx.stateSeq = map[stateName]uint32{}
	p.epoch = 1
}

// owns reports whether id is one the page named: one of its controls, or what
// its Popovers and Modals report a dismissal with.
func (p *Page) owns(ID gfx.ID) bool {
	return p.tree != nil && !ID.IsZero() && p.tree.Within(ID.Scope(), p.root)
}

// routeKey gives a key to the focused field's OnKey handler, then to the Combobox
// it is typed in or the open Menu it moves in, else the Shortcut it presses, else
// the Control or TextArea it is for.
func (p *Page) RouteKey(event gfx.KeyEvent) (gfx.EventResult, bool) {
	if p.fieldKeyRoute != nil {
		if result, ok := p.fieldKeyRoute(p, event); ok {
			return result, true
		}
	}
	if p.comboRoute != nil {
		if result, ok := p.comboRoute(p, event); ok {
			return result, true
		}
	}
	if p.treeRoute != nil {
		if result, ok := p.treeRoute(p, event); ok {
			return result, true
		}
	}
	if p.listRoute != nil {
		if result, ok := p.listRoute(p, event); ok {
			return result, true
		}
	}
	if p.menuRoute != nil {
		if result, ok := p.menuRoute(p, event); ok {
			return result, true
		}
	}
	if p.roveRoute != nil {
		if result, ok := p.roveRoute(p, event); ok {
			return result, true
		}
	}
	if p.splitRoute != nil {
		if result, ok := p.splitRoute(p, event); ok {
			return result, true
		}
	}
	if p.tableKeyRoute != nil {
		if result, ok := p.tableKeyRoute(p, event); ok {
			return result, true
		}
	}
	if p.sliderRoute != nil {
		if result, ok := p.sliderRoute(p, event); ok {
			return result, true
		}
	}
	if p.selectRoute != nil {
		if result, ok := p.selectRoute(p, event); ok {
			return result, true
		}
	}
	if p.shortcutRoute != nil {
		if result, ok := p.shortcutRoute(p, event); ok {
			return result, true
		}
	}
	if h := p.controlOf(event.Target); h != nil && h.Key != nil {
		return h.Key(event), true
	}
	if p.areaKey != nil {
		if entry := p.liveField(event.Target); entry != nil {
			if result := p.areaKey(entry.field, event); result.Handled {
				return result, true
			}
		}
	}
	if p.groupRoute != nil {
		if result, ok := p.groupRoute(p, event); ok {
			return result, true
		}
	}
	return gfx.EventResult{}, false
}

// fieldKey gives a key to the handler Box.OnKey put on the focused field. Keys
// that type text stay with the text system, so a handler cannot take typing away,
// and a key it leaves unhandled goes on to the page's other routes.
func (p *Page) FieldKey(event gfx.KeyEvent) (gfx.EventResult, bool) {
	if event.Release || event.Text != "" || event.Key == gfx.KeyUnknown ||
		event.Key == gfx.KeySpace || event.Key.IsModifier() {
		return gfx.EventResult{}, false
	}
	if entry := p.liveField(event.Target); entry != nil && entry.key != nil {
		if result := entry.key(event); result.Handled {
			return result, true
		}
		return gfx.EventResult{}, false
	}
	return gfx.EventResult{}, false
}

// routePointer gives a pointer event to the Control it is for.
func (p *Page) routePointer(event gfx.PointerEvent) (gfx.EventResult, bool) {
	if h := p.controlOf(event.Target); h != nil && h.Pointer != nil {
		return h.Pointer(event), true
	}
	return gfx.EventResult{}, false
}

// onKey and onPointer are the Config's: a drag's, a Control's or TextArea's,
// then base's. A full-window page has nothing behind its overlays, so they do
// not take keys here.
func (p *Page) onKey(event gfx.KeyEvent) gfx.EventResult {
	if !event.Release && (event.Key == gfx.KeyTab || event.Key == gfx.KeyEscape) {
		p.clipboardEdit = nil
	}
	p.inputs++
	if result, ok := p.cancelDrag(event); ok {
		return result
	}
	if p.keyRoute != nil {
		if result, ok := p.keyRoute(p, event); ok {
			return result
		}
	}
	if p.baseKey != nil {
		return p.baseKey(event)
	}
	return gfx.EventResult{}
}

func (p *Page) onPointer(event gfx.PointerEvent) gfx.EventResult {
	wasHere := p.pointerIn && p.pointer == (gfx.Point{X: event.X, Y: event.Y})
	switch event.Kind {
	case gfx.PointerDown:
		p.clipboardEdit = nil
		p.pointerDown = true
	case gfx.PointerUp, gfx.PointerExit:
		p.pointerDown = false
	}
	switch event.Kind {
	case gfx.PointerMove, gfx.PointerDown, gfx.PointerUp:
		p.pointer, p.pointerIn = gfx.Point{X: event.X, Y: event.Y}, true
	case gfx.PointerExit:
		p.pointerIn = false
		// A press the platform took for itself (a window move) never gets its release:
		// the rows a List was carrying are not dropped.
		for _, s := range p.listStates {
			s.list.drag.reset()
		}
	}
	// A bar is revealed by the pointer being over its area, and an area with no
	// hit regions of its own would otherwise move no hover and never repaint to
	// show it.
	wasArea := p.hoverArea
	p.hoverArea = gfx.ID{}
	if p.pointerIn {
		p.hoverArea = p.hoverPlaceAt(p.pointer.X, p.pointer.Y)
	}
	entered := wasArea != p.hoverArea
	var text gfx.HoverHint
	if p.View.Frame != nil {
		text = p.hoverTextOn(p.View.Frame.Surface)
	}
	textChanged := !text.SameText(p.hoverText)
	p.hoverText = text
	var result gfx.EventResult
	// Keep routed input distinct from a visual press. Even a handler
	// returning an empty result can change what the view declares.
	taken := false
	if done, ok := p.dropPointer(event); ok {
		result, taken = done, true
	} else if done, ok := p.routePointerShortcut(event); ok {
		result, taken = done, true
	} else if p.pointerRoute != nil {
		if routed, ok := p.pointerRoute(p, event); ok {
			result, taken = routed, true
		} else if p.basePointer != nil {
			result, taken = p.basePointer(event), true
		}
	} else if p.basePointer != nil {
		result, taken = p.basePointer(event), true
	}
	if taken || event.Kind != gfx.PointerMove {
		p.kept.visualPress = !taken && wasHere && !p.overlay && p.drag == nil && event.Kind == gfx.PointerDown &&
			event.Button == gfx.PointerButtonPrimary && !event.Target.IsZero() &&
			event.Target == p.kept.focused && event.Target == p.kept.hovered &&
			!p.kept.listensPointer && p.liveField(event.Target) == nil
		p.inputs++
	}
	result.Repaint = result.Repaint || entered || textChanged ||
		text.Text != "" && (event.Kind == gfx.PointerDown || event.Kind == gfx.PointerUp)
	return result
}

// routePointerShortcut gives a press of a mouse button to the Shortcut it makes,
// before the element under the pointer has it.
func (p *Page) routePointerShortcut(event gfx.PointerEvent) (gfx.EventResult, bool) {
	if p.pointerShortcutRoute == nil {
		return gfx.EventResult{}, false
	}
	return p.pointerShortcutRoute(p, event)
}

// hoverPlaceAt names the innermost scroll area or self-scrolling table under a
// point; the zero ID means none.
func (p *Page) hoverPlaceAt(x, y float32) gfx.ID {
	best, bestArea := gfx.ID{}, float32(0)
	if f := p.View.Frame; f != nil {
		for _, route := range f.scrollRoutes {
			state := route.state
			if state.ID.IsZero() || !pointInRect(x, y, route.visible) {
				continue
			}
			if area := route.bounds.Width * route.bounds.Height; best.IsZero() || area < bestArea {
				best, bestArea = state.ID, area
			}
		}
	}
	for i := range p.tables {
		route := &p.tables[i]
		if (!route.Scrolls && !route.sideways) || (route.bar.IsZero() && route.horizontal.IsZero()) || !pointInRect(x, y, route.bounds) {
			continue
		}
		if area := route.bounds.Width * route.bounds.Height; best.IsZero() || area < bestArea {
			best, bestArea = route.bar, area
		}
	}
	return best
}

// dropPointer gives the pointer to the drag following a press, or to the
// DragState a press on it starts. It reports whether the drag handled the event;
// a press that does not move is left to the page's click.
func (p *Page) dropPointer(event gfx.PointerEvent) (gfx.EventResult, bool) {
	if s := p.drag; s != nil {
		result, done := s.pointer(event)
		if done {
			p.drag = nil
		}
		return result, result.Handled
	}
	if event.Kind != gfx.PointerDown || event.Button != gfx.PointerButtonPrimary {
		return gfx.EventResult{}, false
	}
	for i := len(p.drags) - 1; i >= 0; i-- {
		if p.drags[i].press(event) {
			p.drag = p.drags[i]
			break
		}
	}
	return gfx.EventResult{}, false
}

// cancelDrag lets go of the drag an Escape pressed, and reports whether it did.
// The state keeps the pointer until its release, so the cancelled drag does not
// become a click.
func (p *Page) cancelDrag(event gfx.KeyEvent) (gfx.EventResult, bool) {
	if event.Key != gfx.KeyEscape || event.Release || p.drag == nil || !p.drag.active {
		return gfx.EventResult{}, false
	}
	p.drag.Cancel()
	return gfx.EventResult{Handled: true, Repaint: true}, true
}

// currentTheme is the theme the page paints with: the one given, or the system's.
func (p *Page) currentTheme() Theme {
	theme := p.Palette
	if p.config.Theme != nil {
		theme = *p.config.Theme
	} else if !p.themed || p.stale.Swap(false) {
		p.themed = true
		dark := p.config.Appearance != nil && p.config.Appearance() == window.AppearanceDark
		if p.window && dark {
			theme = gfx.DarkTheme()
		} else {
			theme = gfx.LightTheme()
		}
	}
	if !p.themeSet || theme != p.Palette {
		p.Palette = theme
		p.themeEpoch++
		p.themeSet = true
	}
	return theme
}

// Host is the set of hooks a window offers a page. Attach fills the ones the
// page answers and keeps the host's own, so the facade can hand them back to the
// platform's config.
type Host struct {
	Tree       *gfx.Tree
	Paint      func(*gfx.Canvas, Size)
	TextInput  window.TextInputProvider
	OnScroll   func(gfx.ScrollEvent) gfx.EventResult
	OnPinch    func(gfx.PinchEvent) gfx.EventResult
	OnKey      func(gfx.KeyEvent) gfx.EventResult
	OnShortcut func(gfx.KeyEvent) gfx.EventResult
	OnPointer  func(gfx.PointerEvent) gfx.EventResult
	OnFileDrop func(gfx.FileDropEvent) gfx.EventResult
	// Clipboard is the system's text clipboard, for the page's edit menus and
	// selectable text; nil leaves the page without Cut, Copy and Paste.
	Clipboard window.Clipboard
	// ThreadID tells the calling thread: the page takes the one it is first
	// drawn on for the window's, and a tracked value read or written on another
	// panics there. Nil leaves tracked values unchecked.
	ThreadID func() int64
}

// Attach wires the page into a host: the page adopts or keeps the tree, paints
// the view, answers text input, and routes scroll, pinch, keys, shortcuts and
// pointers before handing what is left to the host's own callbacks.
func (p *Page) Attach(h *Host) {
	p.clipboard, p.threadOf = h.Clipboard, h.ThreadID
	h.Tree, h.Paint = p.tree, p.Paint
	p.baseText, h.TextInput = h.TextInput, p.TextInput
	p.baseKey, h.OnKey = h.OnKey, p.onKey
	p.basePointer, h.OnPointer = h.OnPointer, p.onPointer
	p.baseShortcut, h.OnShortcut = h.OnShortcut, p.onShortcut
	p.baseScroll, h.OnScroll = h.OnScroll, p.Wheel
	p.basePinch, h.OnPinch = h.OnPinch, p.onPinch
	p.baseFileDrop, h.OnFileDrop = h.OnFileDrop, p.onFileDrop
}

// Init prepares the page's identity tree from the host's, or a new one.
func (p *Page) Init(tree *gfx.Tree) { p.init(tree) }

// IdentityTree is the tree the page names its elements in.
func (p *Page) IdentityTree() *gfx.Tree { return p.tree }

// SetInvalidator makes the page wake the window through invalidator.
func (p *Page) SetInvalidator(invalidator window.Invalidator) { p.invalidator = invalidator }

// MarkThemeStale makes the next paint read the system's appearance again.
func (p *Page) MarkThemeStale() { p.stale.Store(true) }

// Clipboard is the system's text clipboard the page's host offers, or nil.
func (p *Page) Clipboard() window.Clipboard { return p.clipboard }

// OnClose runs fn once when the page closes: for what a host started for the
// page (a watch of the system's appearance) and must stop with it, whether the
// window closed or never opened.
func (p *Page) OnClose(fn func()) {
	if p.closed {
		fn()
		return
	}
	p.closers = append(p.closers, fn)
}

// Paint fills the window with the background and declares the view over it. It
// is the Config's Paint.
func (p *Page) Paint(Surface *gfx.Canvas, Size Size) {
	if p.config.View == nil {
		panic("ui: Page.Paint needs PageConfig.View, the function that declares the page")
	}
	p.init(nil)
	p.window = true
	bounds := Rect{Width: Size.Width, Height: Size.Height}
	theme := p.currentTheme()
	background := theme.Background
	if p.config.Background != nil {
		background = *p.config.Background
	}
	if Surface.DeclaringClick() {
		p.Draw(Surface, bounds, p.config.View)
		return
	}
	Surface.Fill(bounds, background)
	p.refreshDeriveds() // a derived value is current before the paint is judged
	if !p.checkingMemos() && Surface.HoverOnly() && p.rootSkippable(Surface, bounds) &&
		(p.rootSpan.Empty() || p.replayRoot(Surface)) { // a page that painted nothing has nothing to paint
		return
	}
	if !p.checkingMemos() && p.paintKept(Surface, bounds) {
		return
	}
	p.Draw(Surface, bounds, p.config.View)
}

// Draw declares view in bounds of canvas. When a Memo's copy does not fit where
// the page put it, or a container query got another answer than the layout
// gives, what the page painted is taken back and it is painted again, with that
// Memo declared and the query answered from the layout. In an event pass the
// second paint does not deliver the event again: the first one ran the handlers
// it reached, and what they changed is not taken back. A page drawn into a frame
// slot by Slot.Draw is laid out at the slot's rectangle; a page given no Tree
// names its controls in the canvas's. A host that draws a page this way routes
// its input with Key, Pointer, Wheel and TextInput; Config does that for a whole
// window.
//
// Clicks are the part of that routing a host completes itself when it paints and
// presents the canvas on its own. Clicked(id) is true only in an event pass,
// which the painter opens around one paint for it (see Canvas.BeginEventPass). A
// page drawn inside another canvas's paint — Config's painter, or an embedded
// canvas such as Slot.Draw's — already runs in that pass and needs nothing more.
// A host that owns the paint loop delivers a click as the painter does: the
// target taken from Canvas.Hits when the pointer went down, reported at the
// release only while the pointer is still over it and the press was not
// consumed. Paint once between Canvas.BeginEventPass and Canvas.EndEventPass,
// call Canvas.RunAfterPaint, then ask for another paint: the event pass's own
// output is discarded, as the painter discards it, so the frame the user sees is
// the one after the change. Canvas.DeliverPointer runs that same sequence for a
// pointer pass.
func (p *Page) Draw(Surface *gfx.Canvas, bounds Rect, View func()) {
	if currentPage != nil && currentPage != p {
		// A page drawn inside another page's paint (Slot.Draw) is hosted by it.
		if p.clipboard == nil {
			p.clipboard = currentPage.clipboard
			if p.invalidator == nil {
				p.invalidator = currentPage.invalidator
			}
		}
		if p.threadOf == nil {
			p.threadOf = currentPage.threadOf
		}
	}
	if p.thread == 0 && p.threadOf != nil {
		p.thread = p.threadOf() // the window thread: the one tracked values are read and written on
	}
	// What Draw runs runs on the thread drawing: a paint's reads are not checked.
	p.drawing++
	defer func() { p.drawing--; p.declareShown = false }()
	if tree := Surface.Tree(); tree != nil && tree.Len() != 0 {
		p.init(tree) // a page inside a window names its controls in the window's Tree
	} else {
		p.init(nil)
	}
	if tree := Surface.Tree(); tree != p.tree {
		if tree.Len() != 0 {
			panic("ui: Page.Draw: the canvas names its identities in another Tree than the page's; give NewPage the canvas's Tree")
		}
		Surface.SetTree(p.tree)
	}
	if p.replayRetention != nil && p.View.Frame != nil && p.View.Frame.Surface != Surface {
		p.replayRetention.Release()
		p.replayRetention = nil
		for entry := p.memoRoots.first; entry != nil; entry = entry.next {
			entry.invalid, entry.stale = true, true
		}
		for _, route := range p.modalRoutes {
			for entry := route.root.children.first; entry != nil; entry = entry.next {
				entry.invalid, entry.stale = true, true
			}
		}
		for _, route := range p.drawerRoutes {
			for entry := route.root.children.first; entry != nil; entry = entry.next {
				entry.invalid, entry.stale = true, true
			}
		}
		for _, route := range p.dialogRoutes {
			for entry := route.root.children.first; entry != nil; entry = entry.next {
				entry.invalid, entry.stale = true, true
			}
		}
		for _, route := range p.menuDeclarations {
			for entry := route.root.children.first; entry != nil; entry = entry.next {
				entry.invalid, entry.stale = true, true
			}
		}
		for _, route := range p.popoverRoutes {
			for entry := route.root.children.first; entry != nil; entry = entry.next {
				entry.invalid, entry.stale = true, true
			}
		}
	}
	p.resetShortcutWork()
	p.identityWork = identityWork{}
	p.refreshDeriveds() // a derived value is current before the paint is judged
	p.revealFocus(Surface)
	// Whether the page could be replayed: asked for a paint that may replay it
	// and for the check that compares a declaration with its replay, not for
	// every paint, as it visits every scope.
	skippable := (Surface.HoverOnly() || p.checkingMemos()) && p.rootSkippable(Surface, bounds)
	if skippable && !p.checkingMemos() && Surface.HoverOnly() && (p.rootSpan.Empty() || p.replayRoot(Surface)) {
		return
	}
	start := Surface.Mark()
	p.paintOnce(Surface, bounds, View)
	retried := p.retry
	if retried && Surface.Rewind(start) {
		Surface.NoteRetry()
		if p.config.OnRetry != nil {
			p.config.OnRetry()
		}
		// The view declares its handlers again. The event pass's event already
		// reached them in the paint taken back, so it is held out of this one: a
		// Shortcut that folds a sidebar a Container measures would otherwise fold it
		// back.
		held := Surface.SuspendDelivery()
		p.paintOnce(Surface, bounds, View)
		Surface.ResumeDelivery(held)
	}
	p.retry = false
	p.settleHeld()
	p.settleFocus()
	// The paint that stands is the one whose shortcuts are in force.
	p.checkShortcutConflicts()
	p.keepReplayRetention(Surface)
	declared := Surface.SpanSince(start)
	_, pending := Surface.NextFrame()
	// An overlay that is open holds the pointer and the keys, and is painted by
	// painters a replay does not run: the page is not replayed while one is.
	p.quiet = !pending && !Surface.Animating() && !p.rootStateful && !p.overlay && p.detachedRoots == 0 &&
		len(p.toastRoutes) == 0 && len(p.openCombos) == 0 && !p.kept.volatile && !p.kept.glides && p.editFocus.IsZero()
	// The paint an event pass makes is discarded: what it painted is not what
	// the window shows, and the paint that follows it declares. It is not the
	// declaration a later paint is compared with or copied from.
	// The paint an event pass makes is discarded: what it painted is not what
	// the window shows, and the paint that follows it declares. It is not the
	// declaration a later paint is compared with.
	if !Surface.Delivering() {
		// A paint the engine took back and made again is different by its own
		// doing: a scope's copy did not fit, which is not a read the page's tracked
		// values missed.
		if skippable && !retried && p.checkingMemos() && !Surface.SameAsPrevious(declared, p.rootSpan, 0, 0) {
			panic("ui: MemoCheck: the page painted something else although no tracked value it read changed: " +
				"a scope reads a plain field of the model that its tracked values do not cover")
		}
		p.rootSpan = declared
	}
	p.keep(Surface, bounds)
	if Surface.Delivering() {
		// An event pass ran the page's handlers, which may have written what a
		// part holds (a State): the paint after it is not the same input.
		p.inputs++
	} else if p.quiet && !p.checkingMemos() {
		p.shrinkIfWasteful(Surface)
	}
}

// clearPaintLists empties what a declaration fills, for the paint that starts.
func (p *Page) clearPaintLists(Surface *gfx.Canvas) {
	// A Memo's element names its box here until the page declares again: a paint
	// that does not declare paints the same elements.
	p.sparePaint, p.recycledPaint = p.recycledPaint, nil
	p.memoCaptures = p.memoCaptures[:0]
	clear(p.memoBoxes)
	p.memoBoxes = p.memoBoxes[:0]
	clear(p.copied)
	p.copied = p.copied[:0]
	p.memoChecks = p.memoChecks[:0]
	clear(p.menuPaints)
	p.menuPaints = p.menuPaints[:0]
	p.overlay = false
	clear(p.layoutAnchors)
	p.layoutAnchors = p.layoutAnchors[:0]
	clear(p.popupAnchors)
	clear(p.directPopovers)
	p.directPopovers = p.directPopovers[:0]
	clear(p.anchorWatches)
	p.anchorWatches = p.anchorWatches[:0]
	clear(p.fields)
	p.fields = p.fields[:0]
	clear(p.menus)
	p.menus = p.menus[:0]
	clear(p.rovers)
	p.rovers = p.rovers[:0]
	clear(p.sliders)
	p.sliders = p.sliders[:0]
	clear(p.splitters)
	p.splitters = p.splitters[:0]
	p.groups, p.groupIDs = p.groups[:0], p.groupIDs[:0]
	clear(p.contexts)
	p.contexts = p.contexts[:0]
	clear(p.combos)
	p.combos = p.combos[:0]
	clear(p.pickers)
	p.pickers = p.pickers[:0]
	clear(p.trees)
	p.trees = p.trees[:0]
	clear(p.drags)
	p.drags = p.drags[:0]
	clear(p.fileDrops)
	p.fileDrops = p.fileDrops[:0]
	clear(p.listStates)
	p.listStates = p.listStates[:0]
	clear(p.tables)
	p.tables = p.tables[:0]
	clear(p.selects)
	p.selects = p.selects[:0]
	clear(p.ctx.stateSeq)
	clear(p.labels)
	p.labels = p.labels[:0]
	p.focusPaint = p.focusPaint[:0]
	for i := range p.held {
		if id := p.held[i].ID; !id.IsZero() && id != Surface.Pressed() && id != Surface.Focused() {
			p.held[i] = armedButton{}
		}
	}
}

func (p *Page) paintOnce(Surface *gfx.Canvas, bounds Rect, View func()) {
	p.epoch++
	p.beginIdentityOwner(&p.identities)
	p.memoRoots.begin()
	p.retry = false
	p.refreshDeriveds()
	p.rootScope.reset()
	p.beginRootPaint()
	p.rootStateful, p.quiet = false, false
	p.clearPaintLists(Surface)
	p.beginShortcuts()
	f := p.View.Begin(Surface, p.currentTheme(), bounds)
	f.styles = p.config.Styles
	f.page = p
	p.ctx.page, p.ctx.f, p.ctx.nextSet, p.ctx.freshMemos = p, f, false, false
	p.mixedCounts = p.mixedCounts[:0]
	p.Nodes = append(p.Nodes[:0], protoNode{scope: p.root, named: true, parentNode: -1}) // node 0, the root column
	if Surface != nil {
		Surface.BeginDeclaration()
	}
	p.kept.readsPress = false
	p.declaring = true
	outer, outerDeclaring, outerPainting := currentPage, declaringCtx, paintingCtx
	currentPage, declaringCtx, paintingCtx = p, &p.ctx, &p.ctx
	defer func() { currentPage, declaringCtx, paintingCtx = outer, outerDeclaring, outerPainting }()
	View()
	p.finishDialogDeclarations()
	p.finishFieldOptions()
	p.finishComboOptions()
	p.finishTextSelectionOptions()
	p.finishRoverOptions()
	p.finishTreeOptions()
	p.finishPickerOptions()
	p.finishSelectOptions()
	// Selection areas also return focus, even on pages without editors.
	if !p.editFocus.IsZero() {
		if Surface != nil {
			Surface.RequestFocusOnce(p.editFocus)
		}
		p.editFocus = gfx.ID{}
	}
	if p.editMenusFn != nil && len(p.fields) != 0 {
		p.editMenusFn(p)
	}
	p.memoRoots.finish(p)
	releaseTail(p.Nodes, &p.nodeTail)
	p.finishShortcuts()
	p.declaring = false
	declaringCtx = outerDeclaring // the declaration is over: only painters run from here
	if Surface != nil {
		p.kept.volatile = Surface.EndDeclaration()
		p.kept.focusRequest = Surface.FocusRequest() // AutoFocus's, before the paint's own
	}
	p.kept.glides = p.glidingLists()
	if Surface != nil && Surface.DeclaringClick() {
		// The handlers have run. The repaint that follows lays out and paints.
		f.endDeclaration()
		if s := p.drag; s != nil && s.epoch != p.epoch {
			s.Cancel()
		}
		clear(p.lists)
		p.lists, p.listRows = p.lists[:0], p.listRows[:0]
		p.containers, p.answers = p.containers[:0], p.answers[:0]
		// Nothing is swept: what painting registers is not here to be seen.
		p.unswept = true
		return
	}
	f.End()
	p.finishFieldPaint()
	p.finishPickerPaint()
	p.finishNumericPaint()
	p.finishFileDropPaint()
	p.finishDragPaint()
	if p.settleContainers() {
		p.retry = true
	}
	if p.combosOutOfSight() || p.selectsOutOfSight() || p.pickersOutOfSight() || p.popoversOutOfSight() || p.menusOutOfSight() || p.anchorWatchesOutOfSight() {
		p.retry = true // a popup closed with its anchor out of sight: the paint is made again without it
	}
	if s := p.drag; s != nil && s.epoch != p.epoch {
		s.Cancel()
	}
	p.measureLists()
	p.sweep()
	if p.pinchRoute == pinchRouteControl {
		if h := p.control(p.pinchControl); h == nil || h != p.pinchHandlers {
			p.dropPinch()
		}
	}
	p.notePeaks()
}

// current is the container being filled that the page named: a container the
// frame made for itself (a Dialog's surface) is looked through.
func (p *Page) current() int32 {
	for i := p.ctx.f.Parent; i >= 0; i = p.ctx.f.Nodes[i].Parent {
		if int(i) < len(p.Nodes) && p.Nodes[i].named {
			return i
		}
	}
	return 0
}

// scopeOf returns the scope of the container being filled.
func (p *Page) scopeOf() gfx.Scope { return p.resolve(p.current()) }

// resolve makes the scope of container i, and of the ones it is named in.
func (p *Page) resolve(i int32) gfx.Scope {
	node := &p.Nodes[i]
	if node.scope == 0 {
		parent := node.parentScope
		if parent == 0 {
			parent = p.resolve(node.parentNode)
			node = &p.Nodes[i]
		}
		node.scope = p.tree.Sub(parent, node.Name)
	}
	return node.scope
}

// id is the identity of an element at at.
func (p *Page) ID(at Place) gfx.ID {
	if at.scope == 0 {
		at.scope = p.resolve(at.Node)
	}
	return at.scope.ID(at.Name)
}

// setNode records element i as a container the page named at.
func (p *Page) SetNode(i int32, at Place) {
	// A tree interns (scope, name) for its lifetime. Reuse a resolved
	// scope only for an exact match, never for a positional parent that
	// may itself have moved. All declaration counters still start at zero.
	var scope gfx.Scope
	if at.scope != 0 && int(i) < cap(p.Nodes) {
		old := &p.Nodes[:cap(p.Nodes)][i]
		if old.parentScope == at.scope && old.Name == at.Name {
			scope = old.scope
		}
	}
	for len(p.Nodes) < int(i) {
		p.Nodes = append(p.Nodes, protoNode{})
	}
	next := protoNode{parentNode: at.Node, parentScope: at.scope, Name: at.Name, named: true, scope: scope}
	if len(p.Nodes) == int(i) {
		p.Nodes = append(p.Nodes, next)
	} else {
		p.Nodes[i] = next
	}
}

// setScope records element i as a container with a scope of its own.
func (p *Page) SetScope(i int32, scope gfx.Scope) {
	for len(p.Nodes) <= int(i) {
		p.Nodes = append(p.Nodes, protoNode{})
	}
	p.Nodes[i] = protoNode{scope: scope, named: true, parentNode: -1}
}

func (p *Page) record(scope gfx.Scope) *protoScope {
	for len(p.scopes) <= int(scope) {
		p.scopes = append(p.scopes, nil)
	}
	s := p.scopes[scope]
	if s == nil {
		s = &protoScope{epoch: p.epoch - 1}
		p.scopes[scope] = s
	}
	if s.epoch != p.epoch {
		clear(s.prev)
		s.prev, s.labels, s.prevEpoch = s.labels, s.prev[:0], s.epoch
		s.ids = s.ids[:0]
		s.epoch = p.epoch
	}
	return s
}

// name gives the next element of kind its place in the container being filled: a
// Key, a Part or its number among its kind. named reports a Key or a Part.
func (p *Page) Name(Kind uint8) (at Place, named bool) {
	node := p.current()
	c := &p.ctx
	if c.nextSet {
		c.nextSet = false
		scope := p.resolve(node)
		switch c.Next.kindOf {
		case 1:
			s := p.record(scope)
			key := c.Next.key
			key.Parent = scope
			var entry keyEntry
			var ok bool
			if key.isText {
				entry, ok = p.keys[key]
			} else {
				entry, ok = p.intKeys[intKey{Parent: scope, number: key.number}]
			}
			if ok && p.identityEpoch(entry.epoch, entry.owner) == p.epoch {
				panic("ui: two siblings have the key " + key.describe() + " in one paint; key rows by something unique")
			}
			if !ok {
				entry.slot = s.keys.take(p.epoch)
			}
			owner := p.identityOwner()
			owner.touched++
			if entry.owner != owner {
				invalidateIdentityOwner(entry.owner)
				if key.isText {
					records := owner.nameLists()
					records.keys = append(records.keys, key)
				} else {
					records := owner.nameLists()
					records.intKeys = append(records.intKeys, intKey{Parent: scope, number: key.number})
				}
			}
			entry.owner = owner
			entry.epoch = p.epoch
			if key.isText {
				p.keys[key] = entry
			} else {
				p.intKeys[intKey{Parent: scope, number: key.number}] = entry
			}
			if s.keySub == 0 {
				s.keySub = p.tree.Sub(scope, p.keyName)
			}
			return Place{Node: node, scope: s.keySub, Name: gfx.Index(int(entry.slot))}, true
		case 2:
			return Place{Node: node, scope: scope, Name: p.tree.Name(c.Next.part)}, true
		}
	}
	if Kind >= pkKinds {
		panic("ui: invalid positional element kind")
	}
	atNode := &p.Nodes[node]
	var n uint32
	switch {
	case atNode.counts != nil:
		n = atNode.counts[Kind]
		atNode.counts[Kind]++
	case atNode.count == 0:
		atNode.kind, atNode.count = Kind, 1
	case atNode.kind == Kind:
		n = atNode.count
		atNode.count++
	default:
		// Each node owns its counter block for this declaration. Growth
		// leaves earlier blocks valid through their node pointers.
		p.mixedCounts = append(p.mixedCounts, [pkKinds]uint32{})
		atNode.counts = &p.mixedCounts[len(p.mixedCounts)-1]
		atNode.counts[atNode.kind] = atNode.count
		atNode.counts[Kind] = 1
	}
	return Place{Node: node, Name: gfx.Index(int(Kind)<<24 | int(n))}, false
}

// container makes element i a container with a scope of its own, named in its parent.
func (p *Page) container(b Box) Box {
	at, _ := p.Name(pkContainer)
	p.SetNode(b.i, at)
	return b
}

// controlID names an element bound to nothing: its place, a Key or a Part.
func (p *Page) ControlID(Kind uint8) gfx.ID {
	at, _ := p.Name(Kind)
	return p.ID(at)
}

// boundScope is the scope of a control that numbers its own parts (the options of
// a Choice, the tabs of Tabs): the scope its bound name makes.
func (p *Page) BoundScope(Kind uint8, Value unsafe.Pointer) gfx.Scope {
	id := p.boundID(Kind, Value)
	return p.tree.Sub(id.Scope(), id.Name())
}

// boundID names a control bound to value. A value declared before keeps the name it
// had, wherever it is now: a field appearing above a password field does not take
// its name. A new value takes its place's name, unless a value declared in an
// earlier paint than the last still holds it; a value that is new in every paint (a
// copy) is given the name the last paint's copy had, so a copy works as its place.
// A control named with a Key or a Part keeps that name whatever value it is bound
// to: the value the last paint bound to another control does not take that
// control's name along. A named control that moved to a place no control held in
// the last paint keeps the name its value had, and its focus with it.
func (p *Page) boundID(Kind uint8, Value unsafe.Pointer) gfx.ID {
	at, named := p.Name(Kind)
	key := boundKey{Value: Value, Kind: Kind}
	for {
		entry, ok := p.Bound[key]
		if ok && p.identityEpoch(entry.epoch, entry.owner) == p.epoch {
			key.n++
			continue
		}
		use := p.names[entry.ID]
		if ok && p.identityEpoch(use.seen, use.owner) != p.epoch && (!named || !p.keepsPlace(entry.ID, at)) {
			owner := p.identityOwner()
			owner.touched++
			if entry.owner != owner {
				invalidateIdentityOwner(entry.owner)
				owner.Bound = append(owner.Bound, key)
			}
			entry.owner = owner
			entry.epoch = p.epoch
			p.Bound[key] = entry
			p.claim(entry.ID, entry.born)
			return entry.ID
		}
		place := p.ID(at)
		id := place
		owner, held := p.names[place]
		seen := p.identityEpoch(owner.seen, owner.owner)
		if !named {
			copyChain := held && owner.born+1 == p.epoch && seen+1 == p.epoch
			free := !held || seen+1 < p.epoch
			if !copyChain && !free || held && seen == p.epoch {
				id = p.freshAt.At(int(p.fresh.take(p.epoch)))
			}
		} else if held && seen == p.epoch {
			id = p.freshAt.At(int(p.fresh.take(p.epoch)))
		}
		lifetime := p.identityOwner()
		lifetime.touched++
		if !ok || entry.owner != lifetime {
			invalidateIdentityOwner(entry.owner)
			lifetime.Bound = append(lifetime.Bound, key)
		}
		if ok && entry.ID != id && entry.ID.Scope() == p.freshAt {
			slot, _ := entry.ID.Name().Index()
			p.fresh.give(uint32(slot), p.epoch)
		}
		p.Bound[key] = protoBound{ID: id, born: p.epoch, epoch: p.epoch, positional: id == place, owner: lifetime}
		p.claim(id, p.epoch)
		return id
	}
}

// keepsPlace reports whether a control named at, whose value last held the name
// id, takes at's name instead: at was held in the last paint, by another control
// whose value has since moved. A control named at a place that is new follows its
// value, as one that moved keeps its focus.
func (p *Page) keepsPlace(id gfx.ID, at Place) bool {
	place := p.ID(at)
	if id == place {
		return false
	}
	owner, held := p.names[place]
	return held && p.identityEpoch(owner.seen, owner.owner)+1 == p.epoch
}

func (p *Page) claim(ID gfx.ID, born uint32) {
	owner := p.identityOwner()
	previous, ok := p.names[ID]
	if !ok || previous.owner != owner || previous.seen != p.epoch {
		owner.touched++
	}
	if !ok || previous.owner != owner {
		invalidateIdentityOwner(previous.owner)
		records := owner.nameLists()
		records.names = append(records.names, ID)
	}
	p.names[ID] = nameUse{seen: p.epoch, born: born, owner: owner}
}

// sweep reconciles changed identity owners and processes due retirements.
func (p *Page) sweep() {
	p.sweepIdentities()
}

// guard is Screen's protection of a held button whose place now names another.
func (p *Page) Guard(b Box, ID gfx.ID, Label string) {
	canvas := p.ctx.f.Surface
	if canvas == nil {
		return
	}
	s := p.record(ID.Scope())
	number := len(s.labels)
	if cap(s.ids) == 0 {
		// Most row scopes contain one button. Allocate its ID and both
		// generations of label history together so the first redraw can
		// rotate labels without a second allocation per row. Limit each
		// slice to its own slot when another button appears.
		first := new(struct {
			current, previous [1]string
			ids               [1]gfx.ID
		})
		s.labels, s.prev, s.ids = first.current[:0], first.previous[:0], first.ids[:0]
	}
	labels := s.labels
	s.labels = append(labels, Label)
	if number == 1 && cap(labels) == 1 {
		// The other generation can still hold the shared allocation.
		labels[0] = ""
	}
	s.ids = append(s.ids, ID)
	// A repeated press of the focused button is already guarded. This
	// engine check does not make the view depend on the pressed state.
	_, pressed, focus, _ := canvas.Interaction()
	focused := focus == ID
	if !focused && pressed != ID {
		return
	}
	var held *armedButton
	for i := range p.held {
		if p.held[i].ID == ID {
			held = &p.held[i]
		}
	}
	switch {
	case held == nil:
		for i := range p.held {
			if p.held[i].ID.IsZero() {
				p.held[i] = armedButton{ID: ID, Label: Label}
				return
			}
		}
		p.held[0] = armedButton{ID: ID, Label: Label}
	case held.moved:
		b.N().Flags |= flagVeto
	case held.Label == Label:
	case s.prevEpoch+1 == p.epoch && movedFrom(s.prev, Label, number):
		held.moved = true
		b.N().Flags |= flagVeto
		if focused {
			canvas.ReleaseFocus(ID)
		}
	default:
		held.relabel, held.relabeling = Label, true
	}
}

// settleHeld decides, once the paint has declared every button, what a held
// button's new label meant. When its old label is now another button's in the
// same scope, a button appeared before it and its number moved on (a banner's
// Dismiss above Save): the focus follows the button it was on, and a press is
// not delivered to the one that took its place. Otherwise the button was only
// relabeled ("Connect" becoming "Connecting…") and keeps what it holds.
func (p *Page) settleHeld() {
	canvas := p.ctx.f.Surface
	for i := range p.held {
		held := &p.held[i]
		if !held.relabeling {
			continue
		}
		held.relabeling = false
		moved := gfx.ID{}
		if scope := held.ID.Scope(); int(scope) < len(p.scopes) && p.scopes[scope] != nil {
			s := p.scopes[scope]
			for j, label := range s.labels {
				if label == held.Label && s.ids[j] != held.ID {
					moved = s.ids[j]
					break
				}
			}
		}
		if moved.IsZero() {
			held.Label = held.relabel
			continue
		}
		if canvas != nil && canvas.Focused() == held.ID {
			canvas.RequestFocus(moved)
			*held = armedButton{ID: moved, Label: held.Label}
			continue
		}
		held.moved = true
	}
}

// TextInput gives the platform the editor of the focused TextField.
func (p *Page) TextInput(context window.TextInputContext) *window.TextInput {
	if entry := p.liveField(context.ID); entry != nil {
		entry.field.input.Alignment = context.Alignment
		entry.field.input.Editor = entry.field.ensure()
		entry.field.input.Paste = entry.paste
		return &entry.field.input
	}
	if h := p.controlOf(context.ID); h != nil && h.Text != nil {
		return h.Text(context)
	}
	if p.textRoute != nil {
		if input := p.textRoute(p, context.ID); input != nil {
			return input
		}
	}
	if p.baseText != nil {
		return p.baseText(context)
	}
	return nil
}

// Key routes a key event for a page the application draws into a region of its
// own (Draw, not Paint): its tabs, shortcuts, controls and drag states. A page
// that paints a whole window gets the same routing from Config's OnKey. Give the
// page the event before the host's own key handling, and do not call it for a
// page Configure already routes.
func (p *Page) Key(event gfx.KeyEvent) gfx.EventResult { return p.onKey(event) }

// Pointer routes a pointer event for a page the application draws into a region
// of its own (Draw, not Paint): its controls and drag states. A page that paints
// a whole window gets the same routing from Config's OnPointer, so a host that
// embeds a page calls this and does not also give the event to the window's
// OnPointer.
func (p *Page) Pointer(event gfx.PointerEvent) gfx.EventResult { return p.onPointer(event) }

// pointerOver reports whether the pointer is over r. A page whose input the
// application routes itself may never see a pointer event, so callers that paint
// hover bars pass the page's verdict and a view without one keeps its bars
// revealed.
func (p *Page) PointerOver(r Rect) bool {
	return p != nil && p.pointerIn && pointInRect(p.pointer.X, p.pointer.Y, r)
}

// Wheel routes the wheel through the page and gives an event no route takes to
// the OnScroll Config was given. It is the Config's OnScroll; a host that draws a
// page into a region calls it itself, and a host whose own OnScroll hands the
// wheel to the page gives RouteWheel instead, so the page does not fall back into
// the handler already routing it.
func (p *Page) Wheel(event gfx.ScrollEvent) gfx.EventResult {
	p.inputs++
	if result := p.RouteWheel(event); result.Handled || result.Repaint {
		return result
	}
	if p.baseScroll != nil {
		return p.baseScroll(event)
	}
	return gfx.EventResult{}
}

type pinchRoute uint8

const (
	pinchRouteNone pinchRoute = iota
	pinchRouteControl
	pinchRouteHost
	pinchRouteDropped
)

func (p *Page) clearPinch() {
	p.pinchRoute = pinchRouteNone
	p.pinchControl = gfx.ID{}
	p.pinchHandlers = nil
	p.pinchTarget = gfx.ID{}
	p.pinchLast = gfx.PinchEvent{}
}

func (p *Page) dropPinch() {
	p.clearPinch()
	p.pinchRoute = pinchRouteDropped
}

// onPinch chooses the recipient of a pinch gesture at PinchBegin — either the
// Control owning event.Target (direct, Parts or Claims) when its Pinch handler
// returns Handled, or the host's OnPinch — and keeps delivering subsequent
// PinchChange and PinchEnd events of that gesture to the same recipient. If the
// recipient Control disappears mid-gesture, remaining phases of that gesture
// are dropped without redirecting to another Control or to the host.
func (p *Page) onPinch(event gfx.PinchEvent) gfx.EventResult {
	switch event.Phase {
	case gfx.PinchBegin:
		var repaint, ran bool
		switch p.pinchRoute {
		case pinchRouteControl:
			if prev := p.control(p.pinchControl); prev != nil && prev == p.pinchHandlers && prev.Pinch != nil {
				end := p.pinchLast
				end.Phase, end.Delta = gfx.PinchEnd, 1
				repaint = prev.Pinch(end).Repaint
				ran = true
			}
		case pinchRouteHost:
			if p.basePinch != nil {
				end := p.pinchLast
				end.Phase, end.Delta = gfx.PinchEnd, 1
				repaint = p.basePinch(end).Repaint
				ran = true
			}
		}
		p.clearPinch()
		if controlID, h := p.controlEntryOf(event.Target); h != nil && h.Pinch != nil {
			ran = true
			result := h.Pinch(event)
			if result.Handled {
				p.pinchRoute = pinchRouteControl
				p.pinchControl = controlID
				p.pinchHandlers = h
				p.pinchTarget = event.Target
				p.pinchLast = event
				result.Repaint = result.Repaint || repaint
				p.inputs++
				return result
			}
			repaint = repaint || result.Repaint
		}
		if p.basePinch != nil {
			p.pinchRoute = pinchRouteHost
			p.pinchTarget = event.Target
			p.pinchLast = event
			result := p.basePinch(event)
			result.Repaint = result.Repaint || repaint
			p.inputs++
			return result
		}
		p.pinchRoute = pinchRouteDropped
		if ran {
			p.inputs++
		}
		return gfx.EventResult{Repaint: repaint}

	case gfx.PinchChange:
		switch p.pinchRoute {
		case pinchRouteControl:
			h := p.control(p.pinchControl)
			if h == nil || h != p.pinchHandlers || h.Pinch == nil {
				p.dropPinch()
				return gfx.EventResult{}
			}
			event.Target = p.pinchTarget
			p.pinchLast = event
			result := h.Pinch(event)
			p.inputs++
			return result
		case pinchRouteHost:
			if p.basePinch == nil {
				p.dropPinch()
				return gfx.EventResult{}
			}
			event.Target = p.pinchTarget
			p.pinchLast = event
			result := p.basePinch(event)
			p.inputs++
			return result
		default:
			return gfx.EventResult{}
		}

	case gfx.PinchEnd:
		route, controlID, handlers, target := p.pinchRoute, p.pinchControl, p.pinchHandlers, p.pinchTarget
		p.clearPinch()
		switch route {
		case pinchRouteControl:
			h := p.control(controlID)
			if h == nil || h != handlers || h.Pinch == nil {
				return gfx.EventResult{}
			}
			event.Target = target
			result := h.Pinch(event)
			p.inputs++
			return result
		case pinchRouteHost:
			if p.basePinch == nil {
				return gfx.EventResult{}
			}
			event.Target = target
			result := p.basePinch(event)
			p.inputs++
			return result
		default:
			return gfx.EventResult{}
		}
	default:
		return gfx.EventResult{}
	}
}

// RouteWheel scrolls an open Select, a TextArea under the pointer, or the scroll
// area or sideways list under it. Over a panel, only its contents take the wheel;
// an event none of them takes stops there, handled, except over a ScrollAt area.
// Beside every panel an event none takes is not handled. This is the page's own
// routing without the OnScroll fallback: a host that forwards a wheel to the page
// from its own OnScroll calls this, so the page cannot hand the same event back to
// the handler that is already routing it.
func (p *Page) RouteWheel(event gfx.ScrollEvent) gfx.EventResult {
	p.inputs++
	return p.routeWheel(event)
}

// RouteOverlayWheel routes a wheel that an open overlay owns: an open Select, an
// open Menu or Combobox list the wheel is over, or an open Popover, Dialog,
// AlertDialog or Drawer under the pointer. A panel gives the wheel to the scroll
// areas inside it and keeps an event none of them can use from reaching what
// lies beneath it. The result reports whether an overlay consumed the event;
// beside every overlay, and over a ScrollAt area inside one, it returns false so
// the host still receives that event.
//
// A host whose own OnScroll handles wheel input before the page calls this first,
// then its own handlers, then RouteWheel. Overlays therefore stay above every
// host handler without the host tracking their panels or bounds.
func (p *Page) RouteOverlayWheel(event gfx.ScrollEvent) (gfx.EventResult, bool) {
	if !p.overlayOwnsWheel(event) {
		return gfx.EventResult{}, false
	}
	p.inputs++
	result := p.routeWheel(event)
	return result, result.Handled || result.Repaint
}

// overlayOwnsWheel reports whether an open overlay owns the wheel event. It
// inspects the overlays without moving any of them, so RouteOverlayWheel can
// route the event once through routeWheel.
func (p *Page) overlayOwnsWheel(event gfx.ScrollEvent) bool {
	for _, state := range p.selects {
		if state.Open {
			return true
		}
	}
	if f := p.View.Frame; f != nil && f.wheelPanel(event.X, event.Y) >= 0 {
		return true
	}
	return p.menuAtWheel(event) != nil || p.comboAtWheel(event) != nil
}

func (p *Page) routeWheel(event gfx.ScrollEvent) gfx.EventResult {
	if h := p.controlOf(event.Target); h != nil && h.Scroll != nil {
		if result := h.Scroll(event); result.Handled {
			return result
		}
	}
	for _, state := range p.selects {
		if state.Open {
			return state.Wheel(event)
		}
	}
	f := p.View.Frame
	panel := int32(-1)
	if f != nil {
		panel = f.wheelPanel(event.X, event.Y)
	}
	// A TextArea under the pointer scrolls its own rows first; at its end the wheel goes on
	// to the page, as in a browser.
	for _, entry := range p.fields {
		if !entry.area || entry.field.area == nil {
			continue
		}
		inside := false
		if cache := entry.cache; cache != nil {
			inside = pointInRect(event.X, event.Y, cache.visible) && (panel < 0 || cache.root == panel)
		} else if f != nil && entry.box >= 0 {
			inside = f.within(entry.box, panel) && f.ContainsPoint(int(entry.box), event.X, event.Y)
		}
		if inside && entry.field.area.Wheel(event) {
			return gfx.EventResult{Handled: true, Repaint: true}
		}
	}
	if p.wheelRoute != nil {
		if result, ok := p.wheelRoute(p, event); ok {
			return result
		}
	}
	moved := false
	if p.wheelXRoute != nil {
		var only bool
		if moved, only = p.wheelXRoute(p, event); only && moved {
			return gfx.EventResult{Handled: true, Repaint: true}
		}
	}
	manual := false
	if f != nil {
		var result gfx.EventResult
		if result, manual = f.wheelArea(panel, event); result.Handled || result.Repaint {
			result.Repaint = result.Repaint || moved
			return result
		}
	}
	for i := len(p.tables) - 1; i >= 0; i-- {
		route := &p.tables[i]
		if !route.Scrolls && !route.sideways || !pointInRect(event.X, event.Y, route.bounds) || panel >= 0 && route.root != panel {
			continue
		}
		state := &route.state.Scroll
		dx, dy := state.wheelSteps(event)
		if !state.canScroll(dx, dy) {
			continue
		}
		result := state.Wheel(event)
		result.Repaint = result.Repaint || moved
		return result
	}
	if moved {
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if panel >= 0 && !manual {
		return gfx.EventResult{Handled: true} // what the panel covers is out of the wheel's reach
	}
	return gfx.EventResult{}
}

// State returns the element-private state named name, of type T, of the container
// being filled: kept while the container is declared, dropped two paints after it is
// not. It is for a component's own small state (whether its list is open); the
// application's state stays in its model. The first call for a place allocates the
// value; later ones do not.
//
//	open := ui.State[bool]("open")
//	ui.Switch(open, "Details")
//
// The page's own handlers write it, and a part that holds it is declared again
// after every event the page takes, so what it shows follows the state without it
// being a tracked value. A value written from elsewhere (a goroutine's result, a
// timer) belongs in the model, as a Var.
//
// The name and the type are the state's in its container, so a State asked for only
// in some paints (behind an if) does not take another's value, and two States of one
// name and different types are two states. A component declared twice in one
// container asks for the same name twice: those are told apart by their order, as
// two Buttons are, so give each its own container or a Key when one of them comes
// and goes.
func State[T any](Name string) *T {
	c := current()
	p := c.page
	p.holdsState()
	return stateIn[T](p, p.scopeOf(), Name)
}

// holdsState records that the scopes being declared hold a State: a part whose
// state a handler may have written is declared again after an event.
func (p *Page) holdsState() {
	for _, entry := range p.recording {
		entry.ownsState = true
	}
}

// stateIn is State in scope: a control's own scope, for state that follows the
// value it is bound to rather than its place.
func stateIn[T any](p *Page, scope gfx.Scope, Name string) *T {
	c := &p.ctx
	at := stateName{scope: scope, Name: Name, typ: (*T)(nil)}
	n := c.stateSeq[at]
	c.stateSeq[at] = n + 1
	key := protoStateKey{stateName: at, n: n}
	entry, ok := p.States[key]
	value, _ := entry.Value.(*T)
	if !ok {
		value = new(T)
		entry.Value = value
	}
	owner := p.identityOwner()
	if entry.owner != owner || entry.epoch != p.epoch {
		owner.touched++
	}
	if entry.owner != owner {
		invalidateIdentityOwner(entry.owner)
		owner.States = append(owner.States, key)
	}
	entry.owner = owner
	entry.epoch = p.epoch
	p.States[key] = entry
	return value
}

// PageConfig returns the config the page was made with.
func (p *Page) PageConfig() PageConfig { return p.config }

// Overlay reports whether the last paint declared an overlay: an open Popover,
// Modal, Menu, Select or Combobox list.
func (p *Page) Overlay() bool { return p.overlay }
