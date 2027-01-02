package platform

import (
	"errors"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/frametrace"
	"github.com/vivaui/viva/internal/input"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/window"
)

// Color is a linear RGBA clear color.
type Color struct {
	Red   float64
	Green float64
	Blue  float64
	Alpha float64
}

// WindowChrome is the custom titlebar visibility sampled for one frame.
type WindowChrome struct {
	HideControls bool
	HideBorder   bool
}

// Config contains the data needed to create a native window.
type Config struct {
	Watermark Watermark
	Title     string
	// Class names the application to the desktop environment where it keeps
	// windows of one application together under a launcher entry (the X11
	// WM_CLASS). Empty means the executable's file name.
	Class string
	// TaskbarRelaunchName supplies the display name for Windows taskbar relaunch.
	TaskbarRelaunchName string
	// Icon is the application's picture where the desktop shows one for a
	// window: the taskbar and Alt+Tab on Windows, the taskbar and the title
	// bar on X11. Zero means none.
	Icon   WindowIcon
	Width  int
	Height int
	// MinWidth and MinHeight constrain the content area in logical pixels.
	MinWidth  int
	MinHeight int
	// Origin, when HasOrigin, is where the top-left of the content area opens, in
	// screen coordinates. Without one the system places the window.
	Origin    gfx.Point
	HasOrigin bool
	// Maximized asks the window manager to open the window maximized on
	// platforms that support maximization, keeping Width, Height and Origin as
	// its restored floating bounds.
	Maximized bool
	// StartHidden opens an ordinary window off screen: it is never shown, takes
	// no foreground and reports itself invisible through OnVisibility until
	// Show puts it on screen. Maximized still applies when the first Show opens
	// it. It has no effect on WindowPanel, WindowNotification or WindowPreview.
	// Only Windows honors it; other platforms ignore it.
	StartHidden bool
	WindowMode  WindowMode
	// TitlebarHeight is the height in logical pixels of the strip a custom
	// titlebar leaves for the application. Zero means DefaultTitlebarHeight.
	TitlebarHeight    float32
	TrafficLightScale float32
	ClearColor        Color
	// D3D11LegacyUploads selects the UpdateSubresource upload path on Windows.
	D3D11LegacyUploads bool
	// Transparent asks for a window composited over the desktop: ClearColor's
	// alpha is what shows what is behind it. Adapters that cannot composite
	// ignore it, and app.Config only sets it where they report the capability.
	Transparent bool
	// WindowTransparency selects a transparent clear and desktop composition
	// for adapters that can change both on an existing window.
	WindowTransparency func() bool
	// OnTransparentChange reports composition at creation and after transitions.
	// It is false where the
	// adapter could not composite the window (no compositing manager, or a
	// window kind that has no alpha surface).
	OnTransparentChange func(active bool)
	// WindowBlur, when set, is read on the window thread after each paint and
	// returns the radius in points of a blur applied to what lies behind the
	// window; zero disables it. An adapter with a fixed system material treats
	// any positive radius as that material. Adapters without a blur ignore it.
	WindowBlur func() int
	// WindowBorderColor is read on the window thread with every frame and names
	// the color of the border around a custom-titlebar window. Windows 11 uses
	// its system border, which composites against what is behind the window;
	// Windows 10 draws a one-device-pixel border, macOS a one-point border, and
	// Linux a canvas.BorderWidth(1) border (in package app) just inside the
	// content edge while neither maximized nor fullscreen. A color that matches
	// the window's own edge makes either border continuous. Nil uses ClearColor
	// on Windows and draws no border on macOS or Linux. A non-opaque color
	// leaves the Windows system border and draws no inner border. Adapters
	// without a border ignore it.
	WindowBorderColor func() Color
	// WindowChrome points to the painter's latest snapshot, read only on the window thread.
	WindowChrome *WindowChrome
	WindowMaterials
	Rectangles    []render.Rectangle
	TextLabels    []TextLabel
	Accessibility []AccessibilityNode
	OnPointer     PointerHandler
	// PressAt says what a press at a window point in logical pixels does, so a
	// custom-titlebar window knows whether to move there (see PressKind). Nil
	// means PressClient everywhere.
	PressAt func(x, y float32) PressKind
	// EdgeClaimAt says whether the control under a window point keeps the
	// resize edge for itself (see gfx.HitOptions.TakesEdge), so the edge under a
	// scrollbar drawn to the frame answers the press to the scrollbar rather than
	// resizing the window. Nil means no control takes an edge.
	EdgeClaimAt func(x, y float32) bool
	// MaxButtonAt says whether a window point in logical pixels is on the
	// maximize button the application draws, for places that ask the window
	// where its maximize button is (Windows' snap layouts). Nil uses the
	// built-in layout (see MaximizeButtonAt).
	MaxButtonAt func(x, y, width, strip float32) bool
	OnResize    ResizeHandler
	// OnFrameChange, when set, runs on the window thread after the window's
	// content rectangle moved or changed size on screen. It receives the same
	// rectangle Frame reports, so an application can save where its window was.
	OnFrameChange FrameChangeHandler
	// OnMinimize, when set, runs on the window thread when the window is
	// minimized or restored. It is the platform's own state, not Hide.
	OnMinimize MinimizeHandler
	// OnVisibility, when set, runs on the window thread when the window becomes
	// something the user can see (true) or stops being (false): hidden,
	// minimized, or on a desktop or space that is not showing, as far as the
	// platform says so. A window that another window merely covers stays
	// visible: a screen share, remote desktop or recorder still captures it. An
	// adapter that cannot tell never calls it, and the window counts as visible.
	OnVisibility VisibilityHandler
	// OnMaximize, when set, runs on the window thread when the window is
	// maximized or restored.
	OnMaximize MaximizeHandler
	// OnFullscreen reports observed native transitions on the window thread.
	// The host must request a redraw after delivering it.
	OnFullscreen func(bool)
	// OnReopen handles a native reopen request, such as a macOS Dock click.
	// When set, it must show the window; otherwise the adapter shows it directly.
	OnReopen func()
	OnKey    KeyHandler
	// ModifierTaps asks the adapter to deliver modifier key presses and releases
	// to OnKey (KeyEvent.Key naming the modifier, Code set, Release on the
	// release) even when no terminal asked for the whole keyboard, so the runtime
	// can recognize a modifier pressed on its own. It changes nothing else: the
	// adapter still passes a lone modifier to the input method as before, and
	// every other key is delivered as it was.
	ModifierTaps bool
	OnShortcut   ShortcutHandler
	// CaptureMenuKeys asks Windows to give a foreground menu its keys before
	// text services, without ending the focused editor's composition.
	CaptureMenuKeys func() bool
	// OnActivate, when set, runs on the window thread when the top-level
	// window becomes the active window. Focus moving between views inside the
	// window does not call it.
	OnActivate func()
	// OnFocusLost, when set, runs when the window stops being the one the
	// keyboard types into (another window or application took the focus), so
	// the runtime can release the keys that were down: their releases will go
	// to the other window.
	OnFocusLost FocusLostHandler
	// OnDeactivate, when set, runs on the window thread when the top-level
	// window stops being the active window, after OnFocusLost released the
	// keys that were down. Focus moving between views inside the window does
	// not call it.
	OnDeactivate DeactivateHandler
	OnScroll     ScrollHandler
	// OnFileDrop, when set, makes the window a target for files dragged from the
	// system. The adapter reports hover and leave where the system does and
	// always the drop.
	OnFileDrop FileDropHandler
	// OnAccessibility, when set, receives what assistive technology asks of a
	// node: press it, focus it, set its value. The adapter calls it on the
	// event-loop thread and presents the frames it hands back.
	OnAccessibility AccessibilityHandler
	OnRedraw        RedrawHandler
	// OnTextRedraw, when set, repaints after a native text event changed what the
	// focused editor shows: typing, an input method's composition, a paste. It is
	// the text-input counterpart of the redraw the pointer and key handlers do
	// themselves, and unlike OnRedraw it must not run the application's OnWake:
	// the text system has already applied the edit, and OnWake is for the
	// background work an Invalidate, Post or transition asked for, not input. An
	// adapter calls TextRedraw for that repaint; nil falls back to OnRedraw.
	OnTextRedraw RedrawHandler
	// OnAppRedraw, when set, is OnRedraw for a redraw that follows an
	// application callback the adapter ran without a wake of its own: the
	// window went fullscreen or maximized, or it was activated. The host tells
	// it apart from one the pointer's hover or a timer asked for.
	OnAppRedraw RedrawHandler
	// SetFrameInterval, when set, is called by the adapter on the window thread
	// once it knows how the window's frames are paced: the interval between
	// display frames, or zero when presenting a frame blocks until the display
	// takes it. The runtime starts with 1/120 s and uses zero to ask for the
	// next frame as soon as the last one is presented. Adapters that present
	// without blocking must report their display interval instead.
	SetFrameInterval func(interval time.Duration)
	// FramePresented, when set together with SetFrameInterval, is called by the
	// adapter on the window thread once it has finished with a frame the runtime
	// handed to OnRedraw: it presented the frame, or found nothing to present.
	// An adapter that reports an interval of zero must call it for every frame,
	// because the runtime asks for the next frame only then: a loop that holds a
	// frame message queued at all times makes Windows defer the window's mouse
	// input until the animation ends. Adapters paced by a positive interval
	// ignore it.
	FramePresented func()
	// Waker, when set together with OnRedraw, lets the runtime request one
	// redraw from any goroutine without a parked reader goroutine.
	Waker          *Waker
	OnCloseRequest CloseRequestHandler
	// OnClosed runs exactly once on the native event-loop thread after this
	// window has stopped receiving events and released its platform resources.
	OnClosed  func()
	TextInput *TextInput
	// TakeTextMenu hands the adapter the text menu the runtime wants shown, once the
	// adapter has delivered a press and presented the frame it produced. It returns
	// false when no menu was asked for. Nil means the runtime shows none.
	TakeTextMenu func() (TextMenuRequest, bool)
	// OnPinch, when set, receives two-finger pinch gestures from a trackpad or
	// touch screen. Nil disables native pinch reporting on adapters that gate
	// on it.
	OnPinch PinchHandler
	// ReadOnlyTextFocused reports the last painted focused hit. Linux uses it
	// to recheck a disabled native input before routing a new key.
	ReadOnlyTextFocused func() bool
	// Actions, when set, is filled by the adapter with what the window controls
	// that Viva draws need: see WindowActions. It is set for a WindowCustomTitlebar
	// window on a platform whose system draws no controls for it.
	Actions *WindowActions
	// Web, when set, is filled by an adapter that can host web pages inside the window (see
	// WebHost); an adapter that cannot leaves its Open nil.
	Web *WebHost
	// NativeViews are the places of the native views at the first paint; Frame.NativeViews says
	// them afterwards. A view whose WebView is not open yet is placed once it is.
	NativeViews []NativeView
	// Anchor is where a WindowPanel appears: beside the status item that was
	// clicked. Without one the panel is centered on the screen.
	Anchor           ScreenRect
	HasAnchor        bool
	DynamicTextInput bool
}

// WindowActions are the operations behind the minimize, maximize and close
// buttons Viva draws in a custom titlebar. The adapter assigns every function
// before the window is shown; they run on the event-loop thread.
type WindowActions struct {
	// Minimize puts the window in the taskbar or dock.
	Minimize func()
	// ToggleMaximize maximizes a window, or restores a maximized one.
	ToggleMaximize func()
	// RequestClose is the close button: it behaves as the window manager's own
	// would, which is to ask OnCloseRequest if there is one.
	RequestClose func()
	// Maximized reports whether the window is maximized, so the button can show
	// the glyph for the opposite action.
	Maximized func() bool
}

// Window is one native window owned by an Application. Close is thread-safe,
// idempotent, and posts the actual close to the native event loop. Hide and
// Show are thread-safe and post to the event loop as well.
type Window interface {
	Close()
	// Hide takes the window off the screen without releasing it: its state,
	// content and GPU resources stay, and it keeps the application running.
	Hide()
	// Show puts a hidden window back, in front, and brings the application to
	// the front with it. Showing a window that is on screen raises it.
	Show()
	// Frame is the content area in screen coordinates (logical pixels from the
	// primary display's top-left corner, y down), false when the window cannot
	// say. It is safe to call from any goroutine.
	Frame() (gfx.Rect, bool)
}

// WindowIconSetter updates a running window's desktop icon. The caller owns
// validation and transfers an immutable copy of the pixels to the adapter.
type WindowIconSetter interface {
	SetIcon(WindowIcon) error
}

// ApplicationIconSetter replaces the icon the desktop shows for the application
// itself rather than for one window: the Dock tile on macOS, including for an
// .app bundle. The caller owns validation and transfers an immutable copy of
// the pixels to the adapter. It is called on the native event-loop thread and
// may be called before any window exists.
type ApplicationIconSetter interface {
	SetIcon(WindowIcon) error
}

// WindowAttention is implemented by the windows of an adapter that can ask the
// desktop to draw the user's attention to a window in the background: a Dock
// tile bounce on macOS, a taskbar button flash on Windows, an urgency hint on
// Linux. It is called from any goroutine and a window that is already active
// is not asked. An adapter without a native equivalent leaves it unimplemented.
type WindowAttention interface {
	RequestAttention() error
}

// WindowMover is implemented by the windows of an adapter that can put a window
// somewhere without the user dragging it. MoveTo puts the top-left of the
// content area at origin, in the screen coordinates of Window.Frame. It is
// called on the native event-loop thread.
type WindowMover interface {
	MoveTo(origin gfx.Point)
}

// WindowSizer is implemented by windows that can change their content size
// without the user dragging a border. Sizes are logical pixels and the window
// manager may clamp them to the display or the window's minimum size. It may be
// called from any goroutine and posts the request to the native event loop.
type WindowSizer interface {
	SetSize(width, height int) error
}

// WindowPositioner is implemented by windows that can move their content area
// without the user dragging a titlebar. Coordinates are logical pixels in the
// screen coordinates of Window.Frame (except WindowNotification on Windows,
// which stays in physical desktop pixels). It may be called from any goroutine
// and posts the request to the native event loop.
type WindowPositioner interface {
	SetPosition(x, y int) error
}

// Application creates windows that share one native application event loop.
// OpenWindow, AddStatusItem, SetDockBadge and SetProgress are called on that
// event-loop thread.
type Application interface {
	OpenWindow(Config) (Window, error)
	// AddStatusItem puts an icon in the system's status area: the menu bar on
	// macOS, the notification area on Windows, a StatusNotifier host on Linux.
	AddStatusItem(StatusItemConfig) (StatusItem, error)
	// SetDockBadge marks the application's icon in the Dock with text, the red
	// badge macOS draws at its top corner. An empty text removes it. A desktop
	// without a Dock accepts it and does nothing.
	SetDockBadge(text string)
	// SetProgress draws how much of the application's work is done on the icon
	// the desktop shows for it, as a fraction of the whole between 0 and 1. A
	// negative or NaN fraction removes the bar. A desktop with nowhere to draw
	// it accepts it and does nothing.
	SetProgress(fraction float32)
	// Quit closes every window, bypassing close requests, and ends the loop.
	// It is thread-safe.
	Quit()
	// Post runs fn on the application's event-loop thread. It is thread-safe,
	// runs accepted functions in the order they were posted, and never blocks.
	// A function posted after the loop has ended may not run.
	Post(fn func())
}

// Secret store errors, shared by the three adapters. An adapter returns these (or
// an error wrapping them) so the application layer can name them.
var (
	// ErrSecretNotFound means the store holds nothing for the service and account.
	ErrSecretNotFound = errors.New("platform: secret not found")
	// ErrSecretStoreUnavailable means the system has no store to ask.
	ErrSecretStoreUnavailable = errors.New("platform: the system has no secret store")
	// ErrSecretDenied means the user or the system refused access to the store.
	ErrSecretDenied = errors.New("platform: access to the secret store was denied")
	// ErrSecretStoreFull means the store exists but will not take another secret.
	ErrSecretStoreFull = errors.New("platform: the secret store is full")
	// ErrSecretLocked means the store is locked and reading needs the user to
	// unlock it; a load that must not prompt reports this instead.
	ErrSecretLocked = errors.New("platform: the secret store is locked")
)

// ErrNoGraphics is returned by OpenWindow (wrapped, with what to install) when the
// machine has no graphics driver to draw a window with and the platform's CPU
// fallback cannot draw either: no Direct3D 11 device, not even the software one, on
// Windows, or a Linux machine whose CPU rasterizer cannot start. Linux without a
// usable Vulkan driver draws the window with the CPU rasterizer and does not return
// this. A cloud server with no display at all needs the headless build instead.
var ErrNoGraphics = errors.New("platform: no graphics driver")

// ErrFullscreenUnsupported means this host or window kind cannot go fullscreen.
var ErrFullscreenUnsupported = errors.New("platform: fullscreen is unsupported")

// ErrFullscreenAllMonitorsUnsupported means this host cannot make one window
// cover every monitor: a Wayland compositor decides where a window goes and has
// no way to span outputs, and a window kind may have no fullscreen at all.
var ErrFullscreenAllMonitorsUnsupported = errors.New("platform: fullscreen on all monitors is unsupported")

// ErrMonitorUnavailable reports that a display ID is no longer present.
var ErrMonitorUnavailable = errors.New("platform: monitor is unavailable")

// Monitor is one display of the desktop, in device pixels of the virtual
// screen: the primary display's top-left corner is the origin, so a display
// left of or above it has a negative X or Y.
type Monitor struct {
	// ID identifies this display on the current computer. It can be saved
	// across launches. An empty ID means the display cannot be targeted.
	ID                  string
	X, Y, Width, Height int
	// Scale is the display's device pixels per logical pixel.
	Scale float32
	// Primary marks the display the desktop's origin is on.
	Primary bool
}

// ErrAlwaysOnTopUnsupported means this host or window kind cannot keep a window
// above others.
var ErrAlwaysOnTopUnsupported = errors.New("platform: always-on-top is unsupported")

// ErrWindowDecorationUnsupported means the host cannot change native decorations.
var ErrWindowDecorationUnsupported = errors.New("platform: live window decorations are unsupported")

// ErrWindowMoveUnsupported means the host cannot start an interactive move or
// resize of a window.
var ErrWindowMoveUnsupported = errors.New("platform: interactive window move is unsupported")

// ErrWindowSizeUnsupported means this window kind cannot be resized by the
// application.
var ErrWindowSizeUnsupported = errors.New("platform: programmatic window size is unsupported")

// ErrWindowPositionUnsupported means this host or window kind cannot be
// positioned by the application.
var ErrWindowPositionUnsupported = errors.New("platform: programmatic window position is unsupported")

// ErrDragPreviewUnsupported means this adapter cannot show the click-through
// preview window a drag uses; the application keeps its in-window ghost.
var ErrDragPreviewUnsupported = errors.New("platform: a transparent drag preview is unsupported")

// ErrStatusAreaUnavailable is returned by AddStatusItem when the desktop has no
// status area to put an icon in, as a Linux session without a StatusNotifier
// host. The application keeps running; it only has no icon.
var ErrStatusAreaUnavailable = errors.New("platform: the desktop has no status area")

// StatusItem is one icon in the system's status area.
type StatusItem interface {
	// SetIcon replaces the icon.
	SetIcon(StatusIcon) error
	// SetTooltip replaces the text shown while the pointer rests on the icon.
	SetTooltip(string)
	// SetHover observes native status item entry and exit. A nil handler
	// restores normal hover behavior. Unsupported hosts return false.
	SetHover(func(StatusHover)) bool
	// RefreshMenu publishes changed menu entries to a host that caches them.
	RefreshMenu()
	// Remove takes the icon away. It is idempotent and thread-safe.
	Remove()
}

// StatusIcon is a square image for the status area.
type StatusIcon struct {
	// Size is the width and height in pixels. 32 or more keeps it sharp on the
	// densest bars; the platform scales it to the size its bar draws.
	Size int
	// RGBA is Size*Size straight (not premultiplied) 8-bit pixels, top row
	// first.
	RGBA []byte
	// Template marks a shape that only has an alpha channel to say: the
	// platform colors it to suit the bar, light on dark and dark on light.
	Template bool
}

// Valid reports whether the icon's pixel data matches its size.
func (icon StatusIcon) Valid() bool {
	return icon.Size > 0 && icon.Size <= 1024 && len(icon.RGBA) == icon.Size*icon.Size*4
}

// ScreenRect is a rectangle on the desktop in the units and orientation of the
// adapter that produced it. Only that adapter interprets it: an application
// hands a StatusClick's anchor back to open a panel and reads nothing in it.
type ScreenRect struct {
	X, Y          float32
	Width, Height float32
}

// StatusClick is one press on a status item.
type StatusClick struct {
	Button gfx.PointerButton
	// Anchor is where the item is, for a panel opened beside it.
	Anchor ScreenRect
	// PanelDismissed is true when a WindowPanel closed itself, for losing focus,
	// because of this very press. A click that toggles a panel must not open it
	// again then.
	PanelDismissed bool
}

// StatusHover is a native pointer transition at a status item.
type StatusHover struct {
	Anchor  ScreenRect
	Entered bool
}

// StatusItemConfig describes a status item. OnClick and Menu run on the native
// event-loop thread. With a Menu the system shows it for a press of the item.
// OnClick then runs only for a press the system does not turn into the menu: a
// primary press, which a Linux host reports as an activation of the item.
type StatusItemConfig struct {
	Tooltip string
	Icon    StatusIcon
	OnClick func(StatusClick)
	Menu    func() []MenuItem
}

// MenuItem is one entry of a status item's menu. A separator has no other
// field. OnSelect runs on the event-loop thread after the menu has closed.
type MenuItem struct {
	Title     string
	Separator bool
	Disabled  bool
	Checked   bool
	Submenu   []MenuItem
	OnSelect  func()
	// ID, when not empty, names the entry across builds: a menu served to
	// another process keeps the entry's id while its title, state or position
	// changes. An ID must be unique among the entries of one menu; the same ID in
	// another submenu names another entry, and one without an ID is known by its
	// title, so a new title is a new entry. Two entries that share an ID among
	// siblings are told apart only by their order, so removing one of them gives
	// a new id to the ones after it.
	ID string
}

// TextMenuCommand is one command of the menu a text field opens on a secondary
// press. The runtime runs it through the same path as the keyboard shortcut of
// the same name, so a command chosen from the menu and a chord do the same thing.
type TextMenuCommand uint8

const (
	// TextMenuNone is no command: a dismissed menu, or a separator in the items.
	TextMenuNone TextMenuCommand = iota
	TextMenuCut
	TextMenuCopy
	TextMenuPaste
	TextMenuSelectAll
)

// TextMenuItem is one row of a text menu. A zero Command is a separator.
type TextMenuItem struct {
	Command  TextMenuCommand
	Title    string
	Disabled bool
}

// TextMenuRequest is the menu the runtime wants shown for the focused text
// field: where, in logical pixels of the window's content, what rows, and what
// runs with the command chosen. Perform runs on the event-loop thread after the
// menu has closed.
type TextMenuRequest struct {
	Items   []TextMenuItem
	X, Y    float32
	Perform func(TextMenuCommand) (Frame, error)
}

// TextMenuPopper is implemented by the windows of an adapter that can show the
// system's own menu: macOS and Windows. PopupTextMenu returns when the menu has
// closed, with the command chosen, or TextMenuNone. It runs on the event-loop
// thread, from inside the handler of the press that asked for it, as the
// system's own text fields do.
type TextMenuPopper interface {
	PopupTextMenu(items []TextMenuItem, x, y float32) (TextMenuCommand, error)
}

// ApplicationStart initializes the first windows before the event loop waits.
type ApplicationStart func(Application) error

// TextLabel is one immutable line of system-font text composited by the native GPU backend.
// A label with Runs is a fixed-pitch grid line: Mono selects the system
// fixed-pitch font, CellWidth is the column pitch and each run colors a stretch
// of Value (see gfx.TextRun). Runs is only valid for the call that carries it.
type TextLabel struct {
	Value  string
	X      float32
	Y      float32
	Width  float32
	Height float32
	// Identity, when nonzero, names this label across frames so a backend can
	// retain its picture when the paint list reorders. See gfx.TextIdentity.
	Identity gfx.TextIdentity
	// OriginX and OriginY are where layout put the text, less X and Y (which the painter
	// rounds to whole logical pixels): within half a pixel either way. A backend that
	// places glyphs at device-pixel positions, as the platform's own text does, draws
	// the text OriginX, OriginY from the label's top left; the others ignore them.
	OriginX     float32
	OriginY     float32
	FontSize    float32
	Weight      float32
	Italic      bool
	TabularNums bool
	Face        gfx.FontFace
	Color       Color
	Layer       uint16
	// ShapesBefore is how many shape instances the frame painted before this
	// label. Shapes and labels are kept apart for batching; a renderer merges
	// them back into paint order at this index, splitting a shape batch a label
	// falls inside.
	ShapesBefore uint32
	Mono         bool
	MonoFace     gfx.MonoFace
	CellWidth    float32
	// Baseline, when nonzero, is the row of the label, counted from its top in logical
	// pixels, on which a fixed-pitch line's glyphs stand: gfx.Canvas.MonoBaseline for the
	// label's face, size and height, which is the font's own baseline in the line's cell,
	// centered in the label. It is 0 for proportional text and for a face the canvas could
	// not measure: those stand on LabelBaseline.
	Baseline float32
	Runs     []gfx.TextRun
	// FontGeneration is the generation of the interface font (gfx.FontFamilyAware) the
	// proportional text of this label was laid out in; it is zero for a label that
	// does not follow the interface font (fixed-pitch text, images). A backend that
	// keeps the picture of a label draws it again when this differs from the label's
	// last one: the text may be the same while the glyphs are not.
	FontGeneration uint32
	// Clip, when Clipped, is the logical-pixel region of the window this label
	// may paint into. It is set only for a label a canvas clip cuts partway:
	// a label wholly inside its clip, and one wholly outside it (which is
	// never sent), carry none. Renderers scissor the label's quad to it rather
	// than rasterize a different texture, so scrolling a clipped label costs no
	// text layout.
	Clip    gfx.Rect
	Clipped bool
	// Bitmap is premultiplied BGRA, top row first. When non-empty this label
	// is an image quad rather than text; BitmapStride may exceed BitmapWidth*4.
	// BitmapID and BitmapVersion identify immutable content across frames.
	Bitmap        []byte
	BitmapWidth   int
	BitmapHeight  int
	BitmapStride  int
	BitmapID      uint64
	BitmapVersion uint32
	// ImageRadius rounds an image label's corners and ImageFade is how much of
	// it is transparent (1-opacity); zero is the plain square, opaque image.
	ImageRadius float32
	ImageFade   float32
	// ImageTint, when HasImageTint is true, multiplies an image label's
	// premultiplied pixels by a straight RGBA color at draw time without
	// rebuilding or re-uploading its texture.
	ImageTint    gfx.Color
	HasImageTint bool
	// BitmapUpload is true only when Bitmap content must cross a native
	// boundary. A false bitmap label references the matching retained texture.
	BitmapUpload bool
	// TextureHandle, while TextureID is nonzero, is a GPU texture of a
	// platform engine the renderer draws in place of a bitmap: an NT shared
	// handle on Windows, an IOSurface on macOS. TextureWidth and
	// TextureHeight are its size in pixels, and TextureVersion counts how
	// often its contents changed. A texture label carries no Bitmap and no
	// font metrics.
	TextureHandle  uintptr
	TextureID      uint64
	TextureWidth   int
	TextureHeight  int
	TextureVersion uint32
	// Quad, while HasQuad, is the shape the label paints instead of the
	// axis-aligned X, Y, Width, Height rectangle: four corners (top-left,
	// top-right, bottom-left, bottom-right) in logical pixels, and the straight
	// RGBA colour multiplied into the pixels drawn at each. X, Y, Width and
	// Height stay the rasterisation box, which is where the text is laid out.
	// See gfx.Canvas.LabelQuad. A backend that cannot draw a general quad paints
	// the label in its box instead.
	Quad    [4]gfx.Point
	Tint    [4]Color
	HasQuad bool
}

// PressKind is what a press at a window point does in a custom-titlebar window
// (see input.PressKind): the application takes it, a control takes it, the
// platform moves the window at once, or the application takes it and the
// platform moves the window if the pointer drags.
type PressKind = input.PressKind

const (
	PressClient     = input.PressClient
	PressControl    = input.PressControl
	PressMove       = input.PressMove
	PressMoveOnDrag = input.PressMoveOnDrag
)

// PointerEventKind identifies one native pointer event.
type PointerEventKind uint8

const (
	PointerDown PointerEventKind = iota + 1
	PointerMove
	PointerUp
	PointerExit
	// PointerCancel says the platform took the press for itself, as a custom
	// titlebar starting a window move does: the button will not report its
	// release, so the application's press ends here. It is not PointerExit,
	// which only says the pointer left the window and leaves a press alone.
	PointerCancel
)

// PointerEvent is a pointer position in logical window pixels. Move and Exit
// events only fire while the pointer is inside the window.
type PointerEvent struct {
	Kind      PointerEventKind
	Button    gfx.PointerButton
	Modifiers input.Modifiers
	X         float32
	Y         float32
	// ScreenX and ScreenY are the pointer in screen coordinates (see
	// gfx.PointerEvent).
	ScreenX, ScreenY float32
	// ClickCount is the number of consecutive presses this Down or Up belongs
	// to (2 for a double click). Move and Exit events leave it 0.
	ClickCount int
	// Device is what the event comes from (gfx.PointerDevice), and PointerID
	// tells apart the fingers or pens touching at once.
	Device    gfx.PointerDevice
	PointerID int32
}

// Size is a window client size in logical pixels.
type Size struct {
	Width  float32
	Height float32
	// Scale is the device pixels per logical pixel of the display the window is on
	// (1.25 at 125%), or zero when the platform does not say. The application paints
	// what must land on whole device pixels for it.
	Scale float32
}

// KeyEvent is one normalized keyboard event. Key identities mirror
// input.Key and modifiers mirror input.Modifiers.
type KeyEvent struct {
	Key       input.Key
	Modifiers input.Modifiers
	Repeat    bool
	// Release marks a key going up. Adapters send releases, and modifier keys
	// (input.KeyShiftLeft and the like), only while the focused terminal asked
	// for them (TextInput.KeyReleases).
	Release bool
	// Code names the physical key in the platform's own numbering, nonzero and
	// the same for a key's press and its release. The runtime pairs releases
	// with presses by it, so a release can carry the identity its press had
	// whatever the modifiers did in between. Zero means the key is not followed
	// and no release will be asked for.
	Code uint32
	// Text is the character of a chord without its modifiers, set for raw
	// terminal keys and shortcut offers (see gfx.KeyEvent).
	Text string
	// Typed is the text a printable key types with the modifiers in effect,
	// set on the press of a terminal that asked for releases (see gfx.KeyEvent).
	Typed string
	// AltGr identifies ISO_Level3_Shift and the keys it resolves; it is not
	// an ordinary right Alt (see gfx.KeyEvent).
	AltGr bool
	// Win32 is the console key identity on Windows; other platforms leave it zero.
	Win32 gfx.Win32Key
}

// AccessibilityNode is one platform-neutral accessibility element derived
// from the semantic tree. The tree is flat in window order; a node's container
// is found by AccessibilityContainer.
type AccessibilityNode struct {
	// ID names the control the node stands for, so a request from assistive
	// technology reaches it whatever position it has in the next frame.
	ID        gfx.ID
	Role      uint8
	X         float32
	Y         float32
	Width     float32
	Height    float32
	Label     string
	Value     string
	Hint      string
	Focused   bool
	Disabled  bool
	Checked   bool
	Mixed     bool
	Selected  bool
	Expanded  bool
	Multiline bool
	ReadOnly  bool
	// MultiSelectable marks a list whose items can be chosen several at once.
	MultiSelectable bool
	// Sort is how a column header orders the rows of its table.
	Sort gfx.SortDirection
	// Invalid marks a control whose value failed validation.
	Invalid bool
	Secure  bool
	// Focusable marks a node the keyboard can reach.
	Focusable bool
	// Expandable marks a node that opens and closes: Expanded says which.
	Expandable bool
	// Description is a longer explanation than Hint.
	Description string
	// Level is a heading's level, or a tree item's depth; zero when not stated.
	Level uint8
	// PosInSet and SetSize place the node among its siblings, counting from 1;
	// zero when not stated.
	PosInSet, SetSize int32
	// Live makes the node announce changes to its content.
	Live gfx.LiveRegion
	// Range is the numeric value of a slider or progress bar.
	Range gfx.ValueRange
	// Selection is the selected span of the focused text field's Value.
	Selection AccessibilitySelection
	// TextSelection supplies client-coordinate bounds for a custom control's selected text.
	TextSelection *gfx.TextSelection
}

// AccessibilitySelection is a span of a text node's Value in Unicode code
// points: Start and End are the anchor and the caret, so End < Start for a
// selection made backwards and Start == End for a bare caret. Valid is false
// when the node has no caret, as for a field that does not have the keyboard.
type AccessibilitySelection struct {
	Start, End int32
	Valid      bool
}

// AccessibilityPatch describes the changed half-open range in a complete
// snapshot. Only a consumer holding version N-1 with the same geometry and
// count may apply version N incrementally. Zero requests a full replacement.
type AccessibilityPatch struct {
	Version    uint64
	First, End int
}

// Frame is the complete renderer state for one repaint.
type Frame struct {
	Update     render.Update
	Rectangles []render.Rectangle
	TextLabels []TextLabel
	// Accessibility, when non-nil, replaces the window's accessibility tree; an empty
	// non-nil slice clears it. Nil leaves the current tree as it is.
	Accessibility      []AccessibilityNode
	AccessibilityPatch AccessibilityPatch
	TextInput          TextInputUpdate
	// NativeViews, when non-nil, replaces the places the window shows its native views (see
	// NativeView); an empty non-nil slice takes them all away.
	NativeViews []NativeView
}

// TextInputUpdate explicitly preserves, replaces, or disables the focused
// native text editor. Changed=false preserves the current editor; Changed=true
// with Input=nil disables it.
type TextInputUpdate struct {
	Changed bool
	Input   *TextInput
}

// PointerHandler handles one pointer event and returns renderer state plus
// the exact changed range.
type PointerHandler func(PointerEvent) (Frame, error)

// ResizeHandler repaints window content at a new client size. The returned
// frame is presented with exactly one GPU submission.
type ResizeHandler func(Size) (Frame, error)

// FrameChangeHandler reports the window's content rectangle in screen
// coordinates after it moved or changed size. It runs on the window thread.
type FrameChangeHandler func(gfx.Rect)

// MinimizeHandler reports that the window was minimized or restored. It runs
// on the window thread.
type MinimizeHandler func(minimized bool)

// VisibilityHandler reports that the window became visible or stopped being so.
// It runs on the window thread.
type VisibilityHandler func(visible bool)

// MaximizeHandler reports that the window was maximized or restored. It runs
// on the window thread.
type MaximizeHandler func(maximized bool)

// KeyHandler applies one keyboard event and returns an optional repaint.
type KeyHandler func(KeyEvent) (Frame, error)

// FocusLostHandler reports that the window lost the keyboard and returns an
// optional repaint.
type FocusLostHandler func() (Frame, error)

// DeactivateHandler reports that the window stopped being the active window,
// after the keys that were down were released, and returns the frame to paint.
type DeactivateHandler func() (Frame, error)

// ShortcutHandler offers one printable chord with any modifiers, or
// Control or Meta with Enter, before native text handling and reports whether the
// application consumed it.
type ShortcutHandler func(KeyEvent) (Frame, bool, error)

// ShortcutCandidate reports whether a key may be offered to OnShortcut. Plain
// printable keys are offered after input-method processing. Named keys remain
// OnKey events, except Control/Meta+Enter, which precedes multiline editing.
func ShortcutCandidate(event KeyEvent) bool {
	if event.Release {
		return false
	}
	return event.Key == input.KeyEnter && event.Modifiers&(input.ModifierControl|input.ModifierMeta) != 0 ||
		event.Key == input.KeyUnknown && utf8.RuneCountInString(event.Text) == 1
}

// ScrollEvent is one normalized scroll gesture at X,Y in logical window
// pixels, with the modifiers active for that gesture. Positive DeltaY reveals
// content below and positive DeltaX reveals content to the right, so a delta
// can be added directly to a scroll offset. Adapters honor the operating
// system's scroll-direction setting by passing through whatever direction the
// system already applied. Precise reports whether the deltas are device pixels
// (trackpad) or scaled line approximations (classic mouse wheels).
type ScrollEvent struct {
	// Phase is what moves the content; the zero value is a wheel or a touchpad.
	Phase     gfx.ScrollPhase
	Modifiers input.Modifiers
	X         float32
	Y         float32
	DeltaX    float32
	DeltaY    float32
	// Pages is how many screens the gesture is, when the user's wheel setting
	// is whole screens per notch; zero otherwise. DeltaX and DeltaY carry the
	// same distance against the window, which is the page only for the window's
	// own scrolling: a scroll region moves Pages of its own page instead.
	Pages   float32
	Precise bool
}

// ScrollHandler applies one scroll gesture and returns an optional repaint.
type ScrollHandler func(ScrollEvent) (Frame, error)

// PinchHandler applies one step of a two-finger pinch gesture at X,Y in
// logical window pixels and returns an optional repaint. Scale is
// cumulative relative to the start of the gesture (1 at PinchBegin), and
// Delta is the multiplier since the previous event (1 at PinchBegin and
// PinchEnd).
type PinchHandler func(phase gfx.PinchPhase, x, y, scale, delta float32, modifiers input.Modifiers) (Frame, error)

// FileDropPhase is where a drag of files from the system is.
type FileDropPhase uint8

const (
	FileDropOver FileDropPhase = iota
	FileDropLeave
	FileDropDrop
)

// FileDropEvent is one step of a drag of files over a window, at X,Y in logical
// window pixels. Paths are set for FileDropDrop only.
type FileDropEvent struct {
	Phase FileDropPhase
	X, Y  float32
	Paths []string
}

// FileDropHandler takes one step of a drag and reports whether the point
// accepts files, plus an optional repaint.
type FileDropHandler func(FileDropEvent) (Frame, bool, error)

// RedrawHandler repaints in response to one explicit cross-thread wake-up.
// Platform adapters always invoke it on their native window thread.
type RedrawHandler func() (Frame, error)

// TextRedraw is the handler an adapter calls for the repaint a native text event
// asks for: OnTextRedraw when the application set one, else OnRedraw, which
// falls back to running OnWake for a window that predates the separate handler.
// It returns nil when neither is set, so the adapter need not repeat the check.
func (config *Config) TextRedraw() RedrawHandler {
	if config.OnTextRedraw != nil {
		return config.OnTextRedraw
	}
	return config.OnRedraw
}

// AppRedraw is the handler an adapter calls to repaint after an application
// callback it ran without a wake of its own: OnAppRedraw, or OnRedraw when the
// host gave none.
func (config *Config) AppRedraw() RedrawHandler {
	if config.OnAppRedraw != nil {
		return config.OnAppRedraw
	}
	return config.OnRedraw
}

// Waker posts one redraw event to the native event loop from any goroutine.
// An adapter binds its thread-safe post primitive when its loop starts and
// unbinds it before teardown; waking while unbound is a no-op. It needs no
// goroutine, so an idle application owns no parked reader.
//
// With a spacing set (SetSpacing), wakes land on the frame grid: a wake that
// comes sooner than one spacing after the last redraw began is held until the
// spacing has passed, and every wake that comes while one is held joins it. A
// producer that wakes faster than the display can show therefore costs one
// redraw per frame, not one per wake. A wake after a quiet spell is posted at
// once, and a window nobody wakes owns no timer. Wakes made after one was posted
// and before its redraw began join it.
//
// A wake may say what it is for (WakeFor). The reasons of the wakes a redraw
// answers are merged and handed to it by Redrawing, for the frame trace.
type Waker struct {
	mu   sync.Mutex
	wake func()
	// bindHook is called outside the lock after Bind installs a post primitive.
	// It is the hook of the loop that bound last: a waker has one post
	// primitive, so an Invalidator belongs to one window.
	bindHook func()
	// reasons are those of the wakes since the last redraw began.
	reasons frametrace.Reason

	spacing time.Duration
	// last is when the last redraw began; zero before the first.
	last time.Time
	// timer holds a wake until the grid reaches due; held is set from the wake it
	// holds until it posts or a redraw takes its place. A timer callback that was
	// already running when the wake it held was dropped finds held clear, or due
	// still ahead if another wake has been held since.
	timer *time.Timer
	held  bool
	due   time.Time
	// posted is set from the moment a wake is handed to the adapter until a redraw
	// begins; a wake made meanwhile joins it. postedAt bounds that: an adapter that
	// dropped a post without redrawing must not silence every wake after it.
	posted   bool
	postedAt time.Time
	// retry sends a posted wake again when no redraw begins within postedStale.
	// An adapter may take the post and never deliver it, and the wake it carried
	// is then lost until another wake happens to come; the last wake of a quiet
	// window has no other. retries bounds the attempts, so a window that cannot
	// process events holds no endless timer.
	retry   *time.Timer
	retries int
}

// postedStale is how long a posted wake is trusted to be on its way.
const postedStale = 250 * time.Millisecond

// postRetryLimit bounds the times one posted wake is sent again: an adapter
// that drops every post must not keep a timer running for the life of the
// window.
const postRetryLimit = 4

// Bind installs the adapter's post primitive.
func (waker *Waker) Bind(wake func()) {
	waker.mu.Lock()
	waker.wake = wake
	hook := waker.bindHook
	waker.mu.Unlock()
	if hook != nil {
		hook()
	}
}

// SetBindHook sets a function Bind calls after it installs a post primitive:
// what asked for a wake before the loop could deliver one asks again. It
// replaces the function set before, as Bind replaces the primitive.
func (waker *Waker) SetBindHook(hook func()) {
	waker.mu.Lock()
	waker.bindHook = hook
	waker.mu.Unlock()
}

// Unbind removes the post primitive and waits for an in-flight Wake.
func (waker *Waker) Unbind() {
	waker.mu.Lock()
	waker.wake = nil
	waker.posted = false
	waker.reasons = 0
	waker.dropHeld()
	waker.stopRetry()
	waker.mu.Unlock()
}

// SetSpacing puts wakes on a grid of the given spacing, measured from the start of each redraw
// (Redrawing); zero, the default, posts every wake at once.
func (waker *Waker) SetSpacing(spacing time.Duration) {
	waker.mu.Lock()
	defer waker.mu.Unlock()
	if waker.spacing == spacing {
		return
	}
	waker.spacing = spacing
	// A monitor change must not leave a pending wake on the old grid.
	// Keep its reasons and re-evaluate the deadline under the posting lock.
	if waker.held {
		waker.dropHeld()
		waker.schedule()
	} else if spacing == 0 {
		waker.posted = false
		waker.stopRetry()
	}
	if spacing == 0 {
		waker.last = time.Time{}
	}
}

// Redrawing records that a redraw is starting, and returns the reasons of the wakes it
// answers. The caller makes it before it reads what background work published, so a wake
// made after it asks for another redraw, and one held from before it is not needed any more:
// this redraw reads what that wake was for.
func (waker *Waker) Redrawing() frametrace.Reason {
	waker.mu.Lock()
	reasons := waker.reasons
	waker.reasons = 0
	if waker.spacing > 0 {
		waker.last = time.Now()
		waker.posted = false
		waker.dropHeld()
		waker.stopRetry()
	}
	waker.mu.Unlock()
	return reasons
}

// dropHeld forgets a held wake; the lock is held.
func (waker *Waker) dropHeld() {
	if waker.held {
		waker.held = false
		waker.timer.Stop()
	}
}

// Wake requests one OnRedraw call on the window thread.
func (waker *Waker) Wake() { waker.WakeFor(0) }

// WakeFor is Wake for a reason, which the redraw's frame trace reports.
func (waker *Waker) WakeFor(reason frametrace.Reason) {
	waker.mu.Lock()
	defer waker.mu.Unlock()
	if waker.wake == nil {
		return
	}
	waker.reasons |= reason
	waker.schedule()
}

// schedule posts or holds the merged request with the lock held.
func (waker *Waker) schedule() {
	if waker.spacing == 0 {
		waker.wake()
		return
	}
	now := time.Now()
	if waker.held || (waker.posted && now.Sub(waker.postedAt) < postedStale) {
		return
	}
	if !waker.last.IsZero() {
		due := waker.last.Add(waker.spacing)
		if wait := due.Sub(now); wait > 0 {
			waker.held = true
			waker.due = due
			if waker.timer == nil {
				waker.timer = time.AfterFunc(wait, waker.release)
			} else {
				waker.timer.Reset(wait)
			}
			return
		}
	}
	waker.post(now)
}

// post hands a wake to the adapter; the lock is held.
func (waker *Waker) post(now time.Time) {
	waker.retries = 0
	waker.handToAdapter(now)
}

// handToAdapter gives the adapter one post and arranges its retry; the lock is
// held.
func (waker *Waker) handToAdapter(now time.Time) {
	waker.posted, waker.postedAt = true, now
	waker.armRetry()
	waker.wake()
}

// stopRetry forgets a pending retry; the lock is held.
func (waker *Waker) stopRetry() {
	if waker.retry != nil {
		waker.retry.Stop()
	}
}

// armRetry asks for the posted wake to be sent again if no redraw begins; the
// lock is held.
func (waker *Waker) armRetry() {
	if waker.retry == nil {
		waker.retry = time.AfterFunc(postedStale, waker.retryPost)
		return
	}
	waker.retry.Reset(postedStale)
}

// retryPost sends a posted wake again when the adapter took it but no redraw
// began within postedStale: the event was dropped, and nothing else may ask for
// the frame it carried.
func (waker *Waker) retryPost() {
	waker.mu.Lock()
	defer waker.mu.Unlock()
	if !waker.posted || waker.wake == nil {
		return
	}
	if waker.retries >= postRetryLimit {
		return
	}
	waker.retries++
	waker.handToAdapter(time.Now())
}

// release posts the held wake when the grid reaches it, unless that wake was dropped meanwhile.
func (waker *Waker) release() {
	waker.mu.Lock()
	defer waker.mu.Unlock()
	if waker.held && !time.Now().Before(waker.due) && waker.wake != nil {
		waker.held = false
		waker.post(time.Now())
	}
}

// WindowMode selects native window chrome.
type WindowMode uint8

const (
	// WindowTitled is the standard titled window with traffic lights.
	WindowTitled WindowMode = iota
	// WindowFrameless hides all window chrome including traffic lights.
	WindowFrameless
	// WindowCustomTitlebar keeps traffic lights but extends content full
	// height behind a transparent titlebar; the strip of Config.TitlebarHeight
	// at the top acts as a drag region, and on macOS the traffic lights are
	// centered in it.
	WindowCustomTitlebar
	// WindowPanel is a transient popup beside a status item: no chrome, not
	// listed among the application's windows, above other windows, taking
	// keyboard focus without bringing the rest of the application forward. It
	// closes itself when it loses focus, and OnClosed reports that.
	WindowPanel
	// WindowPreview is the picture of something being dragged: no chrome, a
	// transparent background, above other windows, not listed among the
	// application's windows, never taking focus and ignoring the pointer, so
	// whatever is under it still gets every event. Adapters that cannot make
	// one refuse it. WindowMover moves it.
	WindowPreview
	// WindowNotification is an interactive, non-activating desktop popup.
	WindowNotification
)

// DefaultTitlebarHeight is the custom titlebar strip, in logical pixels, of a
// configuration that does not set one: the height of the system's own titlebar,
// so the traffic lights stay where the system puts them.
const DefaultTitlebarHeight = 28

// TitlebarStrip is the height of the custom titlebar strip in logical pixels.
func (config Config) TitlebarStrip() float32 {
	if config.TitlebarHeight <= 0 {
		return DefaultTitlebarHeight
	}
	return config.TitlebarHeight
}

// CloseRequestHandler decides whether the window may close. Call allow to
// close immediately (now or later); never calling it keeps the window open.
type CloseRequestHandler func(allow func())

// TextInput describes one native text editor surface. The current M2 adapter
// deliberately supports one focused editor while the multi-view runtime API is
// still being designed.
type TextInput struct {
	// Target identifies the focused Canvas hit. Geometry can change while an
	// input method is composing; a different target must end that composition
	// even when both fields have identical text and presentation. Standalone
	// platform clients may leave it zero when they have only one editor.
	Target   gfx.ID
	X        float32
	Y        float32
	Width    float32
	Height   float32
	FontSize float32
	Weight   float32
	Face     gfx.FontFace
	// FontGeneration is the canvas font generation the text is drawn in
	// (gfx.Canvas.FontGeneration). The platform holds a picture of the editor, so a
	// field already on screen has to be drawn again when the fonts change under it.
	FontGeneration uint32
	// Alignment places a fitted line inside the field. It is a physical edge:
	// AlignLeft, AlignCenter or AlignRight, already resolved for the text's
	// direction. A caller holding an AlignStart or AlignEnd passes it through
	// ResolveTextAlignment first, which is what a viva window does, so that a
	// right-to-left line is not silently drawn left-aligned. Terminal and
	// self-placed inputs ignore it.
	Alignment gfx.Alignment
	// Layer keeps native editor visuals in the component's compositing layer.
	Layer     uint16
	Multiline bool
	// Secure makes the platform draw masked characters and keep the real
	// text out of any service that would read it back, as a password field.
	Secure bool
	// Terminal makes the editor a preedit surface for a character-cell
	// terminal: text in the fixed-pitch font, no caret and no selection, and
	// keys that are not text delivered as raw key events (see KeyEvent.Text).
	Terminal bool
	MonoFace gfx.MonoFace
	// CopyOverride makes Copy/Cut use CopyText instead of the native selection.
	CopyOverride bool
	// CopyRectangular requests column-selection clipboard metadata on Windows.
	CopyRectangular bool
	// CopyText is evaluated only for a non-secure Copy/Cut action. A nil callback
	// or empty result leaves the clipboard and document unchanged.
	CopyText func() string
	// CanCut is checked before a Cut reads the selection or writes the clipboard.
	// A nil callback allows ordinary cuts. It must not mutate the editor.
	CanCut func() bool
	// CellWidth is the width of one cell of the terminal's grid, in logical pixels:
	// gfx.Canvas.MonoCellSize for the input's FontSize and MonoFace. A Terminal input's
	// preedit is drawn on that pitch and its caret and underline are measured by it, so
	// the composition stands where the committed text will. Other inputs leave it 0.
	CellWidth float32
	// Baseline, when nonzero, is the row of a terminal input, counted from the top of the
	// field in logical pixels, on which the cell's glyphs stand (gfx.Canvas.MonoBaseline):
	// the composition stands on the same row as the grid's committed text. Other inputs
	// leave it 0 and stand on LabelBaseline.
	Baseline float32
	// AltSendsEscape routes printable Alt/Option chords in a Terminal input to
	// raw key delivery, with the base character in KeyEvent.Text.
	AltSendsEscape bool
	// KeyReleases makes a Terminal input deliver the whole keyboard as raw
	// presses and releases: modifier keys, printable keys (with Text, unless an
	// input method consumed them), and a release for each press. Release
	// events carry the Code of their press.
	KeyReleases bool
	// DisableIME keeps the host's input method off the window while this input
	// is focused, the way a remote-desktop client does: the keys the method
	// would take, and the hotkeys that switch it, belong to the machine on the
	// other side of the surface, which runs its own input method. The runtime
	// also sets it while a Secure field is masked, so keys reach a password
	// as the keyboard layout types them. Text events still arrive if a method
	// commits anyway, so a paste keeps working. Implemented on macOS, Windows
	// and Linux.
	DisableIME bool
	// NavigationKeys asks Up, Down, PageUp and PageDown to reach the
	// application as raw key events while the field is focused, while
	// cursor placement, selection, Home/End and IME remain native.
	NavigationKeys bool
	// EnterRouting asks Return to reach the application as a raw key event
	// while the field is focused, instead of inserting a line break: a
	// completion popup open over the field takes it to choose a candidate.
	// The field stays multi-line, so its layout, painting, paste folding and
	// accessibility are unchanged, and an input method still owns Return
	// while it composes. An application toggles it per frame while the
	// popup is open and off again when the popup closes, so newline editing
	// resumes.
	EnterRouting bool
	// Placed says the field lays its rows out itself (gfx.TextPlacement): the
	// application places the caret from the pointer, so the platform editor must
	// not (it knows one line only), and the keys that move between rows (Up,
	// Down, Home, End, Page Up and Down, Command with Left and Right) reach the
	// application as key events unless an input method is composing.
	// CaretX..CaretHeight is where the field painted its caret, in logical window
	// pixels, for input-method windows; a zero height means the platform's own
	// reckoning.
	Placed                                  bool
	CaretX, CaretY, CaretWidth, CaretHeight float32
	Color                                   Color
	State                                   TextState
	OnEvent                                 TextHandler
	// HideNativeOverlays keeps the platform editor's caret and selection
	// invisible while preserving text input, IME and clipboard behavior.
	// Canvas components that draw those overlays themselves set it.
	HideNativeOverlays bool
	// PointerPlacement says the application places a caret and selection for
	// pointer events, because it paints the text at geometry the native editor
	// does not know (for example, a horizontally scrolled single-line field).
	PointerPlacement bool
}

// ClipboardState presents the application-owned selection only for a non-secure
// Copy/Cut action ('c' or 'x'). Other actions keep the native editing state.
func (input TextInput) ClipboardState(action byte) TextState {
	if action != 'c' && action != 'x' || !input.CopyOverride || input.Secure {
		return input.State
	}
	value := ""
	if input.CopyText != nil {
		value = input.CopyText()
	}
	return TextState{Value: value, Selection: text.Range{End: utf8.RuneCountInString(value)}}
}

func (input TextInput) CutAllowed() bool {
	return !input.Secure && !input.State.Composing && (input.CanCut == nil || input.CanCut())
}

// TextState is the complete platform-neutral state mirrored by NSTextInputClient.
type TextState struct {
	index textIndex
	// SelectionReversed preserves the moving end of a backwards selection.
	SelectionReversed bool
	Value             string
	Selection         text.Range
	Composition       text.Range
	Composing         bool
	// TentativeComposition snapshots the editor's explicit opt-in capability,
	// independently of whether it currently has visible marked text.
	TentativeComposition bool
	// Redraw asks for a frame after this event although the editor itself looks
	// the same: the application changed something else on screen in response, a
	// terminal drawing typed text ahead of the server's echo. It is not part of
	// the mirrored editor state and is cleared again before the next event.
	Redraw bool
	// CompositionIdentity compares ownership without retaining an editor.
	CompositionIdentity text.CompositionIdentity
}

// TextInputPresentationChanged reports whether applying a native text event
// requires the application and native editor to be redrawn. A terminal uses
// the native editor only for IME preedit, so ordinary committed text that goes
// straight to the terminal program changes no local presentation.
func TextInputPresentationChanged(terminal bool, previous, next TextState) bool {
	return !terminal || next.Redraw || previous.WithoutRedraw() != next.WithoutRedraw()
}

// WithoutRedraw is the state with its redraw request cleared, for comparing what
// the editor shows.
func (state TextState) WithoutRedraw() TextState {
	state.Redraw = false
	return state
}

// TextEventKind identifies a native text-system mutation.
type TextEventKind uint8

const (
	TextInsert TextEventKind = iota + 1
	TextSetMarked
	TextUnmark
	TextCommandEvent
	TextSetSelection
	// TextPaste is one pasteboard edit. An ordinary editor keeps it as a
	// separate undo unit; a terminal decides how to forward it (for example
	// inside bracketed-paste markers).
	TextPaste
	// TextPasteNoText reports a paste asked for while the pasteboard holds no text.
	// It edits nothing: an editor that takes text only ignores it. An application
	// whose field accepts more than text (a chat box that takes a screenshot) reads
	// the other formats itself, with ClipboardImagePNG. Terminals never receive it.
	TextPasteNoText
	// TextCancelComposition is an explicit input-method cancellation. It restores
	// the text and selection the composition replaced and adds no history. An
	// ordinary empty marked string is not this event.
	TextCancelComposition
)

// TextCommand identifies keyboard editing commands emitted by AppKit.
type TextCommand uint8

const (
	TextDeleteBackward TextCommand = iota + 1
	TextDeleteForward
	TextMoveLeft
	TextMoveRight
	TextMoveLeftAndModifySelection
	TextMoveRightAndModifySelection
	TextInsertNewline
	TextInsertTab
	// TextInsertLineBreak is a line break the user asked for without ending the
	// entry: Shift+Enter (and Option or Control+Enter on macOS). Where Enter means
	// "submit" in a multi-line field, this is the key that adds a line. An editor
	// that does not tell them apart inserts a newline for both.
	TextInsertLineBreak
	TextUndo
	TextRedo
	TextSelectAll
	TextMoveLineStart
	TextMoveLineEnd
	TextMoveLineStartAndModifySelection
	TextMoveLineEndAndModifySelection
	TextMoveDocumentStart
	TextMoveDocumentEnd
	TextMoveDocumentStartAndModifySelection
	TextMoveDocumentEndAndModifySelection
	TextMoveWordLeft
	TextMoveWordRight
	TextMoveWordLeftAndModifySelection
	TextMoveWordRightAndModifySelection
	TextDeleteWordBackward
	TextDeleteWordForward
	// TextDeleteToLineStart and TextDeleteToLineEnd remove the text between the
	// caret and the start or end of its line (Command+Backspace and
	// Command+Delete on macOS).
	TextDeleteToLineStart
	TextDeleteToLineEnd
)

// TextEvent contains rune-indexed ranges. MarkedSelection is relative to Text.
type TextEvent struct {
	Kind TextEventKind
	// Rectangular belongs to the same snapshot as the pasted text.
	Rectangular     bool
	Text            string
	Selection       text.Range
	MarkedSelection text.Range
	Replacement     text.Range
	HasReplacement  bool
	Command         TextCommand
	// CompositionPhase is authoritative only for an enabled editor. The zero
	// value preserves the legacy event route and rune replacement coordinates.
	CompositionPhase    text.CompositionPhase
	ReplacementUTF16    text.UTF16Range
	HasReplacementUTF16 bool
}

// TextHandler applies one native edit and returns the complete new state.
type TextHandler func(TextEvent) (TextState, error)

// Apply routes one platform text event into editor. The algorithm is the
// window contract's (window.TextEvent.Apply), which the application's own events
// take too: the kinds and commands are the same values, so this converts the
// ranges and delegates.
func (event TextEvent) Apply(editor *text.Editor) bool {
	return window.TextEvent{
		Kind:                window.TextEventKind(event.Kind),
		Rectangular:         event.Rectangular,
		Text:                event.Text,
		Selection:           windowRange(event.Selection),
		MarkedSelection:     windowRange(event.MarkedSelection),
		Replacement:         windowRange(event.Replacement),
		HasReplacement:      event.HasReplacement,
		Command:             window.TextCommand(event.Command),
		CompositionPhase:    event.CompositionPhase,
		ReplacementUTF16:    event.ReplacementUTF16,
		HasReplacementUTF16: event.HasReplacementUTF16,
	}.Apply(editor)
}

func windowRange(value text.Range) window.TextRange {
	return window.TextRange{Start: value.Start, End: value.End}
}

// TextHistoryCommand recognizes the conventional primary-modifier undo and
// redo chords. Applications see shortcuts first; an unhandled chord reaches a
// focused ordinary text field, while terminals keep their own Control+Z.
func TextHistoryCommand(event KeyEvent) (TextCommand, bool) {
	primary := event.Modifiers & (input.ModifierControl | input.ModifierMeta)
	if primary != input.ModifierControl && primary != input.ModifierMeta || event.Modifiers&input.ModifierAlt != 0 {
		return 0, false
	}
	text := event.Text
	if text == "Z" {
		text = "z"
	} else if text == "Y" {
		text = "y"
	}
	switch text {
	case "z":
		if event.Modifiers&input.ModifierShift != 0 {
			return TextRedo, true
		}
		return TextUndo, true
	case "y":
		if event.Modifiers&input.ModifierShift == 0 {
			return TextRedo, true
		}
	}
	return 0, false
}

// EditorState snapshots a text.Editor for transfer to the native input system.
func EditorState(editor *text.Editor) TextState {
	composition, composing := editor.Composition()
	return TextState{
		Value:                editor.String(),
		Selection:            editor.Selection(),
		SelectionReversed:    editor.Selection().Start != editor.Selection().End && editor.Caret() == editor.Selection().Start,
		Composition:          composition,
		Composing:            composing,
		TentativeComposition: editor.TentativeCompositionEnabled(),
		CompositionIdentity:  editor.TentativeCompositionIdentity(),
	}.WithEditorIndex(editor)
}

// appearanceObserver is who hears that the system's light or dark preference may
// have changed. The application layer sets it once someone watches.
var appearanceObserver atomic.Pointer[func()]

// SetAppearanceObserver sets what NotifyAppearanceChanged calls. Nil stops it.
func SetAppearanceObserver(observer func()) {
	if observer == nil {
		appearanceObserver.Store(nil)
	} else {
		appearanceObserver.Store(&observer)
	}
	watchChanged()
}

// NotifyAppearanceChanged is for adapters: they call it on the event-loop
// thread when the system's appearance setting may have changed, as the system
// says so (a notification, a settings message) or, where it does not, when the
// window gains focus. The observer reads the setting itself and ignores a call
// that changed nothing, so an adapter may call it for more than it is sure of.
func NotifyAppearanceChanged() {
	if observer := appearanceObserver.Load(); observer != nil {
		(*observer)()
	}
}
