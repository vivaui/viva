package linux

import (
	"math"
	"time"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/input"
	"github.com/vivaui/viva/internal/platform"
)

// wheelStep is how many logical pixels one notch of a mouse wheel scrolls, as the XCB backend has
// it. A touchpad reports fractions of a notch with a precise source, one notch being about this
// many device pixels of finger travel.
const (
	gtkWheelStep   = 48
	gtkPreciseStep = 10
)

// gtkPointer is the state of the pointer on a window.
type gtkPointer struct {
	clicks *input.ClickCounter
	// pending is a press on the window's frame waiting to become a move of the window once the
	// pointer drags: GTK asks for the move with the press that started it.
	pending         bool
	pendingDelivery bool // the application has the press too
	pendingX        float64
	pendingY        float64
	pendingTime     uint32
	pendingButton   int32
	over            bool
}

// gtkKeys is the keyboard state of a window.
type gtkKeys struct {
	down map[uint16]bool
	// modifiers holds the modifier bit each key that is down sets, and level3
	// the hardware keycodes of Level3-shift keys that are down right now. As
	// on the XCB backend, the held key keeps the third level selected where a
	// compositor leaves the level-3 modifier out of the event state, and a
	// Level3-shift key is never mistaken for an ordinary Alt.
	modifiers map[uint16]input.Modifiers
	level3    map[uint16]bool
}

// level3Held reports whether a Level3-shift key is down.
func (keys *gtkKeys) level3Held() bool { return len(keys.level3) > 0 }

// holds reports whether another key that is down still sets bit.
func (keys *gtkKeys) holds(bit input.Modifiers) bool {
	if bit == 0 {
		return false
	}
	for _, held := range keys.modifiers {
		if held == bit {
			return true
		}
	}
	return false
}

// reset forgets every key that was down, as when the keyboard leaves the window.
func (keys *gtkKeys) reset() {
	clear(keys.down)
	clear(keys.modifiers)
	clear(keys.level3)
}

// handleEvent routes one GDK event of the window's widgets. The pointer events are the drawing
// area's, the rest the toplevel's.
func (w *gtkWindow) handleEvent(widget, event uintptr) uintptr {
	if w.closed {
		return 0
	}
	if w.wl != nil && w.wl.gdkWindow != 0 && *(*uintptr)(unsafe.Add(unsafePointer(event), 8)) == w.wl.gdkWindow {
		switch eventType(event) {
		case gdkEnterNotify:
			if (*gdkEventCrossing)(unsafePointer(event)).Mode == gdkCrossingUngrab {
				w.endWaylandResizeGrab()
			}
			return 1
		case gdkMotionNotify, gdkLeaveNotify, gdkButtonPress, gdkButtonRelease, gdk2ButtonPress, gdk3ButtonPress, gdkScroll:
			return 1 // Viva's wl_pointer delivers this surface's pointer events.
		}
	}
	switch eventType(event) {
	case gdkMotionNotify:
		e := (*gdkEventMotion)(unsafePointer(event))
		dx, dy := w.eventOffset(widget)
		w.pointerMove(e.X+dx, e.Y+dy, e.XRoot, e.YRoot, e.State, e.Time)
		return 1
	case gdkEnterNotify:
		e := (*gdkEventCrossing)(unsafePointer(event))
		if e.Mode == gdkCrossingUngrab {
			w.endWaylandResizeGrab()
		}
		if e.Mode != gdkCrossingGrab && e.Mode != gdkCrossingUngrab {
			dx, dy := w.eventOffset(widget)
			w.pointerMove(e.X+dx, e.Y+dy, e.XRoot, e.YRoot, e.State, e.Time)
		}
		return 0
	case gdkLeaveNotify:
		e := (*gdkEventCrossing)(unsafePointer(event))
		if e.Mode != gdkCrossingGrab && e.Mode != gdkCrossingUngrab {
			w.pointerExit()
		}
		return 0
	case gdkButtonPress, gdkButtonRelease:
		if eventType(event) == gdkButtonRelease {
			w.endWaylandResizeGrab()
		}
		dx, dy := w.eventOffset(widget)
		return w.pointerButton((*gdkEventButton)(unsafePointer(event)), dx, dy)
	case gdk2ButtonPress, gdk3ButtonPress:
		return 1 // counted by the window
	case gdkScroll:
		dx, dy := w.eventOffset(widget)
		return w.scrollEvent(event, (*gdkEventScroll)(unsafePointer(event)), dx, dy)
	case gdkKeyPress, gdkKeyRelease:
		return w.keyEvent(event)
	case gdkFocusChange:
		in := (*gdkEventFocus)(unsafePointer(event)).In != 0
		if widget == w.area {
			// The drawing area gets focus events only on Wayland, where it is the content subsurface.
			// It is never a page, so the event must not fall through to the web view branch below.
			if w.wl != nil && w.wl.gdkWindow != 0 {
				w.waylandFocusChanged(in)
			}
			return 1
		}
		if widget != w.toplevel {
			if in {
				w.focusSerial++ // a native view has taken focus within this window
			}
			w.webFocusChanged(widget, in)
			return 0
		}
		if w.wl != nil && w.wl.gdkWindow != 0 {
			w.waylandFocusChanged(in)
			return 0
		}
		w.focusChanged(in)
		w.observeDecorationEvent(nil)
	case gdkWindowState:
		w.stateChanged((*gdkEventWindowState)(unsafePointer(event)))
		w.observeDecorationEvent(nil)
	case gdkConfigure:
		w.reportFrame()
		w.observeDecorationEvent(nil)
	case gdkPropertyNotify:
		w.observeDecorationEvent((*gdkEventProperty)(unsafePointer(event)))
	}
	return 0
}

// GDK sends a focus-out for the parent before the focus-in for its subsurface.
// Defer losing the window's logical focus until that transfer has completed.
func (w *gtkWindow) waylandFocusChanged(in bool) {
	w.focusSerial++
	serial := w.focusSerial
	if in {
		w.focusChanged(true)
		return
	}
	w.app.enqueue(func() {
		if !w.closed && serial == w.focusSerial && w.webFocus == 0 {
			w.focusChanged(false)
		}
	})
}

// logical converts a position in widget units to logical pixels.
func (w *gtkWindow) logical(x, y float64) (float32, float32) {
	return float32(x) / w.ratio, float32(y) / w.ratio
}

// pointerMoveAt, pointerButtonAt and scrollAt are the events of the Wayland subsurface, whose
// positions are already logical pixels of the window.
func (w *gtkWindow) pointerMoveAt(x, y float32, modifiers input.Modifiers) {
	w.deliverPointer(platform.PointerEvent{Kind: platform.PointerMove, Modifiers: modifiers, X: x, Y: y})
}

func (w *gtkWindow) pointerButtonAt(x, y float32, button uint32, down bool, eventTime uint32, modifiers input.Modifiers) {
	w.buttonAt(x, y, 0, 0, button, down, eventTime, modifiers)
}

func (w *gtkWindow) scrollAt(scroll platform.ScrollEvent) {
	if w.config.OnScroll == nil {
		return
	}
	frame, err := w.config.OnScroll(scroll)
	w.present(frame, err)
}

func (w *gtkWindow) pointerMove(x, y, rootX, rootY float64, state uint32, eventTime uint32) {
	w.noteLockKeys(state)
	lx, ly := w.logical(x, y)
	if w.pointer.pending {
		if state&gdkButton1Mask == 0 {
			w.pointer.pending = false
		} else if w.dragPassedSlop(rootX, rootY) {
			w.beginMove()
			return
		}
	}
	w.deliverPointer(platform.PointerEvent{Kind: platform.PointerMove, Modifiers: gdkModifiers(state), X: lx, Y: ly, ScreenX: float32(rootX) / w.ratio, ScreenY: float32(rootY) / w.ratio})
}

func (w *gtkWindow) pointerExit() {
	w.pointer.over = false
	if w.config.OnPointer != nil {
		frame, err := w.config.OnPointer(platform.PointerEvent{Kind: platform.PointerExit})
		w.present(frame, err)
	}
}

// pointerCancel reports that the platform took the press for itself, as the
// window manager does when it starts moving the window: no release will follow,
// so the application must end the press here. It is a cancel, not an exit: an
// exit only says the pointer left the window, and a press keeps the pointer
// until its button comes up.
func (w *gtkWindow) pointerCancel() {
	w.pointer.over = false
	if w.config.OnPointer != nil {
		frame, err := w.config.OnPointer(platform.PointerEvent{Kind: platform.PointerCancel})
		w.present(frame, err)
	}
}

func (w *gtkWindow) pointerButton(e *gdkEventButton, dx, dy float64) uintptr {
	w.noteLockKeys(e.State)
	down := e.Type == gdkButtonPress
	if down {
		w.lastPressRootX, w.lastPressRootY, w.lastPressButton, w.lastPressTime = e.XRoot, e.YRoot, int32(e.Button), e.Time
	}
	x, y := w.logical(e.X+dx, e.Y+dy)
	if down && e.Button == 1 && w.frameDrag(e, x, y) {
		return 1
	}
	w.buttonAt(x, y, float32(e.XRoot)/w.ratio, float32(e.YRoot)/w.ratio, e.Button, down, e.Time, gdkModifiers(e.State))
	return 1
}

// buttonAt gives a button press or release to the application.
func (w *gtkWindow) buttonAt(x, y, screenX, screenY float32, gdkButton uint32, down bool, eventTime uint32, modifiers input.Modifiers) {
	if !down && gdkButton == 1 {
		w.pointer.pending = false
	}
	button := gdkPointerButton(gdkButton)
	if button == gfx.PointerButtonNone {
		return
	}
	reclaimingNative := false
	if down {
		reclaimingNative = w.wl != nil && (w.nativeKeys || w.webFocus != 0)
		if w.wl != nil && w.g.windowGetFocus(w.toplevel) != 0 {
			// GTK can keep a native widget as the window's stored focus after the
			// window loses compositor focus, even after its focus-out signal ran.
			w.g.windowSetFocus(w.toplevel, 0)
		}
		w.takeKeys()
		w.pointer.clicks.Interval, w.pointer.clicks.Distance = clickTimingGTK(w)
		w.pointer.clicks.Press(time.Duration(eventTime)*time.Millisecond, uint8(gdkButton), x, y)
	}
	kind := platform.PointerUp
	if down {
		kind = platform.PointerDown
	}
	w.deliverPointer(platform.PointerEvent{Kind: kind, Button: button, Modifiers: modifiers, X: x, Y: y, ScreenX: screenX, ScreenY: screenY, ClickCount: w.pointer.clicks.Current()})
	if reclaimingNative && !w.closed && w.ime != nil {
		ime, context := w.ime, w.ime.ctx
		w.reclaimIME(ime, context)
	}
}

func (w *gtkWindow) reclaimIME(ime *gtkIME, context uintptr) {
	ready := func() bool {
		return !w.closed && w.wl != nil && w.wl.s.focus == w.wl && !w.nativeKeys && w.focused && w.ime == ime && ime.ctx == context
	}
	if ready() && !ime.composing() {
		ime.setFocused(false)
		if ready() && !ime.composing() {
			ime.setFocused(true)
		}
	}
}

// deliverPointer gives an event to the application, then to the text field under it.
func (w *gtkWindow) deliverPointer(event platform.PointerEvent) {
	w.app.active = w
	w.pointer.over = true
	if w.config.OnPointer != nil {
		frame, err := w.config.OnPointer(event)
		w.present(frame, err)
	}
	if w.closed {
		return
	}
	if event.Kind == platform.PointerDown && w.ime != nil {
		w.ime.setFocused(true)
	}
	frame, handled, err := w.text.pointer(event)
	if handled || err != nil {
		w.present(frame, err)
	}
}

// clickTimingGTK is the interval and distance of a double click, from the desktop's settings.
func clickTimingGTK(w *gtkWindow) (time.Duration, float32) {
	return clickTiming(w.app.settings, w.scale)
}

func (w *gtkWindow) scrollEvent(event uintptr, e *gdkEventScroll, dx, dy float64) uintptr {
	w.noteLockKeys(e.State)
	if w.config.OnScroll == nil {
		return 0
	}
	scroll := platform.ScrollEvent{Modifiers: gdkModifiers(e.State)}
	scroll.X, scroll.Y = w.logical(e.X+dx, e.Y+dy)
	switch e.Direction {
	case gdkScrollUp:
		scroll.DeltaY = -gtkWheelStep
	case gdkScrollDown:
		scroll.DeltaY = gtkWheelStep
	case gdkScrollLeft:
		scroll.DeltaX = -gtkWheelStep
	case gdkScrollRight:
		scroll.DeltaX = gtkWheelStep
	case gdkScrollSmooth:
		if e.DeltaX == 0 && e.DeltaY == 0 {
			return 1 // the end of a scroll gesture
		}
		step := float64(gtkWheelStep)
		if w.preciseSource(event) {
			step, scroll.Precise = gtkPreciseStep, true
		}
		scroll.DeltaX, scroll.DeltaY = float32(e.DeltaX*step), float32(e.DeltaY*step)
	default:
		return 1
	}
	frame, err := w.config.OnScroll(scroll)
	w.present(frame, err)
	return 1
}

// preciseSource reports whether the device behind a scroll event scrolls in fractions of a notch: a
// touchpad or a touch screen, as opposed to a wheel.
func (w *gtkWindow) preciseSource(event uintptr) bool {
	device := w.g.gdkEventSourceDevice(event)
	if device == 0 {
		return false
	}
	switch w.g.gdkDeviceSource(device) {
	case 5 /* GDK_SOURCE_TOUCHSCREEN */, 6 /* GDK_SOURCE_TOUCHPAD */ :
		return true
	}
	return false
}

// frameDrag handles a press on the frame of a window whose frame Viva draws: it begins a resize
// from an edge, or prepares the move of the window a press on its title bar means. It reports that
// the press is the window manager's and not the application's.
func (w *gtkWindow) frameDrag(e *gdkEventButton, x, y float32) bool {
	if w.fullscreen.Load() {
		return false
	}
	notification := w.config.WindowMode == platform.WindowNotification
	if w.config.WindowMode != platform.WindowCustomTitlebar && !notification {
		return false
	}
	press := platform.PressClient
	if w.config.PressAt != nil {
		press = w.config.PressAt(x, y)
	}
	takesEdge := false
	if press == platform.PressControl && w.config.EdgeClaimAt != nil {
		takesEdge = w.config.EdgeClaimAt(x, y)
	}
	if !notification && !w.maximized {
		// The top edge yields to any control, so the buttons work up to the top;
		// the sides and the bottom yield only to a control that keeps the edge
		// for itself, such as a scrollbar drawn to the frame.
		if edge := platform.EdgeAt(x, y, w.width, w.height, press == platform.PressControl, takesEdge); edge != platform.EdgeNone {
			w.beginWaylandResize()
			w.g.windowBeginResize(w.toplevel, gdkEdge(edge), 1, int32(e.XRoot), int32(e.YRoot), e.Time)
			return true
		}
	}
	switch press {
	case platform.PressClient, platform.PressControl:
		return false
	case platform.PressMoveOnDrag:
		w.pointer.pending, w.pointer.pendingDelivery = true, true
		w.pointer.pendingX, w.pointer.pendingY, w.pointer.pendingTime, w.pointer.pendingButton = e.XRoot, e.YRoot, e.Time, int32(e.Button)
		return false
	}
	w.pointer.clicks.Press(time.Duration(e.Time)*time.Millisecond, uint8(e.Button), x, y)
	if !notification && w.pointer.clicks.Current() == 2 {
		w.actionToggleMaximize()
		return true
	}
	w.pointer.pending, w.pointer.pendingDelivery = true, false
	w.pointer.pendingX, w.pointer.pendingY, w.pointer.pendingTime, w.pointer.pendingButton = e.XRoot, e.YRoot, e.Time, int32(e.Button)
	return true
}

func (w *gtkWindow) actionToggleMaximize() {
	w.maximizePending = false
	if w.g.windowIsMaximized(w.toplevel) != 0 {
		w.g.windowUnmaximize(w.toplevel)
	} else {
		w.g.windowMaximize(w.toplevel)
	}
}

// dragPassedSlop reports whether the pointer moved far enough from the press to be a drag.
func (w *gtkWindow) dragPassedSlop(rootX, rootY float64) bool {
	slop := float64(defaultDragSlop)
	return math.Abs(rootX-w.pointer.pendingX) > slop || math.Abs(rootY-w.pointer.pendingY) > slop
}

// beginMove hands the window to the window manager to move, as the drag of its title bar asked.
func (w *gtkWindow) beginMove() {
	pointer := &w.pointer
	pointer.pending = false
	if pointer.pendingDelivery {
		// The application had the press; the window manager takes the release.
		w.pointerCancel()
	}
	w.g.windowBeginMove(w.toplevel, pointer.pendingButton, int32(pointer.pendingX), int32(pointer.pendingY), pointer.pendingTime)
}

// gdkEdge is GdkWindowEdge for an edge of the window (north west, north, north east, west, east,
// south west, south, south east).
func gdkEdge(edge platform.WindowEdge) int32 {
	switch edge {
	case platform.EdgeTopLeft:
		return 0
	case platform.EdgeTop:
		return 1
	case platform.EdgeTopRight:
		return 2
	case platform.EdgeLeft:
		return 3
	case platform.EdgeRight:
		return 4
	case platform.EdgeBottomLeft:
		return 5
	case platform.EdgeBottom:
		return 6
	}
	return 7 // bottom right
}

// focusChanged is the keyboard going to the window or away from it.
func (w *gtkWindow) focusChanged(focused bool) {
	if w.focused == focused {
		return
	}
	w.setKeyboard(focused)
	if !focused && w.config.WindowMode == platform.WindowPanel && w.g.widgetIsVisible(w.toplevel) != 0 {
		// A panel is a transient popup: losing the focus while it is on screen dismisses it. The focus
		// that goes when Hide unmaps it is not the user leaving, and Show must bring the panel back.
		panelDismissedAt.Store(monotonicNow())
		w.destroy()
	}
}

// setKeyboard records the keyboard going to the window or away from it, and tells what follows from
// it. Losing the keyboard is not always the user leaving: Hide takes it away too, and a panel that
// is hidden must survive until Show.
func (w *gtkWindow) setKeyboard(focused bool) {
	w.focused = focused
	w.app.atspiActive(w, focused)
	if focused {
		w.app.active = w
		// The lock keys may have been changed while this window had no
		// keyboard, and no event here said so.
		if modifiers, ok := w.modifierState(); ok {
			w.noteLockKeys(uint32(modifiers))
		}
	}
	if w.ime != nil {
		w.ime.setFocused(focused)
	}
	if focused {
		w.g.windowSetUrgency(w.toplevel, 0)
		if w.config.OnActivate != nil {
			w.config.OnActivate()
		}
		platform.NotifyAppearanceChanged()
		return
	}
	w.keys.reset()
	if w.config.OnFocusLost != nil {
		frame, err := w.config.OnFocusLost()
		w.present(frame, err)
	}
	if w.config.OnDeactivate != nil {
		frame, err := w.config.OnDeactivate()
		w.present(frame, err)
	}
}

// stateChanged follows the window being minimized and maximized.
func (w *gtkWindow) stateChanged(e *gdkEventWindowState) {
	if e.Changed&gdkWindowStateFullscreen != 0 {
		fullscreen := e.New&gdkWindowStateFullscreen != 0
		if w.observeFullscreen(fullscreen) {
			if w.wl != nil {
				w.wl.updateRegions(w, int32(w.width+0.5), int32(w.height+0.5))
			}
			// A redraw that follows the application's callback, or one the
			// window asks for when there is none to run.
			if w.config.OnFullscreen != nil {
				w.appRedraw()
			} else {
				w.redraw()
			}
		}
	}
	unwithdrawn := e.Changed&gdkWindowStateWithdrawn != 0 && e.New&gdkWindowStateWithdrawn == 0
	if w.maximizePending && unwithdrawn && !w.hidden && w.app.wayland && e.New&gdkWindowStateMaximized != 0 {
		// On Wayland, GDK can keep GDK_WINDOW_STATE_MAXIMIZED across withdrawal
		// and only emits window-state-event when state bits change. Release the
		// guard once the window is unwithdrawn with MAXIMIZED set so a subsequent
		// desktop unmaximize is not discarded when no separate confirm arrives.
		w.maximizePending = false
	}
	if e.Changed&gdkWindowStateMaximized != 0 && !w.hidden {
		maximized := e.New&gdkWindowStateMaximized != 0
		if w.maximizePending {
			// On X11, the initial event clearing WITHDRAWN already carries a
			// synthesized MAXIMIZED bit before the WM's _NET_WM_STATE updates
			// arrive. Keep the guard active until a post-map event confirms it.
			if !unwithdrawn && maximized == w.maximizeTarget {
				w.maximizePending = false
			} else {
				maximized = w.maximizeTarget
			}
		}
		changed := maximized != w.maximized
		w.maximized = maximized
		w.regionsDirty = true
		if w.wl != nil {
			w.wl.updateRegions(w, int32(w.width+0.5), int32(w.height+0.5))
		}
		// The controls show whether the window is maximized: a redraw that
		// follows the application's callback, or one the window asks for when
		// there is none to run.
		if changed && w.config.OnMaximize != nil {
			w.config.OnMaximize(w.maximized)
			w.appRedraw()
		} else {
			w.redraw()
		}
	}
	if e.Changed&gdkWindowStateIconified != 0 {
		w.minimized = e.New&gdkWindowStateIconified != 0
		if w.config.OnMinimize != nil {
			w.config.OnMinimize(w.minimized)
		}
	}
}

func (w *gtkWindow) observeFullscreen(fullscreen bool) bool {
	if w.fullscreen.Swap(fullscreen) == fullscreen {
		return false
	}
	w.pointer.pending = false
	w.regionsDirty = true
	if w.config.OnFullscreen != nil {
		w.config.OnFullscreen(fullscreen)
	}
	return true
}

// GTK can deliver allocation before its queued window-state event. Read the
// toplevel's already-updated native state before forwarding resize or frame.
func (w *gtkWindow) syncFullscreen() {
	if window := w.g.widgetGetWindow(w.toplevel); window != 0 {
		w.observeFullscreen(w.g.gdkWindowState(window)&gdkWindowStateFullscreen != 0)
	}
}

// wantsKeyReleases reports whether the focused terminal asked for presses and releases of every key.
func (w *gtkWindow) wantsKeyReleases() bool {
	t := w.text
	return t != nil && t.enabled && t.input.Terminal && t.input.KeyReleases
}

// keyEvent routes one key press or release of the toplevel. It reports 1 when Viva took the key.
func (w *gtkWindow) keyEvent(event uintptr) uintptr {
	if w.nativeKeys {
		return 0 // the page that has the keyboard gets the key from GTK
	}
	if w.config.OnKey == nil && w.config.OnShortcut == nil && w.ime == nil {
		return 0
	}
	e := (*gdkEventKey)(unsafePointer(event))
	w.noteLockKeys(e.State)
	if e.Type == gdkKeyRelease {
		w.keyRelease(e, event)
		return 1
	}
	if w.ime != nil && w.ime.filtering() && !w.ime.prepareKey() {
		return 1
	}
	if w.keys.down == nil {
		w.keys.down = map[uint16]bool{}
	}
	repeat := w.keys.down[e.HardwareKeycode]
	w.keys.down[e.HardwareKeycode] = true
	key := normalizedKeysym(e.Keyval)
	// A Level3-shift key is named by its mapping row, not only by the symbol
	// pressed: a layout can name the base column Alt_R and put ISO_Level3_Shift
	// beside it, as on the XCB backend.
	physicalLevel3 := key == input.KeyAltRight && w.level3Key(e.HardwareKeycode)
	keysym := e.Keyval
	if physicalLevel3 {
		keysym = keysymLevel3
	}
	if bit := modifierBit(keysym, key); bit != 0 {
		if w.keys.modifiers == nil {
			w.keys.modifiers = map[uint16]input.Modifiers{}
		}
		w.keys.modifiers[e.HardwareKeycode] = bit
	}
	if keysym == keysymLevel3 {
		if w.keys.level3 == nil {
			w.keys.level3 = map[uint16]bool{}
		}
		w.keys.level3[e.HardwareKeycode] = true
	}
	level3 := e.State&gdkMod5Mask != 0 || w.keys.level3Held()
	modifiers := w.eventModifiers(e.State, physicalLevel3, level3)
	keyEvent := platform.KeyEvent{Key: key, Modifiers: modifiers, Repeat: repeat, AltGr: physicalLevel3 || !key.IsModifier() && level3}
	if modifiers&(input.ModifierControl|input.ModifierMeta) != 0 {
		// A chord is the same on every layout: Ctrl+C is the key that types c.
		// Shift is one of its modifiers, so Ctrl+Shift+C still names the base
		// character (gfx.KeyEvent.Text) rather than the capital.
		keyEvent.Text = w.shortcutText(e, false)
	} else if r, ok := keysymRune(e.Keyval); ok {
		keyEvent.Text = string(r)
	}
	if w.wantsKeyReleases() {
		keyEvent.Code = uint32(e.HardwareKeycode)
		keyEvent.Text = w.shortcutText(e, false)
		if r, ok := keysymRune(e.Keyval); ok {
			keyEvent.Typed = string(r)
		}
		if key.IsModifier() {
			if w.ime != nil && w.ime.filtering() {
				w.ime.filter(event)
			}
			if bit := modifierBit(keysym, key); bit != 0 {
				keyEvent.Modifiers |= bit
			}
			w.deliverKey(keyEvent)
			return 1
		}
	} else if key.IsModifier() {
		// An input method reads a lone modifier by its press and its release (a bare Shift
		// switches between Chinese and English); GTK hands both to the context.
		if w.ime != nil && w.ime.filtering() {
			w.ime.filter(event)
		}
		if bit := modifierBit(keysym, key); bit != 0 {
			keyEvent.Modifiers |= bit
		}
		w.tapModifier(key, keyEvent.Modifiers, repeat, false, e.HardwareKeycode)
		return 1
	}
	shortcutEvent := keyEvent
	if w.config.OnShortcut != nil && key == input.KeyUnknown {
		shortcutEvent.Text = w.shortcutText(e, e.State&gdkShiftMask != 0)
	}
	if shortcutEvent.Key == input.KeySpace {
		shortcutEvent.Key, shortcutEvent.Text = input.KeyUnknown, " "
	}
	composing := w.text != nil && w.text.state.Composing || w.ime != nil && w.ime.composing()
	if w.config.OnShortcut != nil && platform.ShortcutCandidate(shortcutEvent) &&
		shortcutEvent.Modifiers&(input.ModifierControl|input.ModifierMeta) != 0 &&
		!level3 && !composing && !w.text.ownsChord(keyEvent) {
		frame, handled, err := w.config.OnShortcut(shortcutEvent)
		w.present(frame, err)
		if handled {
			return 1
		}
	}
	// The input method gets the key first; one it takes comes back as a commit or a preedit change,
	// and one it hands back arrives again as an ordinary key event.
	plainShortcut := w.config.OnShortcut != nil && platform.ShortcutCandidate(shortcutEvent) &&
		shortcutEvent.Modifiers&(input.ModifierControl|input.ModifierMeta) == 0 &&
		!level3 && !composing && !w.text.ownsChord(keyEvent)
	if w.ime != nil && w.ime.filtering() {
		if plainShortcut {
			direct, _ := keysymRune(e.Keyval)
			if w.ime.filterShortcut(event, shortcutEvent, string(direct)) {
				return 1
			}
		} else if w.ime.filter(event) {
			return 1
		}
	}
	if plainShortcut {
		frame, handled, err := w.config.OnShortcut(shortcutEvent)
		w.present(frame, err)
		if handled {
			return 1
		}
	}
	w.deliverKey(keyEvent)
	return 1
}

// tapModifier tells the runtime about a modifier key going up or down when the
// application listens for a modifier pressed on its own
// (platform.Config.ModifierTaps). The input method has already had the key.
func (w *gtkWindow) tapModifier(key input.Key, modifiers input.Modifiers, repeat, release bool, code uint16) {
	if !w.config.ModifierTaps || w.config.OnKey == nil || !key.IsModifier() {
		return
	}
	frame, err := w.config.OnKey(platform.KeyEvent{Key: key, Modifiers: modifiers, Repeat: repeat, Release: release, Code: uint32(code)})
	w.present(frame, err)
}

func (w *gtkWindow) keyRelease(e *gdkEventKey, event uintptr) {
	pressed := w.keys.down[e.HardwareKeycode]
	physicalLevel3 := w.keys.level3[e.HardwareKeycode]
	delete(w.keys.down, e.HardwareKeycode)
	delete(w.keys.modifiers, e.HardwareKeycode)
	delete(w.keys.level3, e.HardwareKeycode)
	if !pressed {
		// The press never entered the key pipeline (a stale input-method target
		// swallowed it, or focus loss cleared the pressed set). Passing the
		// release on would give the application, the modifier taps and a
		// terminal's KeyReleases a release with no matching press.
		return
	}
	key := normalizedKeysym(e.Keyval)
	if physicalLevel3 {
		key = input.KeyAltRight
	}
	level3 := e.State&gdkMod5Mask != 0 || w.keys.level3Held()
	if key.IsModifier() && !w.wantsKeyReleases() {
		w.tapModifier(key, w.eventModifiers(e.State, physicalLevel3, level3)&^key.Modifier(), false, true, e.HardwareKeycode)
	}
	if w.ime != nil && w.ime.filtering() && w.ime.filter(event) {
		return
	}
	if !w.wantsKeyReleases() || w.config.OnKey == nil {
		return
	}
	modifiers := w.eventModifiers(e.State, physicalLevel3, level3)
	if key.IsModifier() {
		modifiers &^= key.Modifier()
	}
	frame, err := w.config.OnKey(platform.KeyEvent{Key: key, Modifiers: modifiers, Release: true, Code: uint32(e.HardwareKeycode), AltGr: physicalLevel3 || !key.IsModifier() && level3})
	w.present(frame, err)
}

// eventModifiers translates GDK's modifier state for a key event. A Level3
// shift the keymap names Mod1 or Control is a layout level, not a held Alt or
// Control, and is dropped unless that modifier is physically down, as on the
// XCB backend.
func (w *gtkWindow) eventModifiers(state uint32, physicalLevel3, level3 bool) input.Modifiers {
	modifiers := gdkModifiers(state)
	if (level3 || physicalLevel3) && !w.keys.holds(input.ModifierAlt) {
		modifiers &^= input.ModifierAlt
	}
	if (level3 || physicalLevel3) && !w.keys.holds(input.ModifierControl) {
		modifiers &^= input.ModifierControl
	}
	return modifiers
}

// deliverKey hands a key to the focused text field, then to the application.
func (w *gtkWindow) deliverKey(keyEvent platform.KeyEvent) {
	if !(keyEvent.Code != 0 && w.wantsKeyReleases()) {
		frame, handled, err := w.text.key(keyEvent)
		if handled || err != nil {
			w.present(frame, err)
			return
		}
	}
	if w.config.OnKey == nil || keyEvent.Key == input.KeyUnknown && keyEvent.Text == "" {
		return
	}
	frame, err := w.config.OnKey(keyEvent)
	w.present(frame, err)
}

// shortcutText is the character a key stands for in a shortcut: the Latin one, whatever layout is
// active (see xcbKeymap.shortcutText). A key no layout gives an ASCII character stands for what it
// types.
func (w *gtkWindow) shortcutText(e *gdkEventKey, shifted bool) string {
	// A keyval at the third level is a character of its own, not the key's
	// base character: AltGr+2 on a Spanish layout is "@" at level 3 while its
	// key stands for "2".
	if e.Keyval >= 0x20 && e.Keyval <= 0x7e && shifted == (e.State&gdkShiftMask != 0) &&
		e.State&gdkMod5Mask == 0 && !w.keys.level3Held() {
		return string(rune(e.Keyval))
	}
	var keys, keyvals uintptr
	var count int32
	if w.g.gdkKeymapEntries(w.g.gdkKeymapDefault(), uint32(e.HardwareKeycode), &keys, &keyvals, &count) != 0 {
		defer w.g.gFree(keys)
		defer w.g.gFree(keyvals)
		level := int32(0)
		if shifted {
			level = 1
		}
		for group := int32(0); group < 2; group++ {
			for index := int32(0); index < count; index++ {
				// GdkKeymapKey: keycode uint32, group int32, level int32.
				entry := (*[3]int32)(unsafe.Add(unsafePointer(keys), uintptr(index)*12))
				if entry[1] != group || entry[2] != level {
					continue
				}
				if keyval := *(*uint32)(unsafe.Add(unsafePointer(keyvals), uintptr(index)*4)); keyval >= 0x20 && keyval <= 0x7e {
					return string(rune(keyval))
				}
			}
		}
	}
	if r, ok := keysymRune(e.Keyval); ok {
		return string(r)
	}
	return ""
}

// level3Key reports whether keycode is a Level3-shift key in the keyboard
// mapping, even where a layout names its base symbol Alt_R or Mode_switch, as
// xcbKeymap.level3Key does.
func (w *gtkWindow) level3Key(keycode uint16) bool {
	if w.g == nil || w.g.gdkKeymapEntries == nil || w.g.gdkKeymapDefault == nil {
		return false
	}
	var keys, keyvals uintptr
	var count int32
	if w.g.gdkKeymapEntries(w.g.gdkKeymapDefault(), uint32(keycode), &keys, &keyvals, &count) == 0 {
		return false
	}
	defer w.g.gFree(keys)
	defer w.g.gFree(keyvals)
	for index := int32(0); index < count; index++ {
		if *(*uint32)(unsafe.Add(unsafePointer(keyvals), uintptr(index)*4)) == keysymLevel3 {
			return true
		}
	}
	return false
}
