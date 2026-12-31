//go:build darwin || windows || linux || (js && wasm)

package app

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/frametrace"
	"github.com/vivaui/viva/internal/input"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/scene"
	"github.com/vivaui/viva/text"
)

// ErrNoTextInput is returned by Driver.Type and the editing shortcuts when no
// text field has keyboard focus.
var ErrNoTextInput = errors.New("app: no focused text field")

// ErrNoTerminal is returned by Driver.Chord when no terminal has the keyboard.
var ErrNoTerminal = errors.New("app: no focused terminal")

// Driver runs an application without a window: the same painter, input router,
// focus rules and text-input path a native window drives, fed by explicit
// calls instead of operating-system events, with an animation clock that only
// moves when told to. It exists so tools and tests can operate an application
// and look at it without opening anything on the user's screen.
//
// Output is a Snapshot: the retained primitives, labels, native-editor overlay,
// hit regions and focus. Turning a Snapshot into pixels is the job of the
// platform's offscreen renderer (see package headless).
//
// A Driver is not safe for concurrent use. Background goroutines reach it only
// through Config.Invalidator, exactly as with a window; the wake is applied the
// next time the driver is called (or by Pump).
type Driver struct {
	// textMenu is the system text menu the last press opened, until it is chosen from or dismissed.
	textMenu *platform.TextMenuRequest
	config   Config
	canvas   *gfx.Canvas
	painter  *painter
	// hosted says the window's input and system calls are real (see HostedDriver).
	hosted bool
	// onWake, when set, is told of every wake besides Wakes.
	onWake func()
	// wakeFn is what a redraw runs before it paints: the Delivery's drain and
	// OnWake, and whether application code ran.
	wakeFn func() bool

	// buttonHeld says a pointer button the driver pressed is still down: a move
	// then drags, the only move a drag out of the window can start from.
	buttonHeld bool

	// origin is where Config.Origin put the content area; MoveWindow changes it
	// as a window manager would.
	origin            gfx.Point
	minimized         bool
	fullscreen        bool
	fullscreenRestore gfx.Rect
	fullscreenMonitor gfx.Rect
	monitorMu         sync.Mutex
	monitors          []Monitor
	// fullscreenSpan is whether the fullscreen window covers every monitor;
	// fullscreenSpanTarget is what the request in progress asks for.
	fullscreenSpan          bool
	fullscreenSpanTarget    bool
	fullscreenDisplay       string
	fullscreenDisplayTarget string
	fullscreenChanging      bool
	fullscreenTarget        bool
	frameMu                 sync.Mutex
	frame                   gfx.Rect

	now       time.Duration
	animating bool
	frameDue  time.Duration // virtual time the next requested frame is due
	// frameReasons are the reasons of the frame requests the due frame answers,
	// for the frame trace.
	frameReasons frametrace.Reason
	wake         atomic.Bool
	wakeSent     chan struct{}

	// modifierKeys is the modifier keys KeyDown holds, one bit per
	// gfx.KeyShiftLeft..ui.KeyMetaRight.
	modifierKeys uint8
	// A menu press may close the menu. Its repeats and release still belong to it.
	menuKeys map[uint32]bool

	clipboard      string
	notifications  []Notification
	notificationMu sync.Mutex
	openedURL      string
	hasOpenedURL   bool
	openedPath     string
	hasOpenedPath  bool
	openedWith     [2]string
	hasOpenedWith  bool
	// openedInBrowser is the file OpenPathInBrowser was last given.
	openedInBrowser         string
	hasOpenedInBrowser      bool
	openedSchemeSettings    string
	hasOpenedSchemeSettings bool
	releases                []func()
	closed                  bool
	appearanceOpen          bool
	clipboardRectangular    bool
	clipboardSensitive      bool
	clipboardGeneration     uint64

	system                   driverSystem
	openFilesResponses       [driverOpenFilesQueueSize]driverOpenPathsResponse
	openFilesHead            int
	openFilesCount           int
	lastOpenFilesRequest     OpenFileOptions
	hasOpenFilesRequest      bool
	openDirectoryResponses   [driverOpenDirectoryQueueSize]driverOpenPathsResponse
	openDirectoryHead        int
	openDirectoryCount       int
	lastOpenDirectoryRequest OpenDirectoryOptions
	hasOpenDirectoryRequest  bool
	saveFileResponses        [driverSaveFileQueueSize]driverSaveFileResponse
	saveFileHead             int
	saveFileCount            int
	lastSaveFileRequest      SaveFileOptions
	hasSaveFileRequest       bool
	lastSaveFileCheckbox     SaveFileCheckbox
	hasSaveFileCheckbox      bool
}

// NewDriver creates a driver for config, painting into canvas (a fresh canvas
// when nil). Config.Invalidator is bound before the first paint, so a wake the
// application makes while that paint runs is kept for the next Pump. The first
// frame has been painted when it returns. The calling goroutine is the
// window's thread until Close, which must be called on it: it is locked to its
// thread meanwhile, as Run locks the thread of a window.
func NewDriver(config Config, canvas *gfx.Canvas) (*Driver, error) {
	return newDriver(config, canvas, false, nil)
}

func newDriver(config Config, canvas *gfx.Canvas, hosted bool, onWake func()) (*Driver, error) {
	normalized, err := config.normalize()
	if err != nil {
		return nil, err
	}
	normalized.attachDelivery()
	// A driver that is not made leaves no Delivery bound behind it.
	if canvas == nil {
		canvas = &gfx.Canvas{}
	}
	driver := &Driver{config: normalized, canvas: canvas, hosted: hosted, onWake: onWake, wakeSent: make(chan struct{}, 1),
		origin: normalized.originPoint(), wakeFn: normalized.wakeFunc()}
	driver.frame = gfx.Rect{X: driver.origin.X, Y: driver.origin.Y, Width: float32(normalized.Width), Height: float32(normalized.Height)}

	liveDrivers.Acquire()
	// The driver is the window, and the goroutine that opens it its thread, as
	// Run's is: a tracked value is read and written there, and the check of
	// that (ui.Host.ThreadID) compares kernel threads, which an unlocked
	// goroutine moves between. Close unlocks it.
	runtime.LockOSThread()
	// The first paint runs the application's code: if it panics, give back what
	// the driver holds before the panic goes on, so a failed test leaves no
	// driver behind.
	built := false
	defer func() {
		if !built {
			driver.Close()
		}
	}()
	// Bind before the first paint: the application's first paint can start an
	// effect that finishes at once, and a wake with nothing bound is dropped.
	// requestWake touches only state made above, so this is safe before the
	// painter exists, and Close unbinds on every failure path below.
	if invalidator := driver.config.Invalidator; invalidator != nil {
		invalidator.waker.Bind(driver.requestWake)
	}
	// The first paint happens below: it must already see the driver's appearance,
	// not ask the machine (which, off the main thread, may never answer).
	enterDriverAppearance()
	driver.appearanceOpen = true
	driver.bindWindowTransparency()
	// Motion preferences are the user's, not the test's: run animations.
	canvas.SetReduceMotion(false)

	driver.painter, err = newPainterWithClock(canvas, &driver.config, func() time.Duration { return driver.now })
	if err != nil {
		driver.Close()
		return nil, err
	}
	if hosted {
		driver.painter.setClipboardText = func(value string) { _ = SetClipboardText(value) }
		driver.painter.clipboardReader = ClipboardText
		driver.painter.enableTextMenu(false)
	} else {
		driver.painter.setClipboardText = func(value string) {
			driver.SetClipboard(value)
		}
		driver.painter.clipboardReader = func() (string, error) { return driver.clipboard, nil }
		// The driver stands for a platform with the system's text menu, so a test
		// sees what an application asking for one gets; it shows the menu itself.
		driver.painter.enableTextMenu(true)
	}
	driver.painter.setCursor = func(Cursor) error { return nil }
	driver.painter.setCursorImage = func(*gfx.CursorImage) error { return nil }
	driver.painter.scheduleFrame = func(delay time.Duration, reason frametrace.Reason) {
		due := driver.now + delay
		if !driver.animating || due < driver.frameDue {
			driver.frameDue = due
		}
		driver.animating = true
		driver.frameReasons |= reason
	}
	driver.painter.scheduleIfAnimating()
	if !hosted {
		if err := driver.registerSystem(); err != nil {
			driver.Close()
			return nil, err
		}
	}
	built = true
	// A window that opens maximized reports it like one maximized later, so an
	// application hears the same state from every adapter.
	if normalized.Maximized && normalized.OnMaximize != nil {
		normalized.OnMaximize(true)
	}
	return driver, nil
}

// bindWindowTransparency lets the offscreen window exercise the same clear
// and notification contract without a native compositor.
func (driver *Driver) bindWindowTransparency() {
	if driver.config.WindowTransparency == nil {
		return
	}
	config := &driver.config
	state := (platform.Config{
		WindowMode: platform.WindowMode(config.WindowMode), WindowTransparency: config.WindowTransparency,
		ClearColor: platform.Color(config.ClearColor),
	}).DynamicTransparency()
	if !state.Enabled() {
		return
	}
	apply := func() {
		config.ClearColor = Color(state.Clear())
		if config.OnTransparentChange != nil {
			config.OnTransparentChange(state.Active())
		}
	}
	apply()
	paint := config.Paint
	config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
		if paint != nil {
			paint(canvas, size)
		}
		if state.Update() {
			apply()
		}
	}
}

// Close detaches the driver from its Invalidator and releases its resources.
func (driver *Driver) Close() {
	if driver.closed {
		return
	}
	driver.closed = true
	runtime.UnlockOSThread()
	if driver.painter != nil && driver.painter.trace != nil {
		driver.painter.trace.Closed()
	}
	liveDrivers.Release()
	if driver.appearanceOpen {
		leaveDriverAppearance()
	}
	driver.unregisterSystem()
	if driver.config.Invalidator != nil {
		driver.config.Invalidator.waker.Unbind()
	}
	for _, release := range driver.releases {
		release()
	}
	driver.releases = nil
	if driver.config.OnClosed != nil {
		driver.config.OnClosed()
	}
}

func (driver *Driver) requestWake() {
	driver.wake.Store(true)
	select {
	case driver.wakeSent <- struct{}{}:
	default:
	}
	if driver.onWake != nil {
		driver.onWake()
	}
}

// Wakes receives a value whenever a background goroutine asked for a repaint
// since the last Pump. Tools use it to sleep until there is something to apply.
func (driver *Driver) Wakes() <-chan struct{} { return driver.wakeSent }

// Pump applies a pending background repaint request, the way a window would on
// its next loop turn: OnWake runs, then the application repaints. Every input
// method pumps first, so state published by another goroutine is visible to the
// event that follows.
func (driver *Driver) Pump() error { return driver.pump(0) }

// A due frame and a pending wake share one paint. Keep both reasons so a
// timer cannot reuse the last declaration over an application update.
func (driver *Driver) pump(reasons frametrace.Reason) error {
	driver.activateSystem()
	if driver.wake.Swap(false) {
		if invalidator := driver.config.Invalidator; invalidator != nil {
			reasons |= invalidator.waker.Redrawing()
		}
	} else if reasons == 0 {
		return nil
	}
	return driver.redraw(reasons)
}

// redraw is the window's redraw handler: OnWake, then a repaint for reasons.
func (driver *Driver) redraw(reasons frametrace.Reason) error {
	if driver.wakeFn != nil && driver.wakeFn() {
		reasons |= frametrace.Invalidate // application code ran before this paint
	}
	_, err := driver.painter.repaint(reasons)
	return err
}

// Transitioning reports whether a transition is in flight: the last paint asked
// for the next frame at display cadence. A display that changes slowly (a
// spinner stepping every 125 ms) asks later and does not count, so waiting for
// the application to come to rest ends even with one on screen.
func (driver *Driver) Transitioning() bool {
	return driver.animating && driver.frameDue <= driver.now
}

// Now is the driver's virtual time, which starts at zero.
func (driver *Driver) Now() time.Duration { return driver.now }

// Paint processes work other goroutines posted and paints one frame now. A
// test that changed what a view shows from outside it, without input, calls it
// to see the result without moving the clock.
func (driver *Driver) Paint() error {
	if err := driver.Pump(); err != nil {
		return err
	}
	return driver.redraw(frametrace.Invalidate)
}

// Advance moves virtual time forward by duration, repainting at frame cadence
// while an animation is in flight and applying background wakes. An idle
// application repaints nothing, as in a window.
func (driver *Driver) Advance(duration time.Duration) error {
	end := driver.now + duration
	for driver.now < end {
		step := min(frameInterval, end-driver.now)
		driver.now += step
		if err := driver.Pump(); err != nil {
			return err
		}
		if driver.animating && driver.now >= driver.frameDue {
			driver.animating = false
			reasons := driver.frameReasons
			driver.frameReasons = 0
			// A due frame reaches the application the way the window's timer
			// does: OnWake first, then the repaint.
			if err := driver.redraw(reasons); err != nil {
				return err
			}
		}
	}
	return nil
}

// Resize changes the content size in logical pixels and repaints.
func (driver *Driver) Resize(width, height int) error {
	if width < 1 || height < 1 {
		return fmt.Errorf("app: window dimensions must be positive, got %dx%d", width, height)
	}
	if err := driver.Pump(); err != nil {
		return err
	}
	driver.storeFrame(gfx.Rect{X: driver.origin.X, Y: driver.origin.Y, Width: float32(width), Height: float32(height)})
	_, err := driver.painter.resize(platform.Size{Width: float32(width), Height: float32(height)})
	if err == nil && driver.config.OnFrameChange != nil && !driver.fullscreen {
		driver.config.OnFrameChange(driver.Frame())
	}
	return err
}

func (driver *Driver) pointer(kind platform.PointerEventKind, x, y float32, button gfx.PointerButton, clicks int) error {
	if err := driver.Pump(); err != nil {
		return err
	}
	switch kind {
	case platform.PointerDown:
		driver.buttonHeld = true
	case platform.PointerUp, platform.PointerCancel:
		driver.buttonHeld = false
	}
	origin := driver.origin
	_, err := driver.painter.pointerEvent(platform.PointerEvent{
		Kind: kind, Button: button, Modifiers: driver.heldModifiers(), X: x, Y: y, ScreenX: origin.X + x, ScreenY: origin.Y + y, ClickCount: clicks,
	})
	if err == nil && driver.painter.textMenuNative {
		if request, ok := driver.painter.takeTextMenu(); ok {
			// Keep only an actual menu alive. Taking the address of the
			// result variable makes even a move with no menu escape.
			menu := request
			driver.textMenu = &menu
		}
	}
	return err
}

// Frame is the window's content area in screen coordinates: where Config.Origin
// or the last MoveWindow put it (the screen's corner when neither), at the
// window's current size. Frame alone is safe to call from another goroutine.
func (driver *Driver) Frame() gfx.Rect {
	driver.frameMu.Lock()
	frame := driver.frame
	driver.frameMu.Unlock()
	return frame
}

func (driver *Driver) storeFrame(frame gfx.Rect) {
	driver.frameMu.Lock()
	driver.frame = frame
	driver.frameMu.Unlock()
}

// MoveWindow places the content area at a screen point, as dragging the window
// would, and reports the new frame to OnFrameChange.
func (driver *Driver) MoveWindow(x, y float32) error {
	if err := driver.Pump(); err != nil {
		return err
	}
	if driver.fullscreen {
		return nil
	}
	driver.origin = gfx.Point{X: x, Y: y}
	driver.storeFrame(gfx.Rect{X: x, Y: y, Width: driver.painter.size.Width, Height: driver.painter.size.Height})
	if driver.config.OnFrameChange != nil {
		driver.config.OnFrameChange(driver.Frame())
	}
	return nil
}

// SetMinimized reports the window as minimized or restored, as the window
// manager would, and calls OnMinimize.
func (driver *Driver) SetMinimized(minimized bool) error {
	if err := driver.Pump(); err != nil {
		return err
	}
	if driver.minimized == minimized {
		return nil
	}
	driver.minimized = minimized
	if driver.config.OnMinimize != nil {
		driver.config.OnMinimize(minimized)
	}
	return nil
}

// ActivateWindow reports the window as activated, as the window manager would
// when the user switches back to it, and calls OnActivate. A closed driver
// reports nothing.
func (driver *Driver) ActivateWindow() error {
	if err := driver.Pump(); err != nil {
		return err
	}
	if !driver.closed && driver.config.OnActivate != nil {
		driver.config.OnActivate()
	}
	return driver.Pump()
}

// Minimized reports the state SetMinimized last reported.
func (driver *Driver) Minimized() bool { return driver.minimized }

// SetMaximized reports the window as maximized or restored, as the window
// manager would, and calls OnMaximize.
func (driver *Driver) SetMaximized(maximized bool) error {
	if err := driver.Pump(); err != nil {
		return err
	}
	if driver.painter.maximized == maximized {
		return nil
	}
	driver.painter.maximized = maximized
	if driver.config.OnMaximize != nil {
		driver.config.OnMaximize(maximized)
	}
	return nil
}

// Maximized reports whether the window is maximized: the state it opened in, then
// what SetMaximized last reported.
func (driver *Driver) Maximized() bool { return driver.painter != nil && driver.painter.maximized }

// HitTest returns the front-most enabled interaction target at a logical-pixel
// point. It applies the same focus-scope and blocking-region rules as pointer
// input without moving the pointer or repainting.
func (driver *Driver) HitTest(x, y float32) (gfx.ID, bool) {
	return driver.painter.focus.Router().HitTest(x, y)
}

// PressAt reports what a press at a point would do in a custom-titlebar window:
// whether the platform moves the window from there, now or once the pointer
// drags, or the application takes the press. It applies the same rules as the
// platform's own question, so a test can assert that a title bar moves the window
// and that a menu's backdrop over it still takes the press.
func (driver *Driver) PressAt(x, y float32) PressKind {
	return driver.painter.pressAt(x, y)
}

// Move moves the pointer to a point in logical pixels.
func (driver *Driver) Move(x, y float32) error {
	return driver.pointer(platform.PointerMove, x, y, gfx.PointerButtonNone, 0)
}

// Leave moves the pointer out of the window.
func (driver *Driver) Leave() error {
	return driver.pointer(platform.PointerExit, 0, 0, gfx.PointerButtonNone, 0)
}

// Cancel ends the press the way the platform does when it takes the press for
// itself, as a custom titlebar starting a window move: no release follows, and
// the application's press ends here.
func (driver *Driver) Cancel() error {
	return driver.pointer(platform.PointerCancel, 0, 0, gfx.PointerButtonNone, 0)
}

// TouchDown puts finger id on the screen at a point, TouchMove moves it and
// TouchUp lifts it. The runtime handles these events just like touchscreen
// input in a window. A press waits for its tap
// timeout, a finger that moves pans and flings, and one held still is a
// secondary press. Advance moves the time a finger is held.
func (driver *Driver) TouchDown(id int32, x, y float32) error {
	return driver.touch(platform.PointerDown, id, x, y)
}

// TouchMove moves finger id to a point.
func (driver *Driver) TouchMove(id int32, x, y float32) error {
	return driver.touch(platform.PointerMove, id, x, y)
}

// TouchUp lifts finger id at a point.
func (driver *Driver) TouchUp(id int32, x, y float32) error {
	return driver.touch(platform.PointerUp, id, x, y)
}

func (driver *Driver) touch(kind platform.PointerEventKind, id int32, x, y float32) error {
	if err := driver.Pump(); err != nil {
		return err
	}
	origin := driver.origin
	_, err := driver.painter.pointerEvent(platform.PointerEvent{
		Kind: kind, Button: gfx.PointerButtonPrimary, Modifiers: driver.heldModifiers(), X: x, Y: y,
		ScreenX: origin.X + x, ScreenY: origin.Y + y, Device: gfx.PointerTouch, PointerID: id,
	})
	return err
}

// Press presses a pointer button at a point (moving there first) as a lone
// click.
func (driver *Driver) Press(x, y float32, button gfx.PointerButton) error {
	return driver.PressCount(x, y, button, 1)
}

// PressCount presses a button as the clicks-th press of a click sequence (2
// for the second press of a double click), the way the operating system
// reports it.
func (driver *Driver) PressCount(x, y float32, button gfx.PointerButton, clicks int) error {
	if err := driver.Move(x, y); err != nil {
		return err
	}
	return driver.pointer(platform.PointerDown, x, y, button, max(clicks, 1))
}

// Release releases a pointer button at a point, as the lone click's release.
func (driver *Driver) Release(x, y float32, button gfx.PointerButton) error {
	return driver.ReleaseCount(x, y, button, 1)
}

// ReleaseCount releases a button with the count of the press it ends.
func (driver *Driver) ReleaseCount(x, y float32, button gfx.PointerButton, clicks int) error {
	return driver.pointer(platform.PointerUp, x, y, button, max(clicks, 1))
}

// Click moves to a point and presses and releases the primary button.
func (driver *Driver) Click(x, y float32) error {
	return driver.ClickCount(x, y, 1)
}

// ClickButton moves to a point and presses and releases the given button once:
// gfx.PointerButtonSecondary is the right button, whose press opens context menus.
func (driver *Driver) ClickButton(x, y float32, button gfx.PointerButton) error {
	if err := driver.PressCount(x, y, button, 1); err != nil {
		return err
	}
	return driver.ReleaseCount(x, y, button, 1)
}

// DoubleClick clicks twice at a point in quick succession: the second press
// and release carry a click count of 2.
func (driver *Driver) DoubleClick(x, y float32) error {
	return driver.ClickCount(x, y, 2)
}

// ClickCount performs a click sequence of the given length (1 for a click, 2
// for a double click, 3 for a triple click); each press and release carries
// its position in the sequence.
func (driver *Driver) ClickCount(x, y float32, clicks int) error {
	for press := 1; press <= max(clicks, 1); press++ {
		if err := driver.PressCount(x, y, gfx.PointerButtonPrimary, press); err != nil {
			return err
		}
		if err := driver.ReleaseCount(x, y, gfx.PointerButtonPrimary, press); err != nil {
			return err
		}
	}
	return nil
}

// Scroll delivers a scroll gesture at a logical-pixel window point. Positive
// deltas reveal content below and to the right. Target and Viewport are derived
// from the current frame; the other fields are delivered as supplied.
func (driver *Driver) Scroll(event gfx.ScrollEvent) error {
	if err := driver.Pump(); err != nil {
		return err
	}
	_, err := driver.painter.scroll(platform.ScrollEvent{
		Modifiers: event.Modifiers | driver.heldModifiers(), X: event.X, Y: event.Y,
		DeltaX: event.DeltaX, DeltaY: event.DeltaY, Pages: event.Pages, Precise: event.Precise,
	})
	return err
}

// Drop delivers a drag of files from the system: a hover (FileDropOver) at a
// point, its end (FileDropLeave), or the drop with its paths. It reports whether
// the hit under the point took the files.
func (driver *Driver) Drop(event gfx.FileDropEvent) (bool, error) {
	if err := driver.Pump(); err != nil {
		return false, err
	}
	_, accepted, err := driver.painter.fileDrop(platform.FileDropEvent{
		Phase: platform.FileDropPhase(event.Phase), X: event.X, Y: event.Y, Paths: event.Paths,
	})
	return accepted, err
}

// editing reports whether a native text editor is active.
func (driver *Driver) editing() bool {
	return driver.painter.textEnabled && driver.painter.activeText != nil
}

// heldModifiers is the modifiers KeyDown is holding.
func (driver *Driver) heldModifiers() gfx.Modifiers {
	var modifiers gfx.Modifiers
	for key := gfx.KeyShiftLeft; key <= gfx.KeyMetaRight; key++ {
		if driver.modifierKeys&(1<<(key-gfx.KeyShiftLeft)) != 0 {
			modifiers |= key.Modifier()
		}
	}
	return modifiers
}

// HoldsKeys reports whether the focused terminal asked for presses and releases
// (TextInput.KeyReleases), the case in which KeyDown and KeyUp deliver key
// events with their Release flag.
func (driver *Driver) HoldsKeys() bool { return driver.painter.keysWanted() }

// driverKeyCode is the Code a driven key has: stable between its press and release.
func driverKeyCode(key gfx.Key, character string) uint32 {
	if key != gfx.KeyUnknown {
		return 0x10000 + uint32(key)
	}
	for _, r := range strings.ToLower(character) {
		return uint32(r)
	}
	return 0
}

// driverTyped is the text a driven printable key types: the character, in capitals
// while Shift is held. Shift with a symbol key has no layout to consult here.
func driverTyped(key gfx.Key, character string, modifiers gfx.Modifiers) string {
	if key != gfx.KeyUnknown || modifiers&(gfx.ModifierControl|gfx.ModifierMeta|gfx.ModifierAlt) != 0 {
		return ""
	}
	if modifiers&gfx.ModifierShift != 0 {
		return strings.ToUpper(character)
	}
	return character
}

func (driver *Driver) menuKey(key gfx.Key, character string, modifiers gfx.Modifiers) error {
	event := platform.KeyEvent{Key: key, Modifiers: modifiers, Text: strings.ToLower(character)}
	if key == gfx.KeyUnknown {
		_, _, err := driver.painter.shortcut(event)
		return err
	}
	_, err := driver.painter.key(event)
	return err
}

// KeyDown presses a key and keeps it down until KeyUp, as a person holding it
// would. Modifier keys (gfx.KeyShiftLeft and the like) stay held for every pointer,
// scroll and key the driver delivers meanwhile, so Shift-click and Ctrl-click
// work. A focused terminal that asked for releases (HoldsKeys) gets the press as
// a KeyEvent: a named key by Key, a printable key by Text, which character
// names; any other focus gets the key as Key or Chord would deliver it, and
// KeyUp then does nothing.
func (driver *Driver) KeyDown(key gfx.Key, character string) error {
	if err := driver.Pump(); err != nil {
		return err
	}
	if key.IsModifier() {
		driver.modifierKeys |= 1 << (key - gfx.KeyShiftLeft)
	}
	modifiers := driver.heldModifiers()
	code := driverKeyCode(key, character)
	if driver.menuKeys[code] {
		return nil
	}
	if driver.painter.menuCapturesKeys() && !key.IsModifier() {
		if driver.menuKeys == nil {
			driver.menuKeys = make(map[uint32]bool)
		}
		driver.menuKeys[code] = true
		return driver.menuKey(key, character, modifiers)
	}
	if !driver.HoldsKeys() {
		switch {
		case key.IsModifier():
			if driver.painter.onModifierTap == nil {
				return nil
			}
			// A window reports a lone modifier to the runtime when the application
			// listens for taps (Config.OnModifierTap), and to nothing else.
			_, err := driver.painter.key(platform.KeyEvent{
				Key: input.Key(key), Modifiers: input.Modifiers(modifiers), Code: driverKeyCode(key, ""),
			})
			return err
		case key != gfx.KeyUnknown:
			return driver.Key(key, modifiers)
		case modifiers&(gfx.ModifierControl|gfx.ModifierMeta|gfx.ModifierAlt) != 0:
			return driver.Chord(modifiers, character)
		}
		if driver.config.OnShortcut != nil {
			if err := driver.Chord(modifiers, character); err != ErrNoTerminal {
				return err
			}
		}
		return driver.Type(character)
	}
	text := strings.ToLower(character)
	if key == gfx.KeyUnknown && driver.config.OnShortcut != nil && !driver.painter.nativeText.State.Composing {
		_, handled, err := driver.painter.shortcut(platform.KeyEvent{Modifiers: modifiers, Text: text})
		if err != nil || handled {
			return err
		}
	}
	if key == gfx.KeyUnknown && modifiers&gfx.ModifierAlt != 0 && modifiers&(gfx.ModifierControl|gfx.ModifierMeta) == 0 &&
		!driver.painter.nativeText.AltSendsEscape {
		// Without Alt-as-Meta the text system owns the chord, as in a window.
		return driver.textEvent(platform.TextEvent{Kind: platform.TextInsert, Text: character})
	}
	_, err := driver.painter.key(platform.KeyEvent{
		Key: key, Modifiers: modifiers, Text: text, Code: driverKeyCode(key, character),
		Typed: driverTyped(key, character, modifiers),
	})
	return err
}

// KeyUp releases a key KeyDown pressed. A key that is not down is ignored.
func (driver *Driver) KeyUp(key gfx.Key, character string) error {
	if err := driver.Pump(); err != nil {
		return err
	}
	if key.IsModifier() {
		driver.modifierKeys &^= 1 << (key - gfx.KeyShiftLeft)
	}
	code := driverKeyCode(key, character)
	if driver.menuKeys[code] {
		delete(driver.menuKeys, code)
		return nil
	}
	if !driver.HoldsKeys() && !(key.IsModifier() && driver.painter.onModifierTap != nil) {
		return nil
	}
	_, err := driver.painter.key(platform.KeyEvent{
		Release: true, Modifiers: driver.heldModifiers(), Code: driverKeyCode(key, character),
	})
	return err
}

// DeactivateWindow reports the window as deactivated, as the window manager
// would when the user switches away, and calls OnDeactivate after the keys
// that were down are released. A closed driver reports nothing.
func (driver *Driver) DeactivateWindow() error {
	if err := driver.Pump(); err != nil {
		return err
	}
	driver.modifierKeys = 0
	if _, err := driver.painter.deactivate(); err != nil {
		return err
	}
	return driver.Pump()
}

// LoseFocus makes the window lose the keyboard, as switching to another
// application does: keys held down are released first. Modifiers held by
// KeyDown are forgotten with them.
func (driver *Driver) LoseFocus() error {
	if err := driver.Pump(); err != nil {
		return err
	}
	driver.modifierKeys = 0
	clear(driver.menuKeys)
	_, err := driver.painter.focusLost()
	return err
}

// terminal reports whether the focused text input is a terminal's raw keyboard.
func (driver *Driver) terminal() bool {
	return driver.editing() && driver.painter.nativeText.Terminal
}

// Key delivers a key press with its modifiers. While a text field is being
// edited the key goes where a native window would send it: Tab, Escape,
// function keys (and Enter in a single-line field) to the application, other
// keys to the text system. A terminal gets every named key raw, as gfx.KeyEvents.
func (driver *Driver) Key(key gfx.Key, modifiers gfx.Modifiers) error {
	if err := driver.Pump(); err != nil {
		return err
	}
	modifiers |= driver.heldModifiers()
	if driver.painter.menuCapturesKeys() {
		return driver.menuKey(key, "", modifiers)
	}
	if key == gfx.KeySpace && driver.config.OnShortcut != nil && !driver.painter.nativeText.State.Composing {
		_, handled, err := driver.painter.shortcut(platform.KeyEvent{Modifiers: modifiers, Text: " "})
		if err != nil || handled {
			return err
		}
	}
	if key == gfx.KeyEnter && modifiers&(gfx.ModifierControl|gfx.ModifierMeta) != 0 {
		// As on a window: Control+Enter is offered to the application before the
		// text system, which would make a line break of it.
		event := platform.KeyEvent{Key: input.KeyEnter, Modifiers: input.Modifiers(modifiers)}
		if platform.ShortcutCandidate(event) {
			if _, handled, err := driver.painter.shortcut(event); err != nil || handled {
				return err
			}
		}
	}
	if driver.terminal() {
		return driver.terminalKey(key, modifiers, "")
	}
	if driver.editing() && driver.painter.nativeText.State.Composing && key == gfx.KeyEnter &&
		modifiers&(gfx.ModifierControl|gfx.ModifierMeta) == 0 {
		// While an input method composes, Return belongs to it: a native window
		// hands the key to the input context, which commits the candidate instead
		// of inserting a line break (see viva_text_input_should_interpret_key).
		// A headless window has no input context to ask, so it commits what the
		// composition holds, which leaves the same text and no newline.
		return driver.textEvent(platform.TextEvent{Kind: platform.TextUnmark})
	}
	if modifiers == 0 && driver.enterRoutingKey(key) {
		_, err := driver.painter.key(platform.KeyEvent{Key: key, Modifiers: modifiers})
		return err
	}
	if driver.editing() && key != gfx.KeyTab && key != gfx.KeyEscape && (key != gfx.KeyEnter || driver.painter.nativeText.Multiline) {
		if driver.navigationKey(key) || driver.rowKey(key, modifiers) || key >= gfx.KeyF1 && key <= gfx.KeyF12 {
			_, err := driver.painter.key(platform.KeyEvent{Key: key, Modifiers: modifiers})
			return err
		}
		return driver.textKey(key, modifiers)
	}
	_, err := driver.painter.key(platform.KeyEvent{Key: key, Modifiers: modifiers})
	return err
}

// enterRoutingKey reports whether Return reaches the application as a raw key
// event because the focused field asked for EnterRouting: a completion popup
// open over the field takes it to choose a candidate. The field stays
// multi-line, so this changes only the Return dispatch, not its layout, paste
// folding or accessibility, and an input method that is composing keeps
// Return (the check above has already taken it).
func (driver *Driver) enterRoutingKey(key gfx.Key) bool {
	text := &driver.painter.nativeText
	return driver.editing() && key == gfx.KeyEnter && text.EnterRouting && !text.State.Composing
}

// navigationKey reports whether a key moves between choices outside the focused
// field (such as a dropdown, autocomplete list or command palette) when the field
// requested NavigationKeys.
func (driver *Driver) navigationKey(key gfx.Key) bool {
	text := &driver.painter.nativeText
	if !text.NavigationKeys || text.State.Composing {
		return false
	}
	switch key {
	case gfx.KeyUp, gfx.KeyDown, gfx.KeyPageUp, gfx.KeyPageDown:
		return true
	}
	return false
}

// rowKey reports whether a key moves between the rows of the focused field,
// which lays them out itself: the platform's text system knows one line, so
// these reach the application as key events unless an input method is composing
// (platform.TextInput.Placed).
func (driver *Driver) rowKey(key gfx.Key, modifiers gfx.Modifiers) bool {
	text := &driver.painter.nativeText
	if !text.Placed || text.State.Composing {
		return false
	}
	switch key {
	case gfx.KeyUp, gfx.KeyDown, gfx.KeyHome, gfx.KeyEnd, gfx.KeyPageUp, gfx.KeyPageDown:
		return true
	case gfx.KeyLeft, gfx.KeyRight:
		return modifiers&gfx.ModifierMeta != 0
	}
	return false
}

// terminalKey delivers a key to a focused terminal the way a native window
// does: a plain space is text unless the terminal requested Alt-as-Meta;
// everything else is a raw key event.
func (driver *Driver) terminalKey(key gfx.Key, modifiers gfx.Modifiers, text string) error {
	altRaw := modifiers&gfx.ModifierAlt != 0 && driver.painter.nativeText.AltSendsEscape &&
		!driver.painter.nativeText.State.Composing
	if key == gfx.KeySpace && modifiers&(gfx.ModifierControl|gfx.ModifierMeta) == 0 && !altRaw {
		return driver.textEvent(platform.TextEvent{Kind: platform.TextInsert, Text: " "})
	}
	_, err := driver.painter.key(platform.KeyEvent{Key: key, Modifiers: modifiers, Text: text})
	return err
}

// Chord delivers a modified printable character. Control and Meta chords are
// raw key events whose Text is the base character (Control+C is Key unknown,
// Text "c"). Alt is raw only when the focused terminal requested
// AltSendsEscape and no input-method composition is active. It fails unless a
// terminal has the keyboard. Characters typed with only Shift are text.
func (driver *Driver) Chord(modifiers gfx.Modifiers, character string) error {
	if err := driver.Pump(); err != nil {
		return err
	}
	if driver.painter.menuCapturesKeys() {
		return driver.menuKey(gfx.KeyUnknown, character, modifiers)
	}
	if driver.config.OnShortcut != nil && !driver.painter.nativeText.State.Composing {
		_, handled, err := driver.painter.shortcut(platform.KeyEvent{Modifiers: modifiers, Text: strings.ToLower(character)})
		if err != nil || handled {
			return err
		}
	}
	if !driver.terminal() {
		return ErrNoTerminal
	}
	raw := modifiers&(gfx.ModifierControl|gfx.ModifierMeta) != 0
	if modifiers&gfx.ModifierAlt != 0 && driver.painter.nativeText.AltSendsEscape &&
		!driver.painter.nativeText.State.Composing {
		raw = true
	}
	if !raw {
		return driver.textEvent(platform.TextEvent{Kind: platform.TextInsert, Text: character})
	}
	return driver.terminalKey(gfx.KeyUnknown, modifiers, strings.ToLower(character))
}

func (driver *Driver) textKey(key gfx.Key, modifiers gfx.Modifiers) error {
	editKey := platform.KeyEvent{Key: input.Key(key), Modifiers: input.Modifiers(modifiers)}
	if action := platform.TextClipboardAction(editKey); action != 0 {
		return driver.clipboardEdit(action)
	}
	if command, ok := platform.TextEditingCommand(editKey); ok {
		return driver.textEvent(platform.TextEvent{Kind: platform.TextCommandEvent, Command: command})
	}
	if command, ok := platform.AppleTextEditingCommand(editKey); ok {
		return driver.textEvent(platform.TextEvent{Kind: platform.TextCommandEvent, Command: command})
	}
	extend := modifiers&gfx.ModifierShift != 0
	var event platform.TextEvent
	switch key {
	case gfx.KeyBackspace:
		event = platform.TextEvent{Kind: platform.TextCommandEvent, Command: platform.TextDeleteBackward}
	case gfx.KeyDelete:
		event = platform.TextEvent{Kind: platform.TextCommandEvent, Command: platform.TextDeleteForward}
	case gfx.KeyLeft:
		command := platform.TextMoveLeft
		if extend {
			command = platform.TextMoveLeftAndModifySelection
		}
		event = platform.TextEvent{Kind: platform.TextCommandEvent, Command: command}
	case gfx.KeyRight:
		command := platform.TextMoveRight
		if extend {
			command = platform.TextMoveRightAndModifySelection
		}
		event = platform.TextEvent{Kind: platform.TextCommandEvent, Command: command}
	case gfx.KeyEnter:
		command := platform.TextInsertNewline
		if extend {
			command = platform.TextInsertLineBreak
		}
		event = platform.TextEvent{Kind: platform.TextCommandEvent, Command: command}
	case gfx.KeySpace:
		event = platform.TextEvent{Kind: platform.TextInsert, Text: " "}
	default:
		return nil // the text system has no command for this key
	}
	return driver.textEvent(event)
}

// textEvent applies one text-system event and redraws when its native
// presentation changed.
func (driver *Driver) textEvent(event platform.TextEvent) error {
	previous := driver.painter.nativeText.State
	next, err := driver.painter.onTextEvent(event)
	if err != nil {
		return err
	}
	if !platform.TextInputPresentationChanged(driver.painter.nativeText.Terminal, previous, next) {
		return nil
	}
	return driver.redrawText(frametrace.Text)
}

// redrawText is the repaint a text event asks for: it paints without running
// OnWake, as a window adapter does through Config.OnTextRedraw. The edit is
// already applied, and OnWake is for background work, not input; the input
// methods above pump that work first.
func (driver *Driver) redrawText(reasons frametrace.Reason) error {
	_, err := driver.painter.repaint(reasons)
	return err
}

// Type inserts text into the focused text field, replacing its selection.
func (driver *Driver) Type(value string) error {
	if err := driver.Pump(); err != nil {
		return err
	}
	if !driver.editing() {
		return ErrNoTextInput
	}
	return driver.textEvent(platform.TextEvent{Kind: platform.TextInsert, Text: value})
}

// Compose sets the input-method composition of the focused text field to value,
// as an input method does while the user types a pinyin syllable before choosing
// a candidate; an empty value ends the composition without committing anything.
// The caret sits at the end of the composition. Type commits text.
func (driver *Driver) Compose(value string) error {
	if err := driver.Pump(); err != nil {
		return err
	}
	if !driver.editing() {
		return ErrNoTextInput
	}
	if value == "" {
		return driver.textEvent(platform.TextEvent{Kind: platform.TextUnmark})
	}
	end := utf8.RuneCountInString(value)
	return driver.textEvent(platform.TextEvent{Kind: platform.TextSetMarked, Text: value, MarkedSelection: text.Range{Start: end, End: end}})
}

// SelectText selects a rune range of the focused text field.
func (driver *Driver) SelectText(start, end int) error {
	if err := driver.Pump(); err != nil {
		return err
	}
	if !driver.editing() {
		return ErrNoTextInput
	}
	return driver.textEvent(platform.TextEvent{Kind: platform.TextSetSelection, Selection: text.Range{Start: start, End: end}})
}

// Shortcut delivers a Command-key shortcut. It is retained as the compact
// editing helper; use ShortcutChord when the complete modifier set matters.
func (driver *Driver) Shortcut(character rune) (bool, error) {
	return driver.ShortcutChord(gfx.ModifierMeta, character)
}

// ShortcutChord handles ordinary text editing before offering other chords to
// the application and applying the terminal fallback. The complete
// modifier set is preserved, which lets headless tests exercise application
// shortcuts such as Command+Alt+X without bypassing the native text path.
func (driver *Driver) ShortcutChord(modifiers gfx.Modifiers, character rune) (bool, error) {
	if err := driver.Pump(); err != nil {
		return false, err
	}
	shortcut := shortcutText(character)
	if driver.painter.menuCapturesKeys() {
		return true, driver.menuKey(gfx.KeyUnknown, shortcut, modifiers)
	}
	if driver.editing() && !driver.terminal() {
		event := platform.KeyEvent{Modifiers: input.Modifiers(modifiers), Text: shortcut}
		if command, ok := platform.TextEditingCommand(event); ok {
			return true, driver.textEvent(platform.TextEvent{Kind: platform.TextCommandEvent, Command: command})
		}
		if action := platform.TextClipboardAction(event); action != 0 {
			return true, driver.clipboardEdit(action)
		}
	}
	if shortcut != "" {
		_, handled, err := driver.painter.shortcut(platform.KeyEvent{Modifiers: modifiers, Text: shortcut})
		if err != nil || handled {
			return handled, err
		}
	}
	if !driver.editing() {
		return false, nil
	}
	if driver.painter.nativeText.Terminal {
		// A terminal owns every modified chord except an unadorned primary
		// paste, which the text system delivers with the driver's private
		// clipboard.
		if character != 'v' || modifiers&(gfx.ModifierAlt|gfx.ModifierShift) != 0 {
			return true, driver.terminalKey(gfx.KeyUnknown, modifiers, shortcut)
		}
		if driver.clipboard == "" {
			return true, driver.textEvent(platform.TextEvent{Kind: platform.TextPasteNoText})
		}
		return true, driver.textEvent(platform.TextEvent{Kind: platform.TextPaste, Text: driver.clipboard})
	}
	return false, nil
}

func (driver *Driver) clipboardEdit(action byte) error {
	input := driver.painter.nativeText
	if action == 'x' && !input.CutAllowed() {
		return nil
	}
	rectangular := false
	event, changed, err := platform.TextClipboardEvent(input.ClipboardState(action), input.Secure, action,
		func() (string, error) { rectangular = driver.clipboardRectangular; return driver.clipboard, nil },
		func(value string) error {
			driver.SetClipboard(value)
			driver.clipboardRectangular = input.CopyRectangular
			return nil
		})
	if err != nil || !changed {
		return err
	}
	event.Rectangular = event.Kind == platform.TextPaste && action == 'v' && rectangular
	return driver.textEvent(event)
}

func shortcutText(character rune) string {
	const characters = "0123456789abcdefghijklmnopqrstuvwxyz"
	switch {
	case character >= '0' && character <= '9':
		index := int(character - '0')
		return characters[index : index+1]
	case character >= 'A' && character <= 'Z':
		index := 10 + int(character-'A')
		return characters[index : index+1]
	case character >= 'a' && character <= 'z':
		index := 10 + int(character-'a')
		return characters[index : index+1]
	default:
		return string(character)
	}
}

// SetSystemAppearance changes what SystemAppearance reports while this driver
// runs and tells the watchers, as the system would.
func (driver *Driver) SetSystemAppearance(appearance Appearance) {
	driverAppearance.Lock()
	driverAppearance.value = appearance
	driverAppearance.Unlock()
	appearanceMaybeChanged()
}

// NativeAppearance is what the application last asked SetNativeAppearance for,
// AppearanceUnknown (the system's own) if it has not.
func (driver *Driver) NativeAppearance() Appearance {
	driverAppearance.Lock()
	defer driverAppearance.Unlock()
	return driverAppearance.native
}

// Clipboard is the driver's private clipboard, including text an application
// returns through gfx.EventResult.ClipboardText.
func (driver *Driver) Clipboard() string { return driver.clipboard }

// ClipboardSensitive reports whether the driver's private clipboard currently
// holds concealed text placed there by SetSensitiveClipboardText. Any subsequent
// clipboard write clears it.
func (driver *Driver) ClipboardSensitive() bool { return driver.clipboardSensitive }

// SetClipboard replaces the driver's private clipboard.
func (driver *Driver) SetClipboard(value string) {
	driver.releaseClipboardPromises()
	driver.clipboardGeneration++
	driver.clipboard, driver.system.clipboardImage, driver.system.clipboardFiles = value, nil, nil
	driver.system.clipboardHTML = ""
	driver.clipboardRectangular = false
	driver.clipboardSensitive = false
}

// LastOpenedURL returns the most recent target passed to OpenURL while this
// driver was active. Driver-backed runs record the request without asking the
// operating system to open anything.
func (driver *Driver) LastOpenedURL() (string, bool) {
	return driver.openedURL, driver.hasOpenedURL
}

// LastOpenedPath returns the most recent file passed to OpenPath while this
// driver was active. Like LastOpenedURL, driver-backed runs record the request
// and open nothing.
func (driver *Driver) LastOpenedPath() (string, bool) {
	return driver.openedPath, driver.hasOpenedPath
}

// LastOpenedWith returns the executable and path most recently passed to
// OpenWith while this driver was active. Driver-backed runs record the request
// and start nothing.
func (driver *Driver) LastOpenedWith() (executable, path string, ok bool) {
	return driver.openedWith[0], driver.openedWith[1], driver.hasOpenedWith
}

// LastOpenedInBrowser returns the most recent file passed to OpenPathInBrowser
// while this driver was active. Driver-backed runs record the request and start
// no browser.
func (driver *Driver) LastOpenedInBrowser() (string, bool) {
	return driver.openedInBrowser, driver.hasOpenedInBrowser
}

// LastOpenedSchemeSettings returns the scheme most recently passed to
// OpenSchemeSettings while this driver was active. Driver-backed runs record
// the request and open no system settings window.
func (driver *Driver) LastOpenedSchemeSettings() (string, bool) {
	return driver.openedSchemeSettings, driver.hasOpenedSchemeSettings
}

// PrimitiveKind says what a Primitive is.
type PrimitiveKind uint8

const (
	// RectanglePrimitive is an axis-aligned rectangle, rounded when Radius > 0.
	RectanglePrimitive PrimitiveKind = iota
	// TrianglePrimitive is one anti-aliased triangle of a vector shape.
	TrianglePrimitive
	// ShadowPrimitive is the soft shadow cast by the rounded rectangle Bounds and
	// Radius, placed and blurred by Shadow.
	ShadowPrimitive
)

// Primitive is one retained instance to draw. Instances are in paint order
// within a layer; higher layers paint over lower ones.
type Primitive struct {
	Kind   PrimitiveKind
	Bounds gfx.Rect
	Points [3]gfx.Point
	Color  gfx.Color
	Radius float32
	Layer  uint16
	// EdgeMask selects the boundary edges feathered for TrianglePrimitive.
	EdgeMask uint8
	// Coverage carries the original silhouette for a clipped stroke quad.
	Coverage *gfx.StrokeCoverage
	// Shaded gives a TrianglePrimitive the colors Shade[0] and Shade[1] at
	// Points[1] and Points[2], Color being that of Points[0]; the color varies
	// linearly between them.
	Shaded bool
	Shade  [2]gfx.Color
	// Shadow places and blurs a ShadowPrimitive.
	Shadow gfx.ShadowStyle
	// Clipped reports that the primitive is drawn only inside Clip, a region of
	// the window in logical pixels that cuts it; Bounds and Points are whole.
	Clipped bool
	Clip    gfx.Rect
}

// Label is one line of text to draw.
type Label struct {
	Value  string
	Bounds gfx.Rect
	// Identity is platform.TextLabel's stable text identity, when one was
	// supplied.
	Identity gfx.TextIdentity
	// OriginX and OriginY are platform.TextLabel's: the text's sub-pixel position
	// within Bounds.
	OriginX, OriginY float32
	FontSize         float32
	Weight           float32
	Italic           bool
	Face             gfx.FontFace
	Color            gfx.Color
	Layer            uint16
	// ShapesBefore is how many shape instances the frame painted before this
	// label. Shapes and labels are sent in separate lists; a renderer merges
	// them back into paint order at this index.
	ShapesBefore uint32
	// FontGeneration is platform.TextLabel's: the interface font the text was laid out
	// in, 0 for text that does not follow it.
	FontGeneration uint32
	// Mono, MonoFace, CellWidth and Runs describe a fixed-pitch grid line (see
	// gfx.Canvas.LabelRuns); Runs is empty for an ordinary label.
	Mono      bool
	MonoFace  gfx.MonoFace
	CellWidth float32
	// Baseline is platform.TextLabel's: the row of a fixed-pitch line's glyphs, counted
	// from the top of Bounds.
	Baseline float32
	Runs     []gfx.TextRun
	// Clip is the region the label may paint into when Clipped (see
	// platform.TextLabel.Clip).
	Clip          gfx.Rect
	Clipped       bool
	Bitmap        []byte
	BitmapWidth   int
	BitmapHeight  int
	BitmapStride  int
	BitmapID      uint64
	BitmapVersion uint32
	// ImageRadius and ImageFade are platform.TextLabel's: the corners of an
	// image and how much of it is transparent.
	ImageRadius  float32
	ImageFade    float32
	BitmapUpload bool
	// Quad, while HasQuad, is where the label's picture lands: four corners in
	// logical pixels with the colour multiplied into each, as gfx.Canvas.LabelQuad
	// draws it. Bounds stays the box the picture was rasterised in.
	Quad    [4]gfx.Point
	Tint    [4]gfx.Color
	HasQuad bool
}

// Editor is the native text editor's overlay, drawn above everything else
// while a text field has keyboard focus. Selection and Composition are rune
// ranges into Value.
type Editor struct {
	Bounds      gfx.Rect
	FontSize    float32
	Weight      float32
	Face        gfx.FontFace
	Alignment   gfx.Alignment
	Layer       uint16
	MonoFace    gfx.MonoFace
	Color       gfx.Color
	Value       string
	Selection   [2]int
	Composition [2]int
	Composing   bool
	Multiline   bool
	Secure      bool
	// DisableIME says the host's input method is kept off this field, as for
	// a masked Secure field or a remote-desktop surface.
	DisableIME bool
	// Terminal is a terminal's preedit surface: the composition only, laid on the
	// terminal's cells in its fixed-pitch face (MonoFace), with no caret or selection.
	Terminal bool
	// HideNativeOverlays means the application painted its own caret and
	// selection and the native editor should render neither.
	HideNativeOverlays bool
}

// Snapshot is everything visible and interactive at one moment.
type Snapshot struct {
	Title         string
	Width, Height int
	Clear         Color
	Primitives    []Primitive
	Labels        []Label
	// Editor is nil unless a text field is being edited natively.
	Editor *Editor
	// Texts is every text the application painted this frame, before clipping,
	// for queries; Labels holds what is actually drawn.
	Texts []gfx.Text
	// Images are the pictures the frame drew, in paint order: a bitmap an
	// application painted (ui.Image), with where it was drawn. A test reads
	// them to check that a picture appeared and where, as it reads Texts for
	// what the frame says.
	Images []gfx.Image
	// TextWidths is the painted width of each Texts entry, measured with the same
	// canvas font engine as the renderer. Headless layout checks prefer it over
	// the approximate textmetrics table; a missing or zero entry falls back.
	TextWidths []float32
	// Runs are the text runs Texts refer to; see TextRuns.
	Runs []gfx.TextRun
	Hits []gfx.Hit
	// HitTexts is dense: one entry per Hits entry, zero for a hit that
	// declared no text geometry. Use HitTextAt.
	HitTexts []gfx.HitText
	// Tree is the identity tree the hits are named in, for printing them.
	Tree *gfx.Tree
	// Focused and Hovered are hit identities (0 for none).
	Focused gfx.ID
	Hovered gfx.ID
	Cursor  Cursor
	// WindowChrome is the custom titlebar state sampled for this frame.
	WindowChrome WindowChrome
	// CursorImage is the picture shown as the pointer while Cursor is CursorImage.
	CursorImage *gfx.CursorImage
	Now         time.Duration
}

// HitTextAt returns the text geometry of the hit at index in Hits, and false
// when that hit declared none.
func (snapshot Snapshot) HitTextAt(index int) (gfx.HitText, bool) {
	if index < 0 || index >= len(snapshot.Hits) {
		return gfx.HitText{}, false
	}
	if index < len(snapshot.HitTexts) {
		text := snapshot.HitTexts[index]
		if text.Bounds != (gfx.Rect{}) || text.Size != 0 || text.Weight != 0 || text.Color != (gfx.Color{}) || text.Placement != nil {
			return text, true
		}
	}
	return gfx.HitText{}, false
}

// TextRuns returns the runs of one of the snapshot's Texts.
func (snapshot Snapshot) TextRuns(text gfx.Text) []gfx.TextRun {
	if text.RunCount == 0 || int(text.RunFirst+text.RunCount) > len(snapshot.Runs) {
		return nil
	}
	return snapshot.Runs[text.RunFirst : text.RunFirst+text.RunCount]
}

// Snapshot captures the current frame. The result is independent of later
// driver calls.
func (driver *Driver) Snapshot() Snapshot {
	painter := driver.painter
	hits := painter.canvas.Hits()
	hitTexts := make([]gfx.HitText, len(hits))
	for index := range hits {
		hitTexts[index], _ = painter.canvas.HitText(&hits[index])
	}
	snapshot := Snapshot{
		Title: driver.config.Title, Width: int(painter.size.Width), Height: int(painter.size.Height),
		Clear: driver.config.ClearColor, WindowChrome: painter.chrome,
		Texts:    append([]gfx.Text(nil), painter.canvas.Texts()...),
		Images:   append([]gfx.Image(nil), painter.canvas.Images()...),
		Runs:     append([]gfx.TextRun(nil), painter.canvas.AllTextRuns()...),
		Hits:     append([]gfx.Hit(nil), hits...),
		HitTexts: hitTexts,
		Tree:     painter.canvas.Tree(),
		Focused:  painter.focus.Focused(), Hovered: painter.pointer.Hovered(), Cursor: painter.cursor, CursorImage: painter.cursorImage, Now: driver.now,
	}
	// Keep the widths aligned with Texts: the platform font engine can differ
	// from the approximate metrics table by a fraction of a pixel per CJK run.
	// Terminal grids, shaped runs, monospaced and empty texts are laid out by
	// cells or runs, not by line width, so they are left unmeasured (zero).
	snapshot.TextWidths = make([]float32, len(snapshot.Texts))
	for index, text := range snapshot.Texts {
		if text.Value == "" || text.CellWidth > 0 || text.RunCount > 0 || text.Style.Mono {
			continue
		}
		snapshot.TextWidths[index] = painter.canvas.TextWidthStyle(text.Value, text.Style)
	}
	if n := len(painter.frame.Rectangles()); n > 0 {
		snapshot.Primitives = make([]Primitive, 0, n)
	}
	for _, rectangle := range painter.frame.Rectangles() {
		primitive := Primitive{
			Bounds: gfx.Rect{X: rectangle.Bounds.X, Y: rectangle.Bounds.Y, Width: rectangle.Bounds.Width, Height: rectangle.Bounds.Height},
			Color:  gfx.Color{Red: rectangle.Color.Red, Green: rectangle.Color.Green, Blue: rectangle.Color.Blue, Alpha: rectangle.Color.Alpha},
			Radius: rectangle.Radius, Layer: rectangle.Layer,
		}
		if rectangle.Clipped {
			primitive.Clipped = true
			primitive.Clip = gfx.Rect{X: rectangle.Clip.X, Y: rectangle.Clip.Y, Width: rectangle.Clip.Width, Height: rectangle.Clip.Height}
		}
		if rectangle.Kind == scene.KindShadow {
			primitive.Kind = ShadowPrimitive
			primitive.Shadow = gfx.ShadowStyle(rectangle.Shadow)
		}
		if rectangle.Kind == scene.KindTriangle {
			primitive.Kind = TrianglePrimitive
			primitive.EdgeMask = rectangle.EdgeMask
			if source, ok := rectangle.StrokeCoverage(); ok {
				coverage := &gfx.StrokeCoverage{EdgeMask: source.EdgeMask}
				for index, point := range source.Points {
					coverage.Points[index] = gfx.Point(point)
				}
				primitive.Coverage = coverage
			}
			if rectangle.Shade.On {
				primitive.Shaded = true
				for index, color := range rectangle.Shade.Colors {
					primitive.Shade[index] = gfx.Color(color)
				}
			}
			for index, point := range rectangle.Points {
				primitive.Points[index] = gfx.Point{X: point.X, Y: point.Y}
			}
		}
		snapshot.Primitives = append(snapshot.Primitives, primitive)
	}
	if n := len(painter.frame.Labels()); n > 0 {
		snapshot.Labels = make([]Label, 0, n)
	}
	for _, label := range painter.frame.Labels() {
		captured := Label{
			Value:    label.Value,
			Bounds:   gfx.Rect{X: label.X, Y: label.Y, Width: label.Width, Height: label.Height},
			Identity: label.Identity,
			OriginX:  label.OriginX, OriginY: label.OriginY,
			FontSize: label.FontSize, Weight: label.Weight, Italic: label.Italic,
			Color: gfx.Color{Red: float32(label.Color.Red), Green: float32(label.Color.Green), Blue: float32(label.Color.Blue), Alpha: float32(label.Color.Alpha)},
			Layer: label.Layer, ShapesBefore: label.ShapesBefore, FontGeneration: label.FontGeneration, Face: label.Face,
			Mono: label.Mono, MonoFace: label.MonoFace, CellWidth: label.CellWidth, Baseline: label.Baseline, Runs: append([]gfx.TextRun(nil), label.Runs...),
			Clip: label.Clip, Clipped: label.Clipped,
			BitmapWidth: label.BitmapWidth, BitmapHeight: label.BitmapHeight, BitmapStride: label.BitmapStride,
			BitmapID: label.BitmapID, BitmapVersion: label.BitmapVersion,
			ImageRadius: label.ImageRadius, ImageFade: label.ImageFade,
			BitmapUpload: label.BitmapUpload,
			Quad:         label.Quad, HasQuad: label.HasQuad,
		}
		for corner, tint := range label.Tint {
			captured.Tint[corner] = gfx.Color{
				Red: float32(tint.Red), Green: float32(tint.Green),
				Blue: float32(tint.Blue), Alpha: float32(tint.Alpha),
			}
		}
		captured.Bitmap = append([]byte(nil), label.Bitmap...)
		snapshot.Labels = append(snapshot.Labels, captured)
	}
	if driver.editing() {
		input := painter.nativeText
		snapshot.Editor = &Editor{
			Bounds:   gfx.Rect{X: input.X, Y: input.Y, Width: input.Width, Height: input.Height},
			FontSize: input.FontSize, Weight: input.Weight, Face: input.Face, Alignment: input.Alignment,
			// Layer keeps a field inside a popup, dialog or sheet above that
			// surface's own paint in an offscreen render, as it already is in a
			// window.
			Layer:    input.Layer,
			MonoFace: input.MonoFace,
			Color:    gfx.Color{Red: float32(input.Color.Red), Green: float32(input.Color.Green), Blue: float32(input.Color.Blue), Alpha: float32(input.Color.Alpha)},
			Value:    input.State.Value, Selection: [2]int{input.State.Selection.Start, input.State.Selection.End},
			Composition: [2]int{input.State.Composition.Start, input.State.Composition.End},
			Composing:   input.State.Composing, Multiline: input.Multiline, Secure: input.Secure,
			DisableIME:         input.DisableIME,
			Terminal:           input.Terminal,
			HideNativeOverlays: input.HideNativeOverlays,
		}
	}
	return snapshot
}
