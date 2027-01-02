package linux

import (
	"fmt"
	"math"
	"os"
	"sync/atomic"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/input"
	"github.com/vivaui/viva/internal/platform"
)

// gtkWindow is one top-level window of the GTK shell. GTK owns the window, the pointer and the
// keyboard. A Wayland subsurface can present Vulkan or shared-memory buffers at
// fractional scale. GTK drawing areas and native view cutouts use the CPU scene.
type gtkWindow struct {
	idle   platform.IdleHeap
	app    *gtkApplication
	g      *gtkLibrary
	id     uintptr
	config platform.Config
	text   *linuxTextInput
	scene  *softScene
	// services is the window's own Pango context, for the label pictures.
	services *textServices

	toplevel, area uintptr
	// overlay holds the area and the web pages above it; it exists when the application may open pages.
	overlay        uintptr
	ime            *gtkIME
	wl             *waylandSurface
	pointerCapture uintptr

	// unit is the device pixels in one unit of the widget's size: GTK's own scale on X11, where
	// the drawing area is the canvas; 1 on Wayland, where the area holds no pixels. scale is Viva's
	// device pixels per logical pixel and ratio the widget units per logical pixel (scale/unit on
	// X11, 1 on Wayland).
	unit  int32
	scale float32
	ratio float32
	// width and height are the content in logical pixels.
	width, height float32
	allocated0    bool
	profileStart  time.Time
	firstFrame    bool
	cairoSurface  uintptr

	frame      atomic.Pointer[gfx.Rect]
	decoration gtkDecorationState
	maximized  bool
	// hidden is true between hide and show; restoreMaximized keeps the
	// maximized state across GTK/Wayland unmap and X11 withdrawal.
	hidden           bool
	restoreMaximized bool
	maximizePending  bool
	maximizeTarget   bool
	fullscreen       atomic.Bool
	// spanning says the window was asked to be fullscreen on all monitors and has not been
	// asked for one since; the loop's thread owns it (gtk_monitors_linux.go).
	spanning    bool
	minimized   bool
	focused     bool
	focusSerial uint64 // coalesces GDK focus transfers between a Wayland parent and its child
	// visible is the last visibility reported to OnVisibility; known says it was reported at
	// least once. GTK's map and unmap are the visibility the compositor can express here.
	visibleKnown, visible bool

	regionsDirty bool
	// dragging and dropping follow a drag of files over the window.
	dragging, dropping bool
	// originPending says the window was asked to open at a place and has not
	// been checked there yet.
	originPending bool
	// cursors are the GDK cursors made so far, by shape; cursorShape is the one in use plus one.
	cursors     [len(cursorNames)]uintptr
	cursorShape uint8
	// imageCursor is the GDK cursor made for cursorImage, the application picture in use, and
	// imagePixels the bytes the surface it was made from read.
	imageCursor uintptr
	cursorImage *gfx.CursorImage
	imagePixels []byte

	redrawRequested atomic.Bool
	destroying      bool
	closed          bool

	pointer       gtkPointer
	waylandResize waylandResizeState
	keys          gtkKeys
	// lastPress is the newest pointer press, which an interactive move or
	// resize the application asks for starts from.
	lastPressRootX, lastPressRootY float64
	lastPressButton                int32
	lastPressTime                  uint32

	// The web pages (gtk_web_linux.go): their places as the application gave them, brought to
	// whole widget units, and who has the keyboard.
	views      []gtkNativeView
	viewRects  []platform.NativeView
	snapped    []platform.NativeView
	places     []viewPlace
	nativeKeys bool
	webFocus   uintptr
	// pieces are the windows that carry what Viva draws over a page when GTK draws (X11).
	pieces      []*gtkPiece
	inputPieces []*gtkPiece
	pieceBoxes  []box
	coverBoxes  []box
}

func (a *gtkApplication) OpenWindow(config platform.Config) (platform.Window, error) {
	var started time.Time
	if os.Getenv("VIVA_PROFILE_STARTUP") != "" {
		started = time.Now()
	}
	if err := validateConfig(config); err != nil {
		return nil, err
	}
	if err := a.initialize(config.Class); err != nil {
		return nil, err
	}
	g := a.g
	a.nextID++
	w := &gtkWindow{app: a, g: g, id: a.nextID, config: config, profileStart: started}
	text, err := newLinuxTextInput(&w.config)
	if err != nil {
		return nil, err
	}
	w.text = text
	w.pointer.clicks = &input.ClickCounter{Interval: 500 * time.Millisecond, Distance: 4}

	w.toplevel = g.windowNew(0)
	display := g.gdkDisplayDefault()
	w.unit, w.scale, w.ratio = 1, 1, 1
	if !a.wayland {
		w.unit, w.scale = w.x11Scale(display)
		w.ratio = w.scale / float32(w.unit)
	} else {
		factor := float32(1)
		if m := g.gdkDisplayPrimary(display); m != 0 {
			factor = float32(max(g.gdkMonitorScale(m), 1))
		}
		w.scale = factor
		if w.wl = newWaylandSurface(w); w.wl == nil {
			// Without what the subsurface needs the window draws with GTK, at GTK's whole scales.
			w.unit = int32(factor)
		}
	}
	cb := callbacks()
	title := cString(config.Title)
	g.windowSetTitle(w.toplevel, &title[0])
	if class := wmClass(config.Class); class != nil {
		name := class[:len(class)/2-1]
		g.windowSetWMClass(w.toplevel, &name[0], &name[0])
	}
	switch config.WindowMode {
	case platform.WindowFrameless, platform.WindowCustomTitlebar:
		g.windowSetDecorated(w.toplevel, 0)
	case platform.WindowNotification:
		g.windowSetDecorated(w.toplevel, 0)
		g.windowSetTypeHint(w.toplevel, 11) // GDK_WINDOW_TYPE_HINT_NOTIFICATION
		g.windowSkipTaskbar(w.toplevel, 1)
		g.windowKeepAbove(w.toplevel, 1)
		g.windowAcceptFocus(w.toplevel, 0)
		g.windowFocusOnMap(w.toplevel, 0)
		if monitor := w.notificationMonitor(display); monitor != 0 {
			var rect [4]int32
			g.gdkMonitorWorkarea(monitor, &rect)
			area := platform.ScreenRect{X: float32(rect[0]), Y: float32(rect[1]), Width: float32(rect[2]), Height: float32(rect[3])}
			width, height := float32(config.Width)*w.ratio, float32(config.Height)*w.ratio
			x, y := platform.PlaceNotification(width, height, 12*w.ratio, area)
			if config.HasOrigin {
				x, y = platform.RestoreNotification(config.Origin.X*w.ratio, config.Origin.Y*w.ratio, width, height, area)
			}
			g.windowMove(w.toplevel, int32(x), int32(y))
		}
	case platform.WindowPanel:
		g.windowSetDecorated(w.toplevel, 0)
		g.windowSetTypeHint(w.toplevel, 8) // GDK_WINDOW_TYPE_HINT_POPUP_MENU
		g.windowSkipTaskbar(w.toplevel, 1)
		g.windowKeepAbove(w.toplevel, 1)
	}
	w.setIcon()
	w.placeAtOrigin()
	g.windowSetDefault(w.toplevel, int32(math.Round(float64(float32(config.Width)*w.ratio))), int32(math.Round(float64(float32(config.Height)*w.ratio))))
	w.setMinimumSize()

	w.area = g.drawingAreaNew()
	w.configureTransparency()
	g.widgetSetCanFocus(w.area, 0)
	g.widgetSetEvents(w.area, gdkExposureMask|gdkPointerMotionMask|gdkButtonPressMask|gdkButtonReleaseMask|gdkEnterNotifyMask|gdkLeaveNotifyMask|gdkScrollMask|gdkSmoothScrollMask)
	g.widgetAddEvents(w.toplevel, gdkKeyPressMask|gdkKeyReleaseMask|gdkFocusChangeMask|gdkStructureMask)
	if config.Web != nil {
		w.overlay = g.overlayNew()
		g.containerAdd(w.overlay, w.area)
		g.containerAdd(w.toplevel, w.overlay)
		config.Web.Open = w.openWebView
		w.config.Web = config.Web
	} else {
		g.containerAdd(w.toplevel, w.area)
	}

	data := w.id
	g.connect(w.area, "draw", cb.draw, data)
	g.connect(w.area, "size-allocate", cb.allocate, data)
	for _, signal := range []string{"button-press-event", "button-release-event", "motion-notify-event", "enter-notify-event", "leave-notify-event", "scroll-event"} {
		g.connect(w.area, signal, cb.event, data)
	}
	if a.wayland {
		g.widgetAddEvents(w.area, gdkKeyPressMask|gdkKeyReleaseMask|gdkFocusChangeMask)
		for _, signal := range []string{"key-press-event", "key-release-event", "focus-in-event", "focus-out-event"} {
			g.connect(w.area, signal, cb.event, data)
		}
		w.pointerCapture = g.gestureMultiPressNew(w.toplevel)
		g.controllerSetPhase(w.pointerCapture, 1) // GTK_PHASE_CAPTURE
		g.connect(w.pointerCapture, "begin", cb.capturePress, data)
	}
	for _, signal := range []string{"key-press-event", "key-release-event", "focus-in-event", "focus-out-event", "window-state-event", "configure-event"} {
		g.connect(w.toplevel, signal, cb.event, data)
	}
	if !a.wayland && config.WindowMode == platform.WindowTitled {
		g.widgetAddEvents(w.toplevel, gdkPropertyChangeMask)
		g.connect(w.toplevel, "property-notify-event", cb.event, data)
	}
	if config.OnFileDrop != nil {
		const actionCopy = 1 << 1
		g.dragDestSet(w.area, 0, 0, 0, actionCopy)
		g.dragDestAddURIs(w.area)
		g.connect(w.area, "drag-motion", cb.dragMotion, data)
		g.connect(w.area, "drag-leave", cb.dragLeave, data)
		g.connect(w.area, "drag-drop", cb.dragDrop, data)
		g.connect(w.area, "drag-data-received", cb.dragData, data)
	}
	g.connect(w.area, "drag-data-get", cb.sourceDataGet, data)
	g.connect(w.area, "drag-end", cb.sourceDragEnd, data)
	g.connect(w.toplevel, "delete-event", cb.deleteEvent, data)
	g.connect(w.toplevel, "destroy", cb.destroy, data)
	g.connect(w.toplevel, "map", cb.mapped, data)
	g.connect(w.toplevel, "unmap", cb.unmapped, data)

	// The scene starts at the size asked for; the first allocation corrects it.
	w.width, w.height = float32(config.Width), float32(config.Height)
	// A Vulkan surface only exists once GDK maps the window. Before then
	// linuxTextInput retains the latest complete scene, including partial updates.
	if w.wl == nil || config.Web != nil || len(config.NativeViews) != 0 || config.WindowMode == platform.WindowPreview {
		if err := w.startCPU(); err != nil {
			w.cleanup()
			return nil, err
		}
	}
	if config.Actions != nil {
		w.installActions(config.Actions)
	}
	if config.DynamicTextInput || config.TextInput != nil {
		w.ime = newGTKIME(w)
	}
	text.bindSettings(func() xsettings { return a.settings })
	text.bindScale(func() float32 { return w.scale })
	text.bindCaretWaker(func(generation uint32) {
		a.enqueue(func() { w.blinkCaret(generation) })
	})
	if config.Waker != nil && config.OnRedraw != nil {
		config.Waker.Bind(w.wake)
	}
	a.windows[w.id] = w
	a.atspiOpened(w)
	a.retryDesktopWatch()
	w.viewRects = append(w.viewRects, config.NativeViews...)
	if config.Web != nil && config.Web.Ready != nil {
		a.enqueue(func() {
			if !w.closed {
				config.Web.Ready()
			}
		})
	}
	if config.Maximized && config.WindowMode != platform.WindowPanel && config.WindowMode != platform.WindowPreview {
		g.windowMaximize(w.toplevel)
		// The state event that confirms it may come after the loop starts, or not at
		// all on a compositor of its own: report the state the window opens in now,
		// as the other adapters do, and let the event only report changes.
		if !w.maximized {
			w.maximized = true
			if config.OnMaximize != nil {
				config.OnMaximize(true)
			}
		}
	}
	w.announceWaylandClientDecorations()
	g.widgetShowAll(w.toplevel)
	if a.firstErr != nil {
		err := a.firstErr
		w.destroy()
		return nil, err
	}
	if config.Transparent && config.OnTransparentChange != nil {
		config.OnTransparentChange(w.config.Transparent)
	}
	return w, nil
}

// GTK selects the display after the application has already requested
// transparency. Only a custom-titlebar Wayland window can honor the request.
func (w *gtkWindow) configureTransparency() {
	if !w.config.Transparent {
		return
	}
	g := w.g
	var visual uintptr
	if w.app.wayland && w.config.WindowMode == platform.WindowCustomTitlebar {
		visual = g.gdkScreenRGBAVisual(g.widgetGetScreen(w.toplevel))
	}
	clear := &w.config.ClearColor
	if visual == 0 {
		w.config.Transparent = false
		if *clear == (platform.Color{}) {
			*clear = platform.DefaultClearColor()
		} else {
			clear.Alpha = 1
		}
		return
	}
	// Let the desktop show through the GTK parent of the content subsurface.
	g.windowSetVisual(w.toplevel, visual)
	g.windowSetVisual(w.area, visual)
	g.windowSetAppPaint(w.toplevel, 1)
	// Both the ARGB canvas and the Vulkan attachment store the clear
	// color directly, before blending the scene over it.
	clear.Red *= clear.Alpha
	clear.Green *= clear.Alpha
	clear.Blue *= clear.Alpha
}

func (w *gtkWindow) firstPaint() {
	if w.firstFrame {
		return
	}
	w.firstFrame = true
	if !w.profileStart.IsZero() {
		backend, renderer := "gtk-x11", "cpu"
		if w.app.wayland {
			backend = "wayland"
		}
		if w.wl != nil && w.wl.gpu != nil {
			renderer = "vulkan"
		}
		fmt.Fprintf(os.Stderr, "viva_backend=%s\nviva_renderer=%s\nviva_first_frame_ms=%.3f\n", backend, renderer, float64(time.Since(w.profileStart).Microseconds())/1000)
	}
	if os.Getenv("VIVA_TEST_AUTOCLOSE") != "" {
		w.Close()
	}
}

// On X11 the popup follows the pointer's monitor and respects its work area.
// Native Wayland clients leave placement to the compositor.
func (w *gtkWindow) notificationMonitor(display uintptr) uintptr {
	if w.app.wayland {
		return 0
	}
	g := w.g
	if w.config.HasOrigin {
		at := w.config.Origin
		if monitor := g.gdkMonitorAtPoint(display, int32(at.X*w.ratio), int32(at.Y*w.ratio)); monitor != 0 {
			return monitor
		}
	}
	if seat := g.gdkDisplaySeat(display); seat != 0 {
		if pointer := g.gdkSeatPointer(seat); pointer != 0 {
			var x, y int32
			g.gdkDevicePosition(pointer, nil, &x, &y)
			if m := g.gdkMonitorAtPoint(display, x, y); m != 0 {
				return m
			}
		}
	}
	if monitor := g.gdkDisplayPrimary(display); monitor != 0 {
		return monitor
	}
	return g.gdkMonitorAtIndex(display, 0)
}

// x11Scale decides the unit and the scale on X11 from the desktop's settings, in the order
// display_scale.go gives.
func (w *gtkWindow) x11Scale(display uintptr) (unit int32, scale float32) {
	return w.scaleOfMonitor(w.g.gdkDisplayPrimary(display))
}

// scaleOfMonitor is x11Scale for one monitor, 0 for none: the unit and scale a window on it has.
func (w *gtkWindow) scaleOfMonitor(m uintptr) (unit int32, scale float32) {
	g := w.g
	unit = 1
	var monitor monitorGeometry
	inputs := scaleInputs{
		VivaScale:            os.Getenv("VIVA_SCALE"),
		QtScaleFactor:        os.Getenv("QT_SCALE_FACTOR"),
		QtScreenScaleFactors: os.Getenv("QT_SCREEN_SCALE_FACTORS"),
		GdkScale:             os.Getenv("GDK_SCALE"),
	}
	if m != 0 {
		unit = max(g.gdkMonitorScale(m), 1)
		var rect [4]int32
		g.gdkMonitorGeometry(m, &rect)
		monitor = monitorGeometry{X: int(rect[0]), Y: int(rect[1]), Width: int(rect[2]) * int(unit), Height: int(rect[3]) * int(unit), WidthMM: int(g.gdkMonitorWidthMM(m)), HeightMM: int(g.gdkMonitorHeightMM(m)), valid: true}
	}
	inputs.Monitor = monitor
	inputs.XSettings = w.app.settings
	inputs.XSettings.WindowScale, inputs.XSettings.hasWindowScale = unit, true
	scale, _ = chooseScale(inputs)
	if unit > 1 {
		// GTK already draws the window at its own factor: the window is that many device pixels
		// to a widget unit, whatever else was asked for.
		scale = float32(unit)
	}
	return unit, scale
}

// Close, Hide and Show may be called from any goroutine.
func (w *gtkWindow) Close() {
	w.app.enqueue(func() { w.destroy() })
}

func (w *gtkWindow) Hide() { w.app.enqueue(w.hide) }

func (w *gtkWindow) hide() {
	if w.closed {
		return
	}
	if !w.hidden {
		w.restoreMaximized = w.maximized
		w.hidden = true
		w.maximizePending = false
	}
	// GTK may destroy the borrowed wl_surface before emitting unmap.
	// Detach the subsurface and its protocol objects before the surface goes away.
	if w.wl != nil {
		w.wl.detach()
	}
	w.g.widgetHide(w.toplevel)
}

func (w *gtkWindow) SetFullscreen(fullscreen bool) error {
	w.app.enqueue(func() {
		if !w.closed {
			if fullscreen {
				w.fullscreenOn(false)
			} else {
				w.g.windowUnfullscreen(w.toplevel)
				w.fullscreenOnOneMonitor()
			}
		}
	})
	return nil
}

func (w *gtkWindow) Fullscreen() bool { return w.fullscreen.Load() }

// SetTitle changes the toplevel's title on the GTK thread.
func (w *gtkWindow) SetTitle(title string) error {
	w.app.enqueue(func() {
		if !w.closed {
			value := cString(title)
			w.g.windowSetTitle(w.toplevel, &value[0])
		}
	})
	return nil
}

func (w *gtkWindow) Minimize() error {
	w.app.Post(func() {
		if !w.closed {
			w.g.windowIconify(w.toplevel)
		}
	})
	return nil
}

func (w *gtkWindow) SetAlwaysOnTop(enabled bool) error {
	if w == nil || w.app == nil {
		return fmt.Errorf("linux: window is closed")
	}
	switch w.config.WindowMode {
	case platform.WindowPanel, platform.WindowPreview, platform.WindowNotification:
		return platform.ErrAlwaysOnTopUnsupported
	}
	if w.app.wayland {
		return platform.ErrAlwaysOnTopUnsupported
	}
	w.app.enqueue(func() {
		if !w.closed {
			value := int32(0)
			if enabled {
				value = 1
			}
			w.g.windowKeepAbove(w.toplevel, value)
		}
	})
	return nil
}

func (w *gtkWindow) Show() { w.app.enqueue(w.show) }

func (w *gtkWindow) show() {
	if w.closed {
		return
	}
	wasHidden := w.hidden
	restoreMaximized := w.restoreMaximized
	w.hidden = false
	w.restoreMaximized = false
	canMaximize := w.config.WindowMode != platform.WindowPanel && w.config.WindowMode != platform.WindowPreview
	switch {
	case w.g.widgetIsVisible(w.toplevel) == 0:
		if restoreMaximized && canMaximize {
			w.maximizePending = true
			w.maximizeTarget = true
			w.g.windowMaximize(w.toplevel)
		}
		w.g.widgetShowAll(w.toplevel)
	case w.minimized:
		w.g.windowDeiconify(w.toplevel)
	case !w.app.wayland && w.config.WindowMode != platform.WindowNotification:
		w.g.windowPresent(w.toplevel)
	}
	if wasHidden && restoreMaximized && canMaximize {
		w.maximized = true
	}
	// A Wayland client cannot raise its window: gtk_window_present on a window that is
	// mapped never returns in GDK 3.24 (it spins in the event source), and the compositor
	// decides what is in front.
}

func (w *gtkWindow) Frame() (gfx.Rect, bool) {
	if frame := w.frame.Load(); frame != nil {
		return *frame, true
	}
	return gfx.Rect{}, false
}

// wake is the Waker: one OnRedraw on the loop's thread, however many wakes came before it ran.
func (w *gtkWindow) wake() {
	if w.redrawRequested.Swap(true) {
		return
	}
	w.g.idleAdd(callbacks().redraw, w.id)
}

func (w *gtkWindow) redraw() {
	if w.closed || w.config.OnRedraw == nil {
		return
	}
	frame, err := w.config.OnRedraw()
	w.present(frame, err)
}

// appRedraw is a redraw that follows an application callback the adapter ran
// without a wake of its own.
func (w *gtkWindow) appRedraw() {
	handler := w.config.AppRedraw()
	if w.closed || handler == nil {
		return
	}
	frame, err := handler()
	w.present(frame, err)
}

func (w *gtkWindow) blinkCaret(generation uint32) {
	if w.closed {
		return
	}
	// The caret's frame is already the text layer's own scene: it does not go through prepare.
	if frame, changed := w.text.blinkCaret(generation); changed {
		w.apply(frame)
	}
}

// destroy closes the window and runs what its closing means.
func (w *gtkWindow) destroy() {
	if w.destroying || w.closed {
		return
	}
	w.destroying = true
	// Input modules may disconnect signals from the widget that owns this window.
	if ime := w.ime; ime != nil {
		w.ime = nil
		ime.close()
	}
	// Detach the subsurface and its protocol objects before GTK destroys the borrowed wl_surface.
	if w.wl != nil {
		w.wl.detach()
	}
	w.g.widgetDestroy(w.toplevel)
}

// destroyed is GTK saying the window is gone.
func (w *gtkWindow) destroyed() {
	w.cleanup()
	if w.config.OnClosed != nil {
		w.config.OnClosed()
	}
	if len(w.app.windows) == 0 {
		w.app.stop()
	}
}

// cleanup releases everything the window holds. It runs once.
func (w *gtkWindow) cleanup() {
	if w.closed {
		return
	}
	w.closed = true
	w.idle.Stop()
	w.cancelFileDrag()
	w.closeDecoration()
	for _, v := range w.views {
		v.release()
	}
	w.views = nil
	w.app.atspiClosed(w)
	delete(w.app.windows, w.id)
	if w.config.Waker != nil && w.config.OnRedraw != nil {
		w.config.Waker.Unbind()
	}
	if w.ime != nil {
		w.ime.close()
		w.ime = nil
	}
	if w.wl != nil {
		w.wl.close()
		w.wl = nil
	}
	if w.pointerCapture != 0 {
		w.g.objectUnref(w.pointerCapture)
		w.pointerCapture = 0
	}
	w.releaseSurface()
	if w.scene != nil {
		w.scene.Close()
		w.scene = nil
	}
	if w.text != nil {
		w.text.close()
	}
	if w.services != nil {
		w.services.close()
		w.services = nil
	}
}

// closeRequested handles the window manager's close button. It reports whether the application
// took the decision.
func (w *gtkWindow) closeRequested() bool {
	if w.config.OnCloseRequest == nil || w.config.WindowMode == platform.WindowPanel {
		return false
	}
	w.config.OnCloseRequest(func() { w.Close() })
	return true
}

// mapChanged is the window being shown or hidden.
func (w *gtkWindow) mapChanged(on bool) {
	if !on && w.wl != nil {
		// GDK can unmap the parent before reporting a focus-out for its child.
		// End this IM session before the parent's Wayland surface is replaced.
		// This runs inside GTK's unmap emission, where a panel must not be
		// destroyed: Hide keeps the window for Show, so only the keyboard state
		// changes here. A focus-out that GDK reports later finds the state
		// already changed and does nothing.
		w.focusSerial++
		if w.focused {
			w.setKeyboard(false)
		} else if w.ime != nil && w.ime.focused {
			w.ime.setFocused(false)
		}
		*w.pointer.clicks = input.ClickCounter{}
		w.pointer.pending, w.pointer.pendingDelivery = false, false
	}
	if on && w.originPending {
		// The window manager decorates the window after it is mapped; its frame is known a moment
		// later.
		time.AfterFunc(250*time.Millisecond, func() { w.app.enqueue(w.correctOrigin) })
	}
	if w.wl != nil {
		// Whether the compositor has a surface for the window decides whether there is anything to
		// attach to.
		w.wl.mapped(w, on)
	}
	if w.config.OnVisibility != nil && (!w.visibleKnown || w.visible != on) {
		w.visibleKnown, w.visible = true, on
		w.config.OnVisibility(on)
	}
}

// installActions fills in what the controls Viva draws in a custom title bar call.
func (w *gtkWindow) installActions(actions *platform.WindowActions) {
	g := w.g
	actions.Minimize = func() { g.windowIconify(w.toplevel) }
	actions.ToggleMaximize = func() {
		w.maximizePending = false
		if g.windowIsMaximized(w.toplevel) != 0 {
			g.windowUnmaximize(w.toplevel)
		} else {
			g.windowMaximize(w.toplevel)
		}
	}
	actions.RequestClose = func() {
		if !w.closeRequested() {
			w.Close()
		}
	}
	actions.Maximized = func() bool { return w.maximized }
}

// announceWaylandClientDecorations tells GDK that a window whose chrome Viva draws itself has no
// server-side decorations. GTK 3 maps gtk_window_set_decorated(FALSE) to an SSD announcement on
// Wayland, so a compositor that follows negotiated decorations draws a title bar above this
// window's own chrome. Announcing client-side decorations before the first map makes the
// compositor leave the window undecorated.
func (w *gtkWindow) announceWaylandClientDecorations() {
	if !w.app.wayland || w.g.gdkWaylandWindowAnnounceCSD == nil {
		return
	}
	switch w.config.WindowMode {
	case platform.WindowFrameless, platform.WindowCustomTitlebar, platform.WindowNotification, platform.WindowPanel:
	default:
		return
	}
	w.g.widgetRealize(w.toplevel)
	if window := w.g.widgetGetWindow(w.toplevel); window != 0 {
		w.g.gdkWaylandWindowAnnounceCSD(window)
	}
}

// setMinimumSize applies MinWidth and MinHeight, the content area's least size in logical pixels.
func (w *gtkWindow) setMinimumSize() {
	if w.config.MinWidth <= 0 && w.config.MinHeight <= 0 {
		return
	}
	geometry := gdkGeometry{
		MinWidth:  int32(math.Ceil(float64(float32(w.config.MinWidth) * w.ratio))),
		MinHeight: int32(math.Ceil(float64(float32(w.config.MinHeight) * w.ratio))),
	}
	w.g.windowSetGeometry(w.toplevel, 0, &geometry, gdkHintMinSize)
}

type waylandResizeState struct {
	active       bool
	ending       bool
	endedAt      time.Time
	prevW, prevH int32
	lastW, lastH int32
	gen          uint64
}

// beginWaylandResize tracks an interactive Wayland edge resize so a stale
// configure(0, 0) snap-back from GTK 3 on pointer release can be reverted.
func (w *gtkWindow) beginWaylandResize() {
	if !w.app.wayland {
		return
	}
	curW := int32(math.Round(float64(w.width * w.ratio)))
	curH := int32(math.Round(float64(w.height * w.ratio)))
	w.waylandResize = waylandResizeState{
		active: true,
		prevW:  curW,
		prevH:  curH,
		lastW:  curW,
		lastH:  curH,
		gen:    w.waylandResize.gen + 1,
	}
}

func (w *gtkWindow) endWaylandResizeGrab() {
	if !w.waylandResize.active || w.waylandResize.ending {
		return
	}
	w.waylandResize.ending = true
	w.waylandResize.endedAt = time.Now()
}

// allocated is the drawing area getting a size: the window was shown, resized or rescaled.
func (w *gtkWindow) allocated(widget uintptr, x, y, width, height int32) {
	if w.closed || width <= 0 || height <= 0 {
		return
	}
	w.syncFullscreen()
	if w.handleWaylandResizeAllocated(width, height) {
		return
	}
	logicalWidth, logicalHeight := float32(width)/w.ratio, float32(height)/w.ratio
	if w.wl != nil {
		w.wl.positioned(x, y)
	}
	if w.allocated0 && logicalWidth == w.width && logicalHeight == w.height {
		return
	}
	w.allocated0 = true
	w.width, w.height = logicalWidth, logicalHeight
	w.resize()
}

// handleWaylandResizeAllocated tracks sizes during an interactive Wayland
// resize drag and recovers from GTK 3's one-configure-behind snap-back when
// a compositor sends xdg_toplevel.configure(0, 0, [ACTIVATED]) on release.
// Recovery is scoped strictly to the active drag, and any newer allocation
// invalidates a previously queued restore.
func (w *gtkWindow) handleWaylandResizeAllocated(width, height int32) bool {
	r := &w.waylandResize
	if !r.active {
		r.gen++
		return false
	}
	if w.maximized || w.fullscreen.Load() {
		*r = waylandResizeState{gen: r.gen + 1}
		return false
	}
	if r.ending {
		if time.Since(r.endedAt) > 250*time.Millisecond {
			*r = waylandResizeState{gen: r.gen + 1}
			return false
		}
		if width == r.prevW && height == r.prevH && (width != r.lastW || height != r.lastH) {
			targetW, targetH := r.lastW, r.lastH
			gen := r.gen + 1
			*r = waylandResizeState{gen: gen}
			w.app.enqueue(func() {
				if !w.closed && !w.maximized && !w.fullscreen.Load() && w.waylandResize.gen == gen {
					w.g.windowResize(w.toplevel, targetW, targetH)
				}
			})
			return true
		}
		gen := r.gen + 1
		if width != r.lastW || height != r.lastH {
			// A real allocation arrived before any delayed snap-back: the
			// drag is over, so later allocations must not be intercepted.
			*r = waylandResizeState{gen: gen}
			return false
		}
		r.gen = gen
		return false
	}
	if width != r.lastW || height != r.lastH {
		r.prevW, r.prevH = r.lastW, r.lastH
		r.lastW, r.lastH = width, height
		r.gen++
	}
	return false
}

func (w *gtkWindow) startCPU() error {
	services, err := newTextServices()
	if err != nil {
		return err
	}
	width, height := w.deviceSize()
	rectangles, labels := w.text.initial()
	w.scene, err = newSoftScene(services, width, height, w.scale, w.config.ClearColor, rectangles, labels)
	if err != nil {
		services.close()
		return err
	}
	w.services = services
	return nil
}

func (w *gtkWindow) deviceSize() (int, int) {
	// On X11 the canvas is the drawing area, whole device pixels; on Wayland it is the logical size
	// at the compositor's scale, which the viewport maps onto it.
	deviceWidth := max(int(math.Round(float64(w.width*w.scale))), 1)
	deviceHeight := max(int(math.Round(float64(w.height*w.scale))), 1)
	if w.wl == nil {
		deviceWidth = max(int(math.Round(float64(w.width*w.ratio)))*int(w.unit), 1)
		deviceHeight = max(int(math.Round(float64(w.height*w.ratio)))*int(w.unit), 1)
	}
	return deviceWidth, deviceHeight
}

// resize updates the viewport before submitting the first frame at its new size.
func (w *gtkWindow) resize() {
	deviceWidth, deviceHeight := w.deviceSize()
	if w.scene != nil {
		w.releaseSurface()
		if err := w.scene.SetScale(w.scale); err != nil {
			w.app.fail(err)
			return
		}
		if err := w.scene.Resize(deviceWidth, deviceHeight); err != nil {
			w.app.fail(err)
			return
		}
	}
	if w.wl != nil {
		w.wl.resized(w)
	}
	if len(w.viewRects) > 0 {
		w.layoutViews()
	}
	if w.config.OnResize != nil {
		frame, err := w.config.OnResize(platform.Size{Width: w.width, Height: w.height, Scale: w.scale})
		w.present(frame, err)
	}
	w.queuePaint()
}

// setScale moves the window to another scale (Wayland's preferred scale, or a desktop setting).
func (w *gtkWindow) setScale(scale float32) {
	if w.closed || scale == w.scale || !(scale >= 1) {
		return
	}
	w.scale = scale
	if w.allocated0 {
		w.resize()
	}
}

// present takes a frame the application returned: into the scene, and on to the screen.
func (w *gtkWindow) present(frame platform.Frame, err error) {
	if w.closed {
		return
	}
	if err != nil {
		w.app.fail(err)
		return
	}
	if w.ime != nil {
		defer w.ime.sync()
	}
	if frame.Accessibility != nil {
		w.app.atspiFrame(w, frame.Accessibility)
	}
	if frame.NativeViews != nil {
		w.setNativeViews(frame.NativeViews)
	}
	merged, dirty, err := w.text.prepare(frame)
	if err != nil {
		w.app.fail(err)
		return
	}
	if dirty {
		w.idle.Painted()
		w.apply(merged)
	}
	if w.config.FramePresented != nil {
		// The frame is shown, or had nothing to show: a present-paced frame
		// clock asks for the next one only now, so the event loop stays idle
		// between frames and keeps reading input.
		w.config.FramePresented()
	}
}

// apply puts a frame the text layer has merged into the scene, and on to the screen.
func (w *gtkWindow) apply(frame platform.Frame) {
	if w.scene == nil {
		if w.wl != nil && w.wl.gpu != nil {
			changed, err := w.wl.gpu.Apply(frame)
			if err != nil {
				w.wl.fallback(err)
			} else if changed {
				w.wl.pending = true
			}
			w.queuePaint()
		}
		return
	}
	changed, err := w.scene.Apply(frame)
	if err != nil {
		w.app.fail(err)
		return
	}
	if len(w.scene.Views) > 0 {
		// What Viva draws over a page decides where the pointer is the page's.
		w.updateOverlayRegions()
	}
	if changed {
		w.queuePaint()
	}
}

// queuePaint asks for the scene's pending damage to reach the screen.
func (w *gtkWindow) queuePaint() {
	if w.closed || (w.scene != nil && !w.scene.Pending()) {
		return
	}
	if w.wl != nil {
		w.wl.present(w)
		return
	}
	unit := int(w.unit)
	for _, d := range w.scene.Damage.Rects() {
		left, top := d.Left/unit, d.Top/unit
		w.g.widgetQueueDrawArea(w.area, int32(left), int32(top), int32((d.Right+unit-1)/unit-left), int32((d.Bottom+unit-1)/unit-top))
		if len(w.pieces) > 0 {
			w.invalidatePieces(int32(left), int32(top), int32((d.Right+unit-1)/unit), int32((d.Bottom+unit-1)/unit))
		}
	}
}

// draw copies the CPU canvas to the exposed part of a GTK drawing area.
func (w *gtkWindow) draw(widget, cr uintptr) {
	if w.closed || w.wl != nil {
		return
	}
	w.scene.Paint()
	surface := w.canvasSurface()
	if surface == 0 {
		return
	}
	g := w.g
	g.cairoSurfaceFlush(surface)
	g.cairoSurfaceDirty(surface)
	// A piece shows its part of the canvas.
	originX, originY := w.eventOffset(widget)
	g.cairoSetSource(cr, surface, -originX, -originY)
	if widget != w.area {
		// A piece is a window of the display server's own, whose surface SRC does not treat as
		// the window's picture.
		g.cairoSetOperator(cr, cairoOperatorOver)
	} else {
		g.cairoSetOperator(cr, cairoOperatorSrc)
	}
	g.cairoPaint(cr)
	w.firstPaint()
}

// canvasSurface wraps the canvas for cairo. The surface shares the canvas's pixels, and goes when
// the canvas is replaced.
func (w *gtkWindow) canvasSurface() uintptr {
	if w.cairoSurface != 0 {
		return w.cairoSurface
	}
	canvas := w.scene.Canvas
	surface := w.g.cairoSurfaceForData(&canvas.Pix[0], cairoFormatARGB32, int32(canvas.Width), int32(canvas.Height), int32(canvas.Stride))
	if surface == 0 {
		return 0
	}
	w.g.cairoDeviceScale(surface, float64(w.unit), float64(w.unit))
	w.cairoSurface = surface
	return surface
}

func (w *gtkWindow) releaseSurface() {
	if w.cairoSurface != 0 {
		w.g.cairoSurfaceDestroy(w.cairoSurface)
		w.cairoSurface = 0
	}
}

// reportFrame tells the application where the content is on the screen after the window moved or
// changed size, when the display server says.
func (w *gtkWindow) reportFrame() {
	if w.app.wayland || w.closed {
		return
	}
	w.syncFullscreen()
	if w.decoration.changing {
		return
	}

	window := w.g.widgetGetWindow(w.area)
	if window == 0 {
		return
	}
	var x, y int32
	w.g.gdkWindowOrigin(window, &x, &y)
	frame := gfx.Rect{X: float32(x) / w.ratio, Y: float32(y) / w.ratio, Width: w.width, Height: w.height}
	if previous := w.frame.Load(); previous != nil && *previous == frame {
		return
	}
	w.frame.Store(&frame)
	if w.config.OnFrameChange != nil && !w.maximized && !w.fullscreen.Load() {
		w.config.OnFrameChange(frame)
	}
}

// The window is a target of the accessibility bridge.

func (w *gtkWindow) atspiConfig() *platform.Config { return &w.config }

// atspiGeometry is the content's place on the screen in device pixels. Wayland does not tell a
// window where it is, so a reader gets coordinates relative to the window.
func (w *gtkWindow) atspiGeometry() (int, int, float32) {
	if w.app.wayland {
		return 0, 0, w.scale
	}
	if frame := w.frame.Load(); frame != nil {
		return int(frame.X * w.scale), int(frame.Y * w.scale), w.scale
	}
	return 0, 0, w.scale
}

func (w *gtkWindow) atspiPresent(frame platform.Frame) error {
	w.present(frame, nil)
	return nil
}

// refreshText draws the window's text again, after the desktop's fonts changed.
func (w *gtkWindow) refreshText() {
	if w.closed {
		return
	}
	if w.scene == nil {
		if w.wl != nil && w.wl.gpu != nil {
			if err := w.wl.gpu.RefreshText(); err != nil {
				w.wl.fallback(err)
			}
			w.wl.pending = true
			w.queuePaint()
		}
		return
	}
	if err := w.scene.RefreshText(); err != nil {
		w.app.fail(err)
		return
	}
	w.queuePaint()
}

// rescale follows the desktop's scale changing under a window on X11: the logical size stays, the
// window takes the device size that gives at the new scale.
func (w *gtkWindow) rescale() {
	if w.closed || w.app.wayland {
		return
	}
	unit, scale := w.x11Scale(w.g.gdkDisplayDefault())
	if unit == w.unit && scale == w.scale {
		return
	}
	w.unit, w.scale, w.ratio = unit, scale, scale/float32(unit)
	w.setMinimumSize()
	w.allocated0 = false
	w.g.windowResize(w.toplevel, int32(math.Round(float64(w.width*w.ratio))), int32(math.Round(float64(w.height*w.ratio))))
}
