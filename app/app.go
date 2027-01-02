// Package app owns the small public lifecycle surface for Viva applications.
package app

import (
	"fmt"
	"sync/atomic"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platform"
)

const (
	defaultTitle  = "Viva"
	defaultWidth  = 960
	defaultHeight = 600
)

// Color is a linear RGBA color.
type Color struct {
	Red   float64
	Green float64
	Blue  float64
	Alpha float64
}

// Renderer selects how a desktop window draws its scene.
type Renderer uint8

const (
	// RendererAuto uses the platform default, allowing software fallback.
	RendererAuto Renderer = Renderer(platform.RendererAuto)
	// RendererGPU requires hardware acceleration. Missing hardware is an
	// error even when a software device can implement the same graphics API.
	RendererGPU Renderer = Renderer(platform.RendererGPU)
	// RendererCPU uses software drawing (WARP on Windows).
	RendererCPU Renderer = Renderer(platform.RendererCPU)
)

// WindowMode selects native window chrome.
type WindowMode uint8

const (
	// WindowTitled is the standard titled window with traffic lights.
	WindowTitled WindowMode = iota
	// WindowFrameless hides all window chrome including traffic lights.
	WindowFrameless
	// WindowCustomTitlebar keeps traffic lights but extends content full
	// height behind a transparent titlebar. The window is moved from the move
	// regions the page declares (gfx.Canvas.MoveRegion, ui.Box.MovesWindow),
	// and from nowhere else.
	WindowCustomTitlebar
	// WindowPanel is a transient popup beside a status item: no chrome, above
	// other windows, taking keyboard focus without bringing the rest of the
	// application forward. Set Config.Anchor to the StatusClick's anchor. It
	// closes itself when it loses focus; OnClosed reports that, and OnCloseRequest
	// is not asked.
	WindowPanel
	// WindowNotification opens a desktop popup that accepts pointer input and
	// stays open when focus changes. On Windows, macOS and X11 it requests the
	// bottom-right of the pointer monitor's work area without taking keyboard
	// focus. Mark the parts the user may drag with gfx.Canvas.MoveRegion or
	// ui.Box.MovesWindow and save Frame's X and Y for Config.Origin.
	// On Windows and macOS, an Anchor takes precedence over Origin and
	// places the notification beside the status item.
	// On native Wayland, the compositor decides placement, stacking and
	// keyboard focus. Use SendNotification for a system-managed notification.
	WindowNotification WindowMode = WindowMode(platform.WindowNotification)
)

// WindowChrome controls the decorations of a WindowCustomTitlebar window.
// HideControls hides the window buttons (including macOS traffic lights) and
// makes the canvas's titlebar height and insets zero. HideBorder hides Viva's
// inner stroke or the Windows system border, not system shadows or rounding.
// The two flags are independent; the zero value keeps both defaults.
type WindowChrome = platform.WindowChrome

// Config describes the initial native window.
type Config struct {
	// Renderer applies to this window and its headless screenshots.
	// Explicit selections override the rendering environment variables.
	Renderer Renderer
	Title    string
	// Class is the name a Linux desktop uses to match the window to its launcher
	// entry (the X11 WM_CLASS, which a .desktop file names in StartupWMClass), so
	// the taskbar shows the application's icon. Empty means the executable's file
	// name, which is what viva package writes into the entry.
	Class string
	// TaskbarRelaunchName gives the Windows taskbar a stable display name and
	// makes it relaunch the current executable without arguments. Set this with
	// Class for an app that can run without a registered shell shortcut. Empty
	// leaves relaunching to the shell. Other platforms ignore it.
	TaskbarRelaunchName string
	// Icon is the application's picture where the desktop shows one for a window:
	// the taskbar and Alt+Tab on Windows, the taskbar and title bar on X11. A
	// packaged application has its icon in its bundle, installer or launcher
	// entry; Icon is for the program run without one, and for Windows, where a
	// running window's taskbar button asks the window and not the shortcut. On
	// macOS it sets the Dock icon only when the program is not in an .app bundle,
	// whose own icon stays. Zero means none.
	Icon   WindowIcon
	Width  int
	Height int
	// MinWidth and MinHeight limit user resizing of the content area, in logical
	// pixels, independently of display DPI. Zero leaves that axis unrestricted.
	// Native adapters cap these limits to the current screen's work area when it
	// is smaller. Initial dimensions below the requested minimum are enlarged.
	MinWidth  int
	MinHeight int
	// Origin, when set, is where the top-left of the content area opens, in
	// screen coordinates (see Window.Frame). Nil leaves the placement to the
	// system. It is a request: on Windows and macOS the content area lands there
	// (kept on a screen); an X11 window manager places the window's frame there,
	// so the content area sits below the title bar. Window.Frame reports where it
	// really is. WindowNotification restores to the nearest available monitor
	// and clamps to its work area. On Windows a notification's origin is in
	// physical desktop pixels, matching Frame's X and Y across mixed-DPI
	// displays. A Wayland compositor may ignore the requested position.
	Origin *gfx.Point
	// Maximized asks the window manager to open the window maximized on Windows
	// and Linux, while keeping Width, Height and Origin as its restored floating
	// bounds. Opening maximized reports it through OnMaximize, like maximizing
	// later does. Ignored on macOS, web, and WindowPanel.
	Maximized bool
	// StartHidden opens the window off screen, as Hide takes it there: it is
	// not shown, has no taskbar button, and takes no foreground until Show puts
	// it on screen. Window.Hidden reports true until then, Hide does nothing,
	// and the first Show runs OnShow. It is for an application started at login
	// that lives in the status area. Windows honors it (see
	// CapabilityWindowStartHidden); other platforms open the window shown. It
	// is ignored for WindowPanel and WindowNotification, and by Run and
	// RunCanvas, which return no Window to call Show on.
	StartHidden bool
	WindowMode  WindowMode
	// TitlebarHeight is the height in logical pixels of the strip the
	// application paints under a custom titlebar's traffic lights, where the
	// window buttons Viva draws sit and on macOS the traffic lights are centered.
	// It does not make the strip move the window: declare a move region for
	// that. Zero means 28,
	// the system titlebar's own height. It only applies to WindowCustomTitlebar.
	TitlebarHeight float32
	// TrafficLightScale scales native macOS traffic lights in a custom titlebar.
	// Values in (0, 1] shrink the controls around their original centers; zero
	// preserves the system size. Other platforms ignore this setting.
	TrafficLightScale float32
	// WindowControls styles the minimize, maximize and close buttons Viva draws at
	// the trailing end of a WindowCustomTitlebar's strip on Windows and Linux,
	// where the system draws none for a window without a titlebar; macOS has its
	// own and ignores this. It runs at every paint, so the buttons follow a theme
	// change. Nil, or a zero field, takes a color that suits ClearColor. Use
	// TitlebarInsets to keep your own content clear of the buttons.
	WindowControls func() WindowControlsStyle
	// WindowChrome is sampled on the window thread before each repaint of a
	// WindowCustomTitlebar window opened with RunCanvas or Application.OpenWindow.
	// Request a repaint after changing its result. Run samples it once on startup.
	// It does not change window bounds, move regions or fullscreen state. With
	// controls hidden the top edge stays resizable over content unless a hit
	// claims the edge. Nil keeps the usual controls and border.
	WindowChrome func() WindowChrome
	// Anchor places a WindowPanel or WindowNotification beside a status item.
	// Without one, a WindowPanel is centered on the screen.
	Anchor     StatusAnchor
	ClearColor Color
	// D3D11LegacyUploads uses UpdateSubresource for rectangles, drawing
	// constants and mutable label textures. The default uses a reusable
	// upload buffer and mapped writes to reduce driver memory overhead.
	// Windows reads this option when opening the window. Other platforms
	// ignore it.
	D3D11LegacyUploads bool
	// Transparent composites the window over the desktop: the part of the canvas
	// left at ClearColor's alpha shows what is behind the window. It makes a
	// ClearColor of zero mean fully transparent instead of the default fill, and
	// is how a window asks for per-pixel transparency at creation. Ask
	// CapabilityTransparentWindow first; where it is missing the window is
	// opaque and takes the default fill. On Linux the window must be a
	// WindowCustomTitlebar one. X11 requires XCB and a compositing manager.
	// OnTransparentChange reports whether transparency is active.
	Transparent bool
	// WindowTransparency selects per-pixel transparency at creation and after
	// each requested paint, on the window thread. It takes precedence over
	// Transparent on titled and custom-titlebar windows with
	// CapabilityDynamicWindowTransparency; other windows ignore it. A true
	// result uses a fully transparent clear. A false result uses ClearColor
	// as an opaque fill. On macOS the transparent mode omits the native shadow;
	// on Windows it uses a DirectComposition surface, and text uses ClearType
	// again while the clear is opaque.
	WindowTransparency func() bool
	// OnTransparentChange reports whether the desktop really shows through
	// once the window exists and when its transparency changes. It reports
	// false where Transparent could not be
	// honored at run time: a Linux desktop with no compositing manager, or a
	// window kind without an alpha surface. A window that asked for Transparent
	// then paints as if it were opaque. It runs on the window thread; update
	// paint state without blocking, and schedule a repaint.
	OnTransparentChange func(active bool)
	// WindowBorderColor is read on the window thread when painting a visible
	// border. Windows 11 uses it for the custom titlebar's system border; Windows 10
	// draws a one-device-pixel border, macOS a one-point border, and Linux a
	// canvas.BorderWidth(1) border (one device pixel at 100%-150%, two at 200%)
	// just inside the content edge while neither maximized nor fullscreen. Nil
	// uses ClearColor on Windows and draws no border on macOS or Linux. A
	// transparent or non-opaque color leaves the system's border on Windows 11
	// and draws no inner border on Windows 10, macOS or Linux. Other platforms
	// ignore it.
	WindowBorderColor func() Color
	// WindowBackdrop is read on the window thread after each paint. Windows
	// 11 22H2+ supports all materials; Windows 10 1809 through 11 21H2 supports
	// Acrylic through an undocumented accent policy. Other cases use ClearColor.
	// High contrast and disabled transparency suppress all materials; battery
	// saver suppresses Acrylic. Use an opaque ClearColor for a solid fallback.
	// Nil keeps the ordinary renderer. A non-nil callback opts into composition
	// at window creation, even if it initially returns BackdropNone, allowing
	// later material changes without rebuilding the application.
	WindowBackdrop func() BackdropStyle
	// WindowBlur asks the platform to blur what lies behind the window. It is
	// read on the window thread after each paint: Radius is in points where
	// CapabilityWindowBlurRadius is present (macOS), and elsewhere a positive
	// radius selects the system's own blur. Windows uses blur behind on older
	// builds and system Acrylic from Windows 11 22H2. Linux asks the compositor
	// for blur behind. The window must composite over the desktop for the blur
	// to show (see Transparent). Nil leaves the window unblurred.
	//
	// A non-nil callback opts a Windows window into composition at creation even
	// while it returns zero, so the blur can be turned on later. On Windows
	// WindowBackdrop takes precedence. High contrast, disabled transparency
	// and battery saver suppress blur. OnBackdropChange reports activation.
	WindowBlur func() BlurStyle
	// Watermark is an input-transparent native overlay above all content, including
	// web views. Unsupported native platforms ignore it; see CapabilityWindowWatermark.
	Watermark Watermark
	// OnBackdropChange reports API activation initially and when it changes.
	// Windows may still substitute a solid color. Other platforms do not call
	// it. Update paint state without blocking; a change schedules a repaint.
	OnBackdropChange func(active bool)
	// Paint, when set, repaints the whole canvas whenever the window size
	// changes. It runs on the window thread and must not block.
	Paint func(canvas *gfx.Canvas, size gfx.Size)
	// Tree is the identity tree the application's gfx.IDs are named in. Setting
	// it makes the window's canvas use it, so identities print as their paths in
	// logs and in the headless driver's replies. An application with only a few
	// controls may leave it nil.
	Tree *gfx.Tree
	// OnPointer receives normalized down, move, up, and exit events with the
	// current hit target and logical window coordinates. The moves of a drag may
	// be coalesced to the latest queued position, as the platform does natively,
	// so a handler follows the coordinates rather than the number of calls.
	// Returning Repaint asks for one synchronous paint; Handled suppresses the
	// click that press would complete and default caret placement for the event,
	// ending any pending default selection drag.
	OnPointer func(event gfx.PointerEvent) gfx.EventResult
	// OnKey receives normalized keyboard events for the focused hit target.
	// Handled suppresses built-in traversal, activation, and Escape dismissal.
	OnKey func(event gfx.KeyEvent) gfx.EventResult
	// OnShortcut receives printable keys with any modifiers. Unmodified keys are
	// offered after input-method processing on macOS and Linux, and on Windows
	// from the message loop before the input method sees them, except while a
	// composition is in progress. Control+Enter and Meta+Enter also arrive here
	// (event.Key is gfx.KeyEnter, event.Text empty), before a multiline field
	// turns them into a line break. Return Handled only for keys the application
	// owns; an unhandled chord continues through normal text and IME handling,
	// so Control+Enter still reaches the field as before. Other named keys
	// remain OnKey events. On Windows an ordinary (non-terminal, non-Placed)
	// text field that has focus takes the standard editing and clipboard chords
	// first, so the application does not see them there. While CaptureMenuKeys
	// reports true, a captured key is not passed on to text or the input method
	// when this callback returns unhandled, and unmodified keys are offered
	// during a composition too.
	// This callback runs on the window thread.
	OnShortcut func(event gfx.KeyEvent) gfx.EventResult
	// CaptureMenuKeys reports whether a transient menu owns the keyboard.
	// Windows routes its keys to OnShortcut (printable) or OnKey (named)
	// before IME processing, keeping the underlying text input and its
	// composition installed until the menu closes. A captured key never
	// reaches text or the input method: an unhandled key is dropped, a held
	// key repeats with Repeat set, and a named key the runtime cannot express
	// is swallowed. The callback runs on the window thread and must not change
	// state. It does nothing outside Windows, and if the system refuses the
	// keyboard hook the keys are delivered as usual. Also supported by Driver.
	CaptureMenuKeys func() bool
	// OnModifierTap receives a modifier key that was pressed and released on its
	// own (see gfx.ModifierTapEvent), which OnKey never sees outside a terminal
	// that asked for the whole keyboard. It is how an application builds
	// gestures such as pressing Shift twice. Setting it makes the window report
	// modifier presses and releases to the runtime; it changes nothing else:
	// text input and input methods behave as before. Handled and Repaint apply
	// as for OnKey.
	OnModifierTap func(event gfx.ModifierTapEvent) gfx.EventResult
	// OnFocusLost is called when the window loses the keyboard to another window
	// or application, after the keys that were down are released. It is how an
	// application saves or hides what only makes sense while it has the user's
	// attention. Its Repaint asks for a new frame. Native windows only.
	OnFocusLost func() gfx.EventResult
	// OnScroll receives normalized pixel deltas and the hovered hit target.
	// Handled suppresses the window's default canvas scroll offset.
	OnScroll func(event gfx.ScrollEvent) gfx.EventResult
	// ForwardWheel, when set, receives a wheel gesture the application did not
	// use, so an embedding page can scroll instead. Setting it makes the page
	// own the default scroll: only a gesture the application handled scrolls
	// the canvas. It is a browser deployment option and is ignored on native
	// platforms.
	ForwardWheel func(deltaX, deltaY float32)
	// OnFileDrop receives files dragged from the system over this window: the
	// pointer entering and moving with them (FileDropOver), leaving
	// (FileDropLeave), and the drop. Each event carries the hit under the point;
	// returning Handled says that hit takes files, which the system shows to the
	// user. On Windows only the drop is reported. Unset, the window accepts no
	// files and the system refuses the drag.
	OnFileDrop func(event gfx.FileDropEvent) gfx.EventResult
	// OnResize runs on the window thread each time the window's content size
	// changes, right before the repaint it causes, with the new size in
	// logical pixels. Paint may only read state, so derive anything the new
	// size implies (a terminal's rows and columns, a pty's window size) here.
	// It is not called for the initial size, which is Width and Height, and a
	// development reload worker does not receive it.
	OnResize func(size gfx.Size)
	// OnFrameChange runs on the window thread when the window's content
	// rectangle moves or changes size on screen, with the same rectangle
	// Window.Frame reports at that moment. OnResize still runs first on a
	// size change, for layout. An application saves this rectangle, together
	// with the window's current size, to open its next window where this one
	// was; a live drag reports every intermediate position. On Linux and
	// Windows, reports are suppressed while the window is maximized so the
	// saved rectangle preserves the floating geometry for the next launch.
	OnFrameChange func(frame gfx.Rect)
	// OnMinimize runs on the window thread when the window is minimized or
	// restored, including by the system (the Dock, the taskbar, a window
	// manager key binding), not only by Viva's own window controls. It lets an
	// application stop work nobody can see, such as a remote desktop stream.
	// Hide is the application's own request and is not reported here.
	OnMinimize func(minimized bool)
	// OnShow runs when Window.Show puts back a window that Hide took off the
	// screen, a macOS Dock reopen included. It runs inside Show, before the
	// window is back on screen, so what it changes is in the first frame the
	// user sees; an application that sets it calls Show on the window thread,
	// where menus, status-item clicks and reopen requests already run. Showing
	// a window that is on screen, or one restored from minimized, does not call
	// it. It lets an application put back what a window should hold whenever it
	// is shown, such as the document a window that hides on close reopens with.
	OnShow func()
	// OnPinch receives two fingers pinching the window: its begin, each change and its end.
	// Only a touch screen and a touchpad that can pinch send them; the event says where the
	// fingers are, how far apart they are against the start and since the last event, and the
	// hit under them. Handled keeps the pinch from doing anything else (nothing does by
	// default), and Repaint asks for a frame.
	OnPinch func(event gfx.PinchEvent) gfx.EventResult
	// OnActivate runs on the window thread when the top-level window becomes
	// the active window, including when the user switches back from another
	// application. Moving focus between editors inside the window does not
	// call it. It lets an application refresh data that may have gone stale
	// while the window was in the background, without polling.
	OnActivate func()
	// OnDeactivate runs on the window thread when the top-level window stops
	// being the active window, after the keys that were down are released. It
	// is how an application saves or hides what only makes sense while it has
	// the user's attention. Its Repaint asks for a new frame. Moving focus
	// between editors inside the window does not call it, and the Web target
	// does not report it.
	OnDeactivate func() gfx.EventResult
	// OnMaximize runs on the window thread when the window is maximized or
	// restored on Windows and Linux, including by the system (the window
	// manager, the taskbar, or a keyboard shortcut), not only by Viva's own
	// window controls, and once when a window opens maximized. On macOS,
	// windows zoom or enter full screen instead, and this callback is not
	// invoked.
	OnMaximize func(maximized bool)

	// OnFullscreen runs on the window thread after the host observes a
	// fullscreen transition, including changes initiated by the system.
	// Window.Fullscreen already reflects the new state; Viva repaints afterward.
	OnFullscreen func(fullscreen bool)
	// TextInput resolves the currently focused text-field hit into one
	// application-owned native editor. Returning nil disables native editing.
	// The callback runs on the window thread after painting.
	TextInput TextInputProvider
	// TextMenu asks for the menu a text field opens on a secondary press: the
	// system's own on macOS and Windows, with these words. Nil leaves it to the
	// page, which draws one of its own where the platform has none to show.
	// The words are read when the menu opens, so a language change reaches it.
	TextMenu *TextMenuLabels
	// OnCloseRequest, when set, intercepts window close (the red traffic
	// light). Call allow to close the window immediately or later; never
	// calling it keeps the window open.
	OnCloseRequest func(allow func())
	// OnClosed runs exactly once on the window thread after native resources
	// stop receiving events. Release window-owned application resources here.
	OnClosed func()
	// Invalidator, when set, lets other goroutines request a repaint with
	// Invalidate. Unset, no wake-up machinery exists. It belongs to one window:
	// two windows given the same one wake the loop of the last that opened,
	// and none once that one has closed. A development reload worker ignores
	// it.
	Invalidator *Invalidator
	// Delivery, when set, lets other goroutines hand work to the window thread
	// with Post and PostLatest; its updates run before OnWake. It belongs to
	// one window, once: a second window given the same Delivery while the
	// first is open is a mistake and panics, and a window given one that has
	// ended gets none. A multi-window application uses Application.Delivery
	// instead, the one its loop owns. A development reload worker ignores it.
	Delivery *Delivery
	// OnWake runs on the window thread right before each repaint that
	// Invalidate, a Delivery update, a running transition, a text event or an
	// application callback requested, after the updates the Delivery queued.
	// It runs on every such wake, a transition's frames and every keystroke
	// included, so it is for state the window thread advances itself; a result
	// of background work is handed over with Delivery.Post, which applies it
	// once.
	// It runs for a window nobody can see too (hidden, minimized, or covered, where
	// the platform says so), which is not painted: the frame it missed is painted
	// once the window shows again, so a status icon can be refreshed from here.
	OnWake func()
	// wake is what a redraw handler runs before it paints: the Delivery's
	// drain and OnWake as they are then, and whether application code ran.
	// attached says attachDelivery has wrapped the callbacks.
	wake     *wakeState
	attached bool
	// Web, when set, lets the window host pages of the system's web engine (see WebHost). It is
	// filled when the window opens; a platform that cannot host pages makes WebHost.Open fail
	// with ErrUnsupported.
	Web *WebHost
	// Reload contains optional development-only state migration hooks. Normal
	// release runs never call them and do not link the reload coordinator.
	Reload ReloadConfig
	// onReopen routes a native reopen request through the owning Window.Show.
	onReopen func()
}

// ReloadConfig explicitly snapshots application-owned state across a
// development worker replacement. The runtime preserves window, focus,
// pointer, and scroll state independently.
type ReloadConfig struct {
	Snapshot func() ([]StateSlot, error)
	Restore  func([]StateSlot) error
}

// StateSlot is one bounded, versioned application state value. Keys must be
// stable and unique. Data encoding is application-owned and should be kept
// small; the development protocol rejects oversized aggregate state.
type StateSlot struct {
	Key     uint64
	Version uint32
	Data    []byte
}

func (config Config) normalize() (Config, error) {
	switch config.Renderer {
	case RendererAuto, RendererCPU, RendererGPU:
	default:
		return Config{}, fmt.Errorf("app: invalid renderer %d", config.Renderer)
	}
	watermark, err := config.Watermark.normalized()
	if err != nil {
		return Config{}, err
	}
	config.Watermark = watermark
	if config.Title == "" {
		config.Title = defaultTitle
	}
	if config.Width == 0 {
		config.Width = defaultWidth
	}
	if config.Height == 0 {
		config.Height = defaultHeight
	}
	if config.Width < 1 || config.Height < 1 {
		return Config{}, fmt.Errorf("app: window dimensions must be positive, got %dx%d", config.Width, config.Height)
	}
	if config.MinWidth < 0 || config.MinHeight < 0 {
		return Config{}, fmt.Errorf("app: minimum window dimensions must not be negative")
	}
	config.Width = max(config.Width, config.MinWidth)
	config.Height = max(config.Height, config.MinHeight)

	if err := config.Icon.validate(); err != nil {
		return Config{}, err
	}

	if !Supports(CapabilityTransparentWindow) {
		config.Transparent = false
	}
	config.StartHidden = startsHidden(config)
	color := config.ClearColor
	if color == (Color{}) && config.WindowMode != windowPreview && !config.Transparent {
		config.ClearColor = Color(platform.DefaultClearColor())
	} else if !validColor(color) {
		return Config{}, fmt.Errorf("app: clear color components must be between 0 and 1")
	}

	return config, nil
}

// startsHidden reports whether a window opened with config stays off screen
// until Show: Config.StartHidden where the build honors it, for a window mode
// that is not shown on its own. Window.Hidden and the platform adapter must
// agree on this, so both ask here.
func startsHidden(config Config) bool {
	if !config.StartHidden || !Supports(CapabilityWindowStartHidden) {
		return false
	}
	switch config.WindowMode {
	case WindowPanel, WindowNotification, windowPreview:
		return false
	}
	return true
}

func validColor(color Color) bool {
	return validComponent(color.Red) &&
		validComponent(color.Green) &&
		validComponent(color.Blue) &&
		validComponent(color.Alpha)
}

func validComponent(value float64) bool {
	return value >= 0 && value <= 1
}

// originPoint is Origin's value, or the zero point when none is set.
func (config Config) originPoint() gfx.Point {
	if config.Origin == nil {
		return gfx.Point{}
	}
	return *config.Origin
}

// wakeState is what a window's redraw handlers share: its Delivery, whether it
// has ended, and whether the OnWake it ran called the application's callback.
type wakeState struct {
	delivery *Delivery
	ended    atomic.Bool
	woke     bool // the window thread's, for the length of one redraw's OnWake
}

// wakeFunc is what a redraw handler runs before it paints: the Delivery's
// drain and OnWake, and whether application code ran. OnWake is read when it
// runs, so a callback wrapped after the window was set up is called; a window
// with no OnWake of its own runs none, and its paints stay what they were
// asked for.
func (config *Config) wakeFunc() func() bool {
	state := config.wake
	if state == nil && config.OnWake == nil {
		return nil
	}
	return func() bool {
		if state != nil && state.ended.Load() {
			return false
		}
		ran := false
		if state != nil && state.delivery != nil {
			ran = state.delivery.drainUpdates()
		}
		if config.OnWake != nil {
			if state != nil {
				state.woke = false
			}
			config.OnWake()
			if state != nil && state.woke {
				ran = true
			} else if state == nil {
				ran = true
			}
		}
		return ran
	}
}

// closeDelivery ends the window's Delivery when the window did not: an entry
// point that returns without the window having closed.
func (config *Config) closeDelivery() {
	if state := config.wake; state != nil && state.delivery != nil && !state.ended.Load() {
		state.ended.Store(true)
		state.delivery.close()
	}
}
