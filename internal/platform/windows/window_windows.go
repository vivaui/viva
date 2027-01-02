package windows

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/input"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/text"
)

const (
	wmDestroy          = 2
	wmMove             = 3
	wmSize             = 5
	wmKillFocus        = 8
	wmSetFocus         = 7
	wmPaint            = 15
	wmClose            = 16
	wmQueryEndSession  = 0x0011 // WM_QUERYENDSESSION
	wmEndSession       = 0x0016 // WM_ENDSESSION
	wmErase            = 20
	wmSetCursor        = 32
	wmGetObject        = 61
	wmWindowPosChanged = 0x0047
	wmNCCreate         = 129
	wmDisplayChange    = 126
	wmNCHitTest        = 132
	wmKeyDown          = 256
	wmChar             = 258
	wmSysKeyDown       = 260
	wmIMEStart         = 269
	wmIMEEnd           = 270
	wmIMEComposition   = 271
	wmIMERequest       = 0x0288
	wmCopy             = 0x0301
	wmTimer            = 275
	mkLButton          = 1
	mkAnyButton        = 0x73 // MK_LBUTTON, MK_RBUTTON, MK_MBUTTON, MK_XBUTTON1 and MK_XBUTTON2
	wmMouseMove        = 512
	wmLeftDown         = 513
	wmLeftUp           = 514
	wmRightDown        = 516
	wmRightUp          = 517
	wmMiddleDown       = 519
	wmMiddleUp         = 520
	wmXButtonDown      = 523
	wmXButtonUp        = 524
	wmWheel            = 522
	wmHorizontalWheel  = 526
	wmCaptureChanged   = 533
	wmEnterSizeMove    = 0x0231
	wmExitSizeMove     = 0x0232
	wmSettingChange    = 26
	wmFontChange       = 29
	wmMouseLeave       = 675
	wmDPIChanged       = 736
	wmAllowClose       = 32769
	wmApplyCursor      = 32770
	wmRedraw           = 32771
	wmSetSize          = 0x8052
	wsOverlappedWindow = 0x00cf0000
	swpShow            = 0x0040
	swpHide            = 0x0080
)

const (
	spiSetFontSmoothing            = 0x4b
	spiSetFontSmoothingContrast    = 0x200b
	spiSetFontSmoothingType        = 0x200d
	spiSetFontSmoothingOrientation = 0x2013
)

type windowState struct {
	promiseGesture *promiseGesture
	// pendingTitle is the title SetTitle asked for, applied on the window thread.
	pendingTitle       titleRequest
	pendingWatermark   watermarkRequest
	watermark          *watermarkOverlay
	pendingIcon        iconRequest
	decoration         windowDecoration
	fullscreen         atomic.Bool
	fullscreenChanging bool
	// fullscreenSpan is whether the fullscreen window covers every monitor.
	fullscreenSpan      bool
	fullscreenDisplay   uintptr
	fullscreenStyle     uint32
	fullscreenPlacement windowPlacement
	backdropState
	transparency                                 platform.WindowTransparency
	transparencyChanged                          func(bool)
	application                                  *windowsApplication
	config                                       platform.Config
	renderer                                     renderer
	window                                       uintptr
	ready, tracking, sizing, sizingMove          bool
	timerPeriodSet                               bool
	redrawRequested, paintPending, resizePending bool
	resizeTimerInterval                          uintptr
	resizeMonitor, resizeMonitorInterval         uintptr // the monitor resizeMonitorInterval was queried for
	// resizeMonitorFrame is the refresh period of resizeMonitor, and
	// resizeServed when a drag last laid the window out (see wmSize).
	resizeMonitorFrame time.Duration
	resizeServed       time.Time
	minimized          bool
	trimArmed          bool      // the idle timer that trims driver memory is running
	lastPresent        time.Time // when the window last presented a frame
	// hiddenByShow is set while ShowWindow has the window hidden; shownVisible is the last
	// visibility reported to OnVisibility, with ok set once one has been. A window opened
	// with StartHidden begins with hiddenByShow set, as if ShowWindow had hidden it.
	hiddenByShow, shownVisible, shownKnown bool
	// startMaximized is set when StartHidden withheld the SW_SHOWMAXIMIZED that
	// opens a Maximized window: the first Show applies it instead.
	startMaximized                         bool
	maximized                              bool
	lastFrame                              gfx.Rect
	scale                                  float32
	suppressDPIReposition                  bool
	scaleFixed                             bool // VIVA_SCALE set it: the display's own scale is ignored
	err                                    error
	pointerEvents, resizeEvents, keyEvents uint64
	started                                time.Time
	clicks                                 input.ClickCounter
	cursor                                 atomic.Uintptr
	redraws                                redrawQueue
	textState                              platform.TextState
	textScroll                             float32
	textMask                               string
	textDragging                           bool
	textDragAnchor                         int
	textInput                              platform.TextInput
	textEnabled, caretVisible, focused     bool
	// shortcuts says the application wants the system's shortcuts while the window is focused
	// (any goroutine sets it); shortcutsHeld says this window's share of the hook is installed.
	shortcuts                              atomic.Bool
	shortcutsHeld                          bool
	shortcutOffered                        bool
	menuKeys                               menuKeyboard
	caretTimer                             uintptr
	baseRectangleCount, baseTextLabelCount int
	textLabels                             []platform.TextLabel
	textRectangles                         []render.Rectangle
	textEngine                             gfx.TextEngine
	textSpans                              []gfx.TextSpan
	textRuns                               []gfx.TextRun
	captionPress                           captionPress
	imeComposing                           bool
	imeCancelling                          bool
	// imeDisabled says the window's input-method context is disassociated, and
	// imeContext holds the context to give back when it returns. A surface that
	// shows another machine's desktop asks for it (platform.TextInput.DisableIME):
	// the host's input method would otherwise take the keys that belong to the
	// machine on the other side.
	imeDisabled bool
	imeContext  uintptr
	// imeEpoch invalidates an older message tail when callbacks replace the
	// input or reenter native input delivery.
	imeEpoch uint64
	// textRevision advances for every installed acknowledgment or input owner;
	// an End that merely stops an IMM message tail must not discard its Result.
	textRevision uint64
	// textPolicyGeneration advances whenever the installed text input owner,
	// clipboard override metadata, or a Cut preflight policy is replaced.
	textPolicyGeneration         uint64
	pendingHighSurrogate         uint16
	accessibility                uiaTree
	pendingKey                   pendingKey
	deadKey                      bool
	icons                        [2]uintptr
	taskbarPropertiesSet         uint8
	drop                         *dropTarget
	wheel                        wheelSettings
	devices                      platform.DeviceRecovery
	ncTracking                   bool
	imeTarget                    text.Range
	imeHasTarget                 bool
	titlebarThemed, titlebarDark bool
	// borderColored records a DWM override, including DWMWA_COLOR_NONE.
	borderColored bool
	borderColor   uint32
	web           *webHost
}

var active atomic.Pointer[windowState]
var pending atomic.Pointer[windowState]
var windowStates sync.Map
var callbackOnce sync.Once
var callback uintptr

func Run(config platform.Config) error {
	return RunApplication(func(application platform.Application) error {
		_, err := application.OpenWindow(config)
		return err
	})
}

type windowsApplication struct {
	className *uint16
	instance  uintptr
	windows   int
	firstErr  error
	// thread is the event-loop thread, which Quit posts to; status holds the
	// application's status items, once it has any.
	thread uint32
	status *statusState
	// oleReady is set once OLE is initialized on the event-loop thread, which
	// a window needs to take files by drag and drop, and the taskbar needs to
	// draw a progress bar.
	oleReady bool
	// taskbar is the application's ITaskbarList3, made the first time a bar is
	// asked for; taskbarTried says the shell refused one, which it is not asked
	// again.
	taskbar      uintptr
	taskbarTried bool
	// posts are the functions other goroutines handed to Post; they are drained
	// on the event-loop thread. postWake coalesces the messages that wake it,
	// and wakeWindow is the message-only window that carries the wake.
	postMu     sync.Mutex
	posts      []func()
	postWake   atomic.Bool
	wakeWindow atomic.Uintptr
	// inGetMessage is true while RunApplication is blocked inside GetMessageW.
	// A synchronous cross-process WM_CLOSE or WM_ENDSESSION destroys the last
	// window before GetMessageW returns, so only then must PostQuitMessage wake it.
	inGetMessage bool
}

type nativeWindow struct {
	state  *windowState
	closed atomic.Bool
}

// reportFrame tells the application where its content area is now, in logical
// pixels of the window's display — except WindowNotification keeps its origin
// in physical desktop pixels, matching nativeWindow.Frame and placeNotification.
// It reports only changes.
func (state *windowState) reportFrame() {
	if !state.ready || state.config.OnFrameChange == nil || state.window == 0 || state.iconic() || state.zoomed() || state.fullscreen.Load() || state.fullscreenChanging || state.decoration.changing {
		return
	}
	var client rect
	if ok, _, _ := getClientRect.Call(state.window, uintptr(unsafe.Pointer(&client))); ok == 0 {
		return
	}
	var origin point
	if ok, _, _ := clientToScreen.Call(state.window, uintptr(unsafe.Pointer(&origin))); ok == 0 {
		return
	}
	scale := state.scale
	if scale <= 0 {
		scale = 1
	}
	x, y := float32(origin.X), float32(origin.Y)
	if state.config.WindowMode != platform.WindowNotification {
		x, y = x/scale, y/scale
	}
	frame := gfx.Rect{
		X: x, Y: y,
		Width:  float32(client.Right-client.Left) / scale,
		Height: float32(client.Bottom-client.Top) / scale,
	}
	if frame == state.lastFrame {
		return
	}
	state.lastFrame = frame
	state.config.OnFrameChange(frame)
}

func (window *nativeWindow) Close() {
	if window == nil || window.closed.Swap(true) {
		return
	}
	if handle := window.state.window; handle != 0 {
		postMessage.Call(handle, wmAllowClose, 0, 0)
	}
}

func RunApplication(start platform.ApplicationStart) error {
	status, _, _ := initializeCOM.Call(0, 2)
	if err := hresult(status); err != nil {
		return err
	}
	defer uninitializeCOM.Call()
	if setDPI.Find() == nil {
		setDPI.Call(^uintptr(3))
	}
	callbackOnce.Do(func() { callback = syscall.NewCallback(windowProc) })
	name, _ := syscall.UTF16PtrFromString("VivaNativeWindow")
	instance, _, _ := getModule.Call(0)
	cursor, _, _ := loadCursor.Call(0, 32512)
	class := windowClass{Size: uint32(unsafe.Sizeof(windowClass{})), Procedure: callback, Instance: instance, Cursor: cursor, Name: name}
	registered, _, classErr := registerClass.Call(uintptr(unsafe.Pointer(&class)))
	if registered == 0 {
		return fmt.Errorf("windows: register class: %w", classErr)
	}
	defer unregisterClass.Call(uintptr(unsafe.Pointer(name)), instance)
	application := &windowsApplication{className: name, instance: instance}
	thread, _, _ := getCurrentThread.Call()
	application.thread = uint32(thread)
	// The wake window exists before start, so work posted from the start
	// callback has somewhere to wake the loop even while a modal loop runs.
	if err := application.openWakeWindow(); err != nil {
		return err
	}
	defer application.closeWakeWindow()
	defer application.closeStatus()
	defer application.closeOLE()
	if err := start(application); err != nil {
		application.closeAll()
		return err
	}
	var event message
	for application.windows > 0 {
		application.inGetMessage = true
		received, _, messageErr := getMessage.Call(uintptr(unsafe.Pointer(&event)), 0, 0, 0)
		application.inGetMessage = false
		if int32(received) == -1 {
			application.closeAll()
			return fmt.Errorf("windows: event loop: %w", messageErr)
		}
		if received == 0 {
			break
		}
		application.dispatch(&event)
	}
	return application.firstErr
}

func (application *windowsApplication) dispatch(event *message) {
	if event.Window == 0 && event.Kind == wmQuitApplication {
		application.closeAll()
		return
	}
	if event.Window == 0 && event.Kind == wmPost {
		application.drainPosts()
		return
	}
	// A handled printable shortcut must never reach TranslateMessage:
	// it would enqueue WM_CHAR even if windowProc consumes WM_KEYDOWN.
	if offerQueuedShortcut(event) {
		return
	}
	translateMessage.Call(uintptr(unsafe.Pointer(event)))
	dispatchMessage.Call(uintptr(unsafe.Pointer(event)))
}

func (application *windowsApplication) OpenWindow(config platform.Config) (platform.Window, error) {
	watermark, err := platform.NormalizeWatermark(config.Watermark)
	if err != nil {
		return nil, err
	}
	config.Watermark = watermark
	if err := validateTextInput(config.TextInput); err != nil {
		return nil, err
	}
	state := &windowState{application: application, config: config, scale: 1, started: time.Now()}
	state.transparency = config.DynamicTransparency()
	if state.transparency.Enabled() {
		state.transparencyChanged = config.OnTransparentChange
		state.config.ClearColor = state.transparency.Clear()
	}
	if err := state.initializeText(); err != nil {
		return nil, err
	}
	// The live window owns its current frame. Do not pin the launch
	// snapshot through the callbacks' configuration after a page switch.
	state.config.Rectangles, state.config.TextLabels = nil, nil
	state.config.Accessibility, state.config.NativeViews = nil, nil
	state.config.TextInput = nil
	title, err := syscall.UTF16PtrFromString(config.Title)
	if err != nil {
		state.closeText()
		return nil, err
	}
	cursor, _, _ := loadCursor.Call(0, 32512)
	state.cursor.Store(cursor)
	style := uintptr(wsOverlappedWindow)
	var extendedStyle uintptr
	switch config.WindowMode {
	case platform.WindowFrameless:
		style = wsPopup
	case platform.WindowNotification:
		style = wsPopup
		extendedStyle = wsExToolWindow | wsExTopmost | wsExNoActivate
	case platform.WindowPanel:
		// A popup that has no taskbar button and stays above other windows.
		style = wsPopup
		extendedStyle = wsExToolWindow | wsExTopmost
	case platform.WindowPreview:
		// A preview floats above other windows but never takes focus or input.
		style = wsPopup
		extendedStyle = wsExToolWindow | wsExTopmost | wsExNoActivate | wsExTransparent
	}
	// DirectComposition owns the client pixels; an opaque redirection bitmap
	// underneath it would hide the native material.
	extendedStyle |= state.backdropWindowStyle()
	bounds := rect{Right: int32(config.Width), Bottom: int32(config.Height)}
	if !state.customFrame() {
		adjustWindowLegacy.Call(uintptr(unsafe.Pointer(&bounds)), style, 0, 0)
	}
	setApplicationIdentity(config.Class)
	pending.Store(state)
	state.window, _, err = createWindow.Call(extendedStyle, uintptr(unsafe.Pointer(application.className)), uintptr(unsafe.Pointer(title)), style, 0x80000000, 0x80000000, uintptr(bounds.Right-bounds.Left), uintptr(bounds.Bottom-bounds.Top), 0, 0, application.instance, 0)
	pending.CompareAndSwap(state, nil)
	if state.window == 0 {
		state.closeText()
		return nil, fmt.Errorf("windows: create window: %w", err)
	}
	// A window created with its input (config.TextInput) keeps the host's input
	// method off it already when the input asked for that (DisableIME).
	state.updateIMEAssociation()
	application.windows++
	if config.Waker != nil && config.OnRedraw != nil {
		config.Waker.Bind(func() {
			state.redraws.post(func() bool {
				if state.window == 0 {
					return false
				}
				posted, _, _ := postMessage.Call(state.window, wmRedraw, 0, 0)
				return posted != 0
			})
		})
	}
	if getDPI.Find() == nil {
		dpi, _, _ := getDPI.Call(state.window)
		if dpi > 0 {
			state.scale = float32(dpi) / 96
		}
	}
	if override, ok := scaleOverride(os.Getenv("VIVA_SCALE")); ok {
		state.scale, state.scaleFixed = override, true
	}
	state.configureClicks()
	state.wheel = readWheelSettings()
	state.applyTitlebarTheme()
	state.acceptFiles()
	state.setIcons(config.Icon)
	if state.scale != 1 && (config.HasOrigin || config.WindowMode == platform.WindowPanel) {
		width, height := state.outerWindowSize(style, state.scale)
		setWindowPosition.Call(state.window, 0, 0, 0, uintptr(width), uintptr(height), 0x16)
	}
	if config.WindowMode != platform.WindowPanel && config.WindowMode != platform.WindowNotification {
		if config.HasOrigin {
			state.placeAtOrigin(config.Origin)
		} else {
			state.placeOnScreen(style)
		}
	}
	state.configureBackdropRenderer()
	if state.transparency.Enabled() && !state.renderer.composition {
		// The desktop cannot show through an ordinary window: keep it opaque.
		state.config.ClearColor = state.transparency.Opaque()
	}
	state.renderer.mode = config.Renderer.Resolve()
	state.renderer.lowMemoryUploads = !config.D3D11LegacyUploads
	if err := state.renderer.initialize(state.window, state.config.ClearColor); err != nil {
		destroyWindow.Call(state.window)
		return nil, err
	}
	if config.WindowMode == platform.WindowPreview && !state.renderer.usesComposition() {
		destroyWindow.Call(state.window)
		return nil, errTransparentPreviewUnavailable
	}
	if err := state.renderer.apply(platform.Frame{Update: initialUpdate(len(state.textRectangles)), Rectangles: state.textRectangles, TextLabels: state.textLabels}); err != nil {
		destroyWindow.Call(state.window)
		return nil, err
	}
	if err := state.accessibility.initialize(state, config.Accessibility); err != nil {
		destroyWindow.Call(state.window)
		return nil, err
	}
	state.installFrame()
	state.applyTransparent()
	if state.transparency.Enabled() && state.transparencyChanged != nil {
		state.transparencyChanged(state.renderer.composition && state.transparency.Active())
	} else if config.Transparent && config.OnTransparentChange != nil {
		config.OnTransparentChange(state.renderer.composition)
	}
	if config.SetFrameInterval != nil {
		// Present(1) in WM_PAINT blocks until the display takes the frame, so
		// the display paces the window; the runtime needs no interval of its own.
		config.SetFrameInterval(0)
	}
	state.watchBackdropPower()
	state.applyBackdrop()
	state.applyBorderColor()
	state.ready = true
	if state.activeBackdrop() {
		postMessage.Call(state.window, wmRedraw, 0, 0)
	}
	if config.WindowMode == platform.WindowNotification {
		state.placeNotification()
		showWindow.Call(state.window, swShowNoActivate)
	} else if config.WindowMode == platform.WindowPanel {
		state.placePanel()
		showWindow.Call(state.window, swShow)
		setForegroundWindow.Call(state.window)
	} else if config.WindowMode == platform.WindowPreview {
		// A window with no redirection bitmap may be shown with an empty update
		// region. Its retained scene is ready, so make the first paint submit it
		// instead of treating the empty region as "nothing to draw".
		state.paintPending = true
		showWindow.Call(state.window, swShowNoActivate)
		invalidateRect.Call(state.window, 0, 0)
	} else if config.StartHidden {
		// CreateWindowEx made the window hidden and nothing has shown it. Leave
		// it that way: a launch at login opens its window in the status area
		// without flashing a window or taking the foreground first. Report
		// the initial hidden state so the painter holds its wakes back until
		// the position change that makes the window visible.
		state.hiddenByShow = true
		state.startMaximized = config.Maximized
		state.reportVisibility()
	} else if config.Maximized {
		showWindow.Call(state.window, swShowMaximized)
		setForegroundWindow.Call(state.window)
	} else {
		showWindow.Call(state.window, 1)
		// ShowWindow activates a new window only while the calling process may
		// take the foreground; saying so explicitly covers a launch that handed
		// that permission to this process (AllowSetForegroundWindow). Windows
		// still refuses it when another window did not share the right.
		setForegroundWindow.Call(state.window)
	}
	updateWindow.Call(state.window)
	if config.Web != nil {
		state.web = newWebHost(state, config.Web, config.NativeViews)
		if config.Web.Ready != nil {
			postMessage.Call(state.window, wmWebReady, 0, 0)
		}
	}
	state.pendingWatermark.handle = state.window
	if err := state.syncWatermark(); err != nil {
		destroyWindow.Call(state.window)
		return nil, err
	}
	state.testEvents()
	return &nativeWindow{state: state}, nil
}

func (application *windowsApplication) closeAll() {
	windowStates.Range(func(key, value any) bool {
		state := value.(*windowState)
		if state.application == application && state.window != 0 {
			destroyWindow.Call(state.window)
		}
		return true
	})
	// The cursors this package made — the open and closed hands Win32 does not
	// ship — are destroyed once no window can still be showing them.
	closeGrabCursor()
	closeGrabbingCursor()
}

func windowProc(window, kind, first, second uintptr) (result uintptr) {
	var state *windowState
	if kind == wmNCCreate {
		state = pending.Load()
		if state != nil {
			state.window = window
			windowStates.Store(window, state)
			listenToClipboard(window) // a window opened after OnClipboardChange joins the watch
		}
	} else if value, ok := windowStates.Load(window); ok {
		state = value.(*windowState)
	}
	if state == nil {
		result, _, _ = defaultWindowProc.Call(window, kind, first, second)
		return
	}
	active.Store(state)
	defer func() {
		if recovered := recover(); recovered != nil {
			platform.ReportFault("window procedure", recovered)
			state.fail(fmt.Errorf("windows: event handler panicked: %v", recovered))
			result = 0
		}
	}()
	if state.imeCancelling && (kind == wmIMEStart || kind == wmIMEComposition || kind == wmIMEEnd) {
		return 0
	}
	switch kind {
	case wmAlwaysOnTop:
		if state.setAlwaysOnTop(first != 0) {
			return 1
		}
		return 0
	case wmSetSize:
		state.resizeClient(int(first&0xffff), int((first>>16)&0xffff))
		return 0
	case wmSetPosition:
		state.moveClient(int(int32(first)), int(int32(second)))
		return 0
	case wmBeginMove:
		state.beginSystemDrag(int(first))
		return 0
	case wmFullscreen:
		state.setFullscreen(first != fullscreenOff, first == fullscreenAllMonitors, second)
		return 0
	case wmSetWatermark:
		state.applyWatermark()
		return 0
	case wmChangeDecoration:
		state.applyDecoration()
		return 0
	case wmMenuKey:
		if state.ready {
			state.deliverMenuMessage(first, second)
			return 0
		}
	case wmSetTitle:
		state.applyTitle()
		return 0
	case wmUpdateIcon:
		state.applyIcon()
		return 0
	case wmSysCommand:
		if state.fullscreen.Load() {
			switch first & 0xfff0 {
			case 0xf000, 0xf010, scMaximize: // size, move, maximize
				return 0
			case scRestore:
				if !state.minimized {
					return 0
				}
			}
		}
	case wmDisplayChange:
		// A mode change can alter the refresh rate of the monitor already cached.
		state.resizeMonitorInterval = 0
		state.refreshResizeTimer()
		if state.fullscreen.Load() {
			state.fitFullscreenMonitor()
			return 0
		}
	case wmGetMinMaxInfo:
		defaultWindowProc.Call(window, kind, first, second)
		state.constrainTracking((*minMaxInfo)(pointer(second)))
		return 0
	case wmDestroy:
		state.releaseMenuKeyboard()
		state.shortcuts.Store(false)
		state.syncShortcutHook()
		state.destroyed(window)
		return 0
	case wmCaptureShortcuts:
		state.syncShortcutHook()
		return 0
	case wmAllowClose:
		destroyWindow.Call(window)
		return 0
	case wmApplyAppearance:
		state.settingsChanged()
		return 0
	case wmDragEnded:
		state.cancelPress()
		return 0
	case wmClipboardUpdate:
		notifyClipboardChange()
		return 0
	case wmHideWindow:
		showWindow.Call(window, swHide)
		return 0
	case 0x0021: // WM_MOUSEACTIVATE
		if state.config.WindowMode == platform.WindowNotification {
			return 3 // MA_NOACTIVATE: deliver the click, keep the previous keyboard focus.
		}
	case wmShowWindow:
		if state.config.WindowMode == platform.WindowNotification {
			showWindow.Call(window, swShowNoActivate)
			return 0
		}
		if state.startMaximized {
			// The first Show of a maximized StartHidden window opens it the way
			// OpenWindow opens a Maximized one that was shown at creation.
			state.startMaximized = false
			showWindow.Call(window, swShowMaximized)
			setForegroundWindow.Call(window)
			return 0
		}
		showOrRaise(window)
		return 0
	case wmClose:
		if state.config.OnCloseRequest != nil && state.config.WindowMode != platform.WindowPanel {
			state.config.OnCloseRequest(func() { postMessage.Call(window, wmAllowClose, 0, 0) })
		} else {
			destroyWindow.Call(window)
		}
		return 0
	case wmQueryEndSession:
		// Accept OS shutdown and Restart Manager close queries without closing yet;
		// the actual decision arrives in WM_ENDSESSION.
		return 1
	case wmEndSession:
		if first != 0 && state.application != nil {
			// The session or installer is closing the application: bypass
			// OnCloseRequest (such as close-to-tray) and tear down like Quit.
			state.application.closeAll()
		}
		return 0
	case wmErase:
		return state.eraseBackground(first)
	case wmApplyCursor:
		if cursor := state.cursor.Load(); cursor != 0 {
			setCursorNative.Call(cursor)
		}
		return 0
	case wmWebReady:
		if state.web != nil && state.config.Web != nil && state.config.Web.Ready != nil {
			state.config.Web.Ready()
		}
		return 0
	case wmRedraw:
		// Keep posted redraws coalesced until WM_PAINT lets hardware input run first.
		state.redrawRequested = true
		// A hidden or minimized window never receives WM_PAINT, so a wake that
		// only invalidated the window would never run OnWake. Run the redraw
		// here: the visibility gate runs OnWake and skips the paint, remembering
		// the frame the first wake after Show must draw.
		if state.hiddenByShow || state.iconic() {
			state.redrawRequested = false
			state.redraws.begin()
			if state.config.OnRedraw != nil {
				frame, redrawErr := state.config.OnRedraw()
				if err := state.frameWithText(frame, redrawErr, false); err != nil || state.window == 0 {
					return 0
				}
			}
			return 0
		}
		invalidateRect.Call(window, 0, 0)
		return 0
	case wmGetObject:
		if result, handled := state.accessibility.returnRawProvider(window, first, second); handled {
			return result
		}
	case wmAccessibility:
		state.runAccessibility()
		return 0
	case wmNCCalcSize:
		if state.fullscreen.Load() {
			return 0
		}
		if state.customFrame() {
			return state.calcSize(first, second)
		}
	case wmDPIChanged:
		if dpi := uint16(first >> 16); !state.scaleFixed && dpi > 0 {
			state.scale = float32(dpi) / 96
		}
		state.configureClicks()
		// Restoring the initial position can cross monitors before the
		// renderer is ready. Keep that monitor's scale for the first frame and
		// take the suggested bounds: placement sized the window at the old
		// monitor's scale. Nothing is painted or resized yet.
		if !state.ready {
			if !state.suppressDPIReposition {
				bounds := (*rect)(pointer(second))
				setWindowPosition.Call(window, 0, uintptr(bounds.Left), uintptr(bounds.Top), uintptr(bounds.Right-bounds.Left), uintptr(bounds.Bottom-bounds.Top), 0x14)
			}
			return 0
		}
	}
	if !state.ready {
		result, _, _ = defaultWindowProc.Call(window, kind, first, second)
		return
	}
	if state.handleBackdropMessage(kind) {
		return 1
	}
	switch kind {
	case wmFontChange:
		// A font was installed or removed: no shaped line is known to be right.
		if engine, err := theTextEngine(); err == nil {
			engine.forget()
		}
		state.renderer.invalidateText()
		invalidateRect.Call(window, 0, 0)
	case wmSettingChange:
		// The user changed some system setting, perhaps the light or dark mode
		// ("ImmersiveColorSet"). The observer reads the mode and ignores the rest.
		state.wheel = readWheelSettings()
		state.settingsChanged()
		platform.NotifyAppearanceChanged()
		if first == 0 || first == spiSetFontSmoothing || first == spiSetFontSmoothingContrast || first == spiSetFontSmoothingType || first == spiSetFontSmoothingOrientation {
			state.renderer.invalidateText()
			invalidateRect.Call(window, 0, 0)
		}
	case wmActivate:
		if uint16(first) == waInactive {
			state.panelDeactivated()
			if state.config.OnDeactivate != nil {
				frame, err := state.config.OnDeactivate()
				state.frame(frame, err)
			}
		} else if state.config.OnActivate != nil {
			state.config.OnActivate()
		}
	case wmSetFocus:
		state.focused = true
		state.syncMenuKeyboard()
		state.syncShortcutHook()
		state.setCaretVisible(true)
		if err := state.restartCaretTimer(); err != nil {
			state.fail(err)
		}
		return 0
	case wmCaptureChanged:
		state.textDragging = false
		return 0
	case wmSetCursor:
		// Every native frame owns its non-client cursor, including resize
		// edges on standard titled windows. Only override the client area.
		if uintptr(uint16(second)) != htClient {
			break
		}
		if cursor := state.cursor.Load(); cursor != 0 {
			setCursorNative.Call(cursor)
			return 1
		}
	case wmIMEStart:
		if state.textEnabled {
			state.imeEpoch++
			state.imeComposing = true
			state.positionCompositionWindow()
			return 0
		}
	case wmIMEComposition:
		if state.textEnabled {
			state.positionCompositionWindow()
			state.handleComposition(second)
			return 0
		}
	case wmIMERequest:
		if result, handled := state.handleIMERequest(first, second); handled {
			return result
		}
	case wmIMEEnd:
		if state.textEnabled {
			state.imeEpoch++
		}
		if state.textEnabled && state.imeComposing {
			state.endIMEComposition()
			return 0
		}
	case wmDeadChar:
		state.deadKey = true
	case wmChar:
		if state.wantsKeyReleases() && state.character(first, second) {
			return 0
		}
		if state.textEnabled && !state.imeComposing {
			state.handleUTF16Character(uint16(first))
			return 0
		}
	case wmPaint:
		if !state.sizingMove && !state.sizing && state.resizePending && !state.iconic() {
			state.serviceResize()
			return 0
		}
		if state.sizingMove || state.sizing {
			var paint paintStruct
			beginPaint.Call(window, uintptr(unsafe.Pointer(&paint)))
			if paint.Bounds.Right > paint.Bounds.Left && paint.Bounds.Bottom > paint.Bounds.Top {
				state.paintPending = true
			}
			endPaint.Call(window, uintptr(unsafe.Pointer(&paint)))
			return 0
		}
		state.sizing = true
		defer func() {
			state.sizing = false
			state.invalidatePendingFrame()
		}()
		if state.redrawRequested {
			state.redrawRequested = false
			state.redraws.begin()
			if state.config.OnRedraw != nil {
				frame, redrawErr := state.config.OnRedraw()
				if err := state.frameWithText(frame, redrawErr, false); err != nil || state.window == 0 {
					return 0
				}
			}
		}
		var paint paintStruct
		beginPaint.Call(window, uintptr(unsafe.Pointer(&paint)))
		// An empty update region has nothing left to draw. Presenting again would
		// block on the next vblank for no change.
		if (paint.Bounds.Right <= paint.Bounds.Left || paint.Bounds.Bottom <= paint.Bounds.Top) && !state.paintPending {
			endPaint.Call(window, uintptr(unsafe.Pointer(&paint)))
			state.framePresented()
			return 0
		}
		// Nobody can see a minimized window, and its client area no longer matches what it
		// showed: a custom frame reports the small minimized window (160x28) instead of an
		// empty rectangle. Presenting at that size would resize the swap chain to the corner
		// of the old frame, and the taskbar's preview of the window would show it stretched.
		// The last visible frame stays until the restore's WM_SIZE paints the window again.
		if state.iconic() {
			endPaint.Call(window, uintptr(unsafe.Pointer(&paint)))
			state.framePresented()
			return 0
		}
		var bounds rect
		getClientRect.Call(window, uintptr(unsafe.Pointer(&bounds)))
		err := state.present(int(bounds.Right), int(bounds.Bottom))
		if err == nil {
			state.scheduleTrim()
		}
		endPaint.Call(window, uintptr(unsafe.Pointer(&paint)))
		if err != nil {
			state.fail(err)
		}
		return 0
	case wmMove:
		state.moveWatermark()
		state.refreshResizeTimer()
		state.reportFrame()
		if state.web != nil {
			state.web.moved()
		}
		return 0
	case wmWindowPosChanged:
		// The position flags report visibility even when ShowWindow maximizes
		// a hidden window without sending WM_SHOWWINDOW. DefWindowProc below
		// still delivers WM_MOVE and WM_SIZE, which handle the size and minimize.
		flags := (*windowPosition)(pointer(second)).Flags
		if flags&(swpShow|swpHide) != 0 {
			state.hiddenByShow = flags&swpHide != 0
			if err := state.syncWatermark(); err != nil {
				platform.ReportFault("window watermark", err)
			}
			state.reportVisibility()
		}
	case wmSize:
		if first == 1 { // SIZE_MINIMIZED
			if !state.minimized {
				state.minimized = true
				if state.watermark != nil {
					state.watermark.suspend()
				}
				if state.ready && state.config.OnMinimize != nil {
					state.config.OnMinimize(true)
				}
				state.reportVisibility()
			}
			return 0
		}
		if state.minimized {
			state.minimized = false
			if state.ready && state.config.OnMinimize != nil {
				state.config.OnMinimize(false)
			}
			state.reportVisibility()
		}
		zoomed := first == 2 // SIZE_MAXIMIZED
		if state.maximized != zoomed && first != 1 {
			state.maximized = zoomed
			if state.ready && state.config.OnMaximize != nil {
				state.config.OnMaximize(zoomed)
			}
		}
		if state.sizingMove || state.sizing {
			state.resizePending = true
			// Raise the timer resolution on the first sizing message of the drag,
			// not when it starts: moving a window sends WM_ENTERSIZEMOVE too, and
			// a move has no frames to pace.
			if state.sizingMove && !state.timerPeriodSet {
				timeBeginPeriod.Call(1)
				state.timerPeriodSet = true
			}
			// A drag lays out on the size that ends a refresh period, at once:
			// Windows makes WM_TIMER only when no input is waiting, so a pointer
			// that moves on every report held the timer to about half the sizes
			// Windows sends. The sizes within a period wait for the next, and the
			// timer lays out the last one when the pointer stops.
			if state.sizingMove && !state.sizing && resizeClock().Sub(state.resizeServed) >= state.resizeFrame() {
				state.serviceResize()
			}
			return 0
		}
		state.presentClientSize(int(uint16(second)), int(uint16(second>>16)))
		return 0
	case wmEnterSizeMove:
		state.sizingMove = true
		state.resizeServed = time.Time{} // the first size of a drag is laid out at once
		state.refreshResizeTimer()
		return 0
	case wmExitSizeMove:
		if state.timerPeriodSet {
			timeEndPeriod.Call(1)
			state.timerPeriodSet = false
		}
		killTimer.Call(window, resizeTimerID)
		state.sizingMove = false
		state.resizeTimerInterval = 0
		state.serviceResize()
		state.reportFrame()
		return 0
	case wmDPIChanged:
		state.accessibility.setScale(state.scale)
		bounds := (*rect)(pointer(second))
		resizes := state.resizeEvents
		if state.fullscreen.Load() {
			state.fitFullscreenMonitor()
		} else if !state.suppressDPIReposition {
			setWindowPosition.Call(window, 0, uintptr(bounds.Left), uintptr(bounds.Top), uintptr(bounds.Right-bounds.Left), uintptr(bounds.Bottom-bounds.Top), 0x14)
		}
		if state.sizingMove || state.sizing {
			state.resizePending = true
			return 0
		}
		state.reportFrame()
		if state.resizeEvents == resizes && state.config.OnResize != nil && state.ready {
			// The window kept its pixel size, so no WM_SIZE told the application the scale
			// changed: icons and strokes are rounded for it, and must be painted again.
			var client rect
			getClientRect.Call(window, uintptr(unsafe.Pointer(&client)))
			state.resizeEvents++
			frame, err := state.config.OnResize(state.logicalSize(int(client.Right), int(client.Bottom)))
			state.frame(frame, err)
		}
		if err := state.syncWatermark(); err != nil {
			platform.ReportFault("window watermark", err)
		}
		invalidateRect.Call(window, 0, 0)
		return 0
	case wmLeftDown, wmLeftUp, wmRightDown, wmRightUp, wmMiddleDown, wmMiddleUp, wmXButtonDown, wmXButtonUp, wmMouseMove:
		x16, y16 := int32(int16(second)), int32(int16(second>>16))
		switch kind {
		case wmLeftDown:
			if state.beginsCaptionPress(x16, y16) {
				state.captionPress.begin(x16, y16)
			}
		case wmLeftUp:
			state.captionPress.end()
		case wmMouseMove:
			if state.captionPress.dragged(x16, y16, first&mkLButton != 0) {
				state.dragCaption(x16, y16)
				return 0
			}
		}
		if kind == wmLeftDown || kind == wmRightDown || kind == wmMiddleDown || kind == wmXButtonDown {
			if state.config.WindowMode != platform.WindowNotification {
				setFocus.Call(window)
			}
			setCapture.Call(window)
		}
		if !state.tracking {
			track := trackMouse{Size: uint32(unsafe.Sizeof(trackMouse{})), Flags: 2, Window: window}
			trackMouseEvent.Call(uintptr(unsafe.Pointer(&track)))
			state.tracking = true
		}
		eventKind := platform.PointerMove
		button := gfx.PointerButtonNone
		switch kind {
		case wmLeftDown, wmLeftUp:
			button = gfx.PointerButtonPrimary
		case wmRightDown, wmRightUp:
			button = gfx.PointerButtonSecondary
		case wmMiddleDown, wmMiddleUp:
			button = gfx.PointerButtonMiddle
		case wmXButtonDown, wmXButtonUp:
			var known bool
			if button, known = sideButton(first); !known {
				return 1
			}
		}
		if kind == wmLeftDown || kind == wmRightDown || kind == wmMiddleDown || kind == wmXButtonDown {
			eventKind = platform.PointerDown
		} else if kind == wmLeftUp || kind == wmRightUp || kind == wmMiddleUp || kind == wmXButtonUp {
			eventKind = platform.PointerUp
		}
		x, y := float32(int16(second))/state.scale, float32(int16(second>>16))/state.scale
		count := 0
		if eventKind == platform.PointerDown {
			count = state.clicks.Press(time.Since(state.started), uint8(button), x, y)
		} else if eventKind == platform.PointerUp {
			count = state.clicks.Current()
		}
		screen := point{X: int32(int16(second)), Y: int32(int16(second >> 16))}
		clientToScreen.Call(window, uintptr(unsafe.Pointer(&screen)))
		pointerEvent := platform.PointerEvent{
			Kind: eventKind, Button: button, Modifiers: modifiers(), X: x, Y: y,
			ScreenX: float32(screen.X) / state.scale, ScreenY: float32(screen.Y) / state.scale, ClickCount: count,
		}
		if state.config.OnPointer != nil {
			state.pointerEvents++
			frame, err := state.config.OnPointer(pointerEvent)
			state.frame(frame, err)
		}
		if textEvent, handled, err := state.textPointerEvent(pointerEvent); err != nil {
			state.fail(err)
		} else if handled {
			state.handleTextEvent(textEvent)
		}
		if kind == wmRightUp && state.config.TakeTextMenu != nil {
			state.showTextMenu(window, screen)
		}
		if (kind == wmLeftUp || kind == wmRightUp || kind == wmMiddleUp || kind == wmXButtonUp) && first&mkAnyButton == 0 {
			// The capture is held until the last button is up, so a drag that
			// started with one button keeps going when another is released.
			releaseCapture.Call()
		}
		if kind == wmXButtonDown || kind == wmXButtonUp {
			return 1 // the side-button messages ask for TRUE, unlike the others
		}
		return 0
	case wmPointerDown, wmPointerUpdate, wmPointerUp, wmPointerCaptureChanged:
		if state.touchPointer(kind, first) {
			return 0
		}
	case wmMouseLeave, wmKillFocus:
		state.tracking = false
		if kind == wmMouseLeave && state.web != nil && state.web.pointerOverCover() {
			return 0 // the pointer went onto a window that hands it back, not out of this one
		}
		state.captionPress.end()
		if kind == wmKillFocus {
			// Windows does not promise WM_IME_ENDCOMPOSITION once another
			// window takes the keyboard, and the phase emission and WM_CHAR
			// gate depend on the composition flags: settle it here as that
			// message would, so a later native end is a no-op.
			if state.textEnabled && state.imeComposing {
				state.imeEpoch++
				state.endIMEComposition()
			}
			state.focused = false
			state.releaseMenuKeyboard()
			state.syncShortcutHook()
			state.textDragging = false
			state.stopCaretTimer()
			state.focusLost()
		}
		if state.config.OnPointer != nil {
			frame, err := state.config.OnPointer(platform.PointerEvent{Kind: platform.PointerExit})
			state.frame(frame, err)
		}
		return 0
	case wmKeyUp, wmSysKeyUp:
		if state.wantsKeyReleases() && state.keyUp(first, second, modifiers()) {
			return 0
		}
		state.modifierTap(first, second, true, modifiers())
	case wmCopy:
		if state.textEnabled && !state.imeComposing && !state.textInput.Terminal {
			if state.textKey('C', 0, input.ModifierControl) {
				return 0
			}
		}
		if state.config.OnShortcut != nil && !state.imeComposing {
			frame, handled, err := state.config.OnShortcut(platform.KeyEvent{Modifiers: input.ModifierControl, Text: "c"})
			state.frame(frame, err)
			if handled || err != nil {
				return 0
			}
		}
	case wmKeyDown, wmSysKeyDown:
		offered := state.shortcutOffered
		state.shortcutOffered = false
		if state.textEnabled && state.imeComposing {
			break // IME candidate keys must not submit or dismiss the surrounding form.
		}
		modifiers := modifiers()
		if state.altF4ClosesWindow(first, modifiers) {
			break // let DefWindowProc close the window
		}
		if !offered && !state.imeComposing && state.offerShortcut(first, second, modifiers) {
			return 0
		}
		wanted := state.wantsKeyReleases()
		if !wanted {
			state.modifierTap(first, second, false, modifiers)
		}
		if wanted && !state.imeComposing {
			if state.keyDown(first, second, modifiers) {
				return 0
			}
		}
		if state.textEnabled && !state.imeComposing && !wanted && state.textKey(first, second, modifiers) {
			return 0
		}
		key := normalizedKey(first)
		// A plain space with the text system focused is the character WM_CHAR
		// inserts; sending VK_SPACE as well would type it twice. Space stays a
		// key for a control that takes no text, so it still activates one.
		if state.config.OnKey != nil && key != input.KeyUnknown && !(spaceIsText(first, modifiers) && state.textEnabled) {
			state.keyEvents++
			frame, err := state.config.OnKey(platform.KeyEvent{Key: key, Modifiers: modifiers, Repeat: second&(1<<30) != 0})
			state.frame(frame, err)
			return 0
		}
	case wmWheel, wmHorizontalWheel:
		if state.config.OnScroll != nil {
			frame, err := state.config.OnScroll(state.wheelEvent(kind == wmHorizontalWheel, first, second))
			state.frame(frame, err)
		}
		return 0
	case wmDropFiles:
		state.handleDropFiles(first)
		return 0
	case wmNCMouseMove, wmNCLButtonDown, wmNCLButtonUp, wmNCLButtonDblClk, wmNCMouseLeave:
		// Over the maximize button the system sends the mouse as non-client, so that it
		// can show its snap layouts there; the application still hears it.
		if state.customFrame() && state.maximizeButtonMessage(kind, first, second) {
			return 0
		}
	case wmTimer:
		if first == resizeTimerID {
			if state.sizingMove {
				state.serviceResize()
			}
			return 0
		}
		if first == trimTimerID {
			state.handleTrimTimer()
			return 0
		}
		state.handleCaretTimer(first)
		return 0
	case wmNCHitTest:
		if state.config.WindowMode == platform.WindowPreview {
			return htTransparent
		}
		if state.fullscreen.Load() {
			return htClient
		}
		if state.config.WindowMode == platform.WindowNotification {
			point := point{X: int32(int16(second)), Y: int32(int16(second >> 16))}
			screenToClient.Call(window, uintptr(unsafe.Pointer(&point)))
			if state.pressAt(float32(point.X)/state.scale, float32(point.Y)/state.scale) == platform.PressMove {
				return htCaption
			}
			return htClient
		}
		if state.customFrame() {
			if code := state.hitTest(int32(int16(second)), int32(int16(second>>16))); code != 0 {
				return code
			}
		}
		result, _, _ = defaultWindowProc.Call(window, kind, first, second)
		return result
	}
	result, _, _ = defaultWindowProc.Call(window, kind, first, second)
	return result
}

const resizeTimerID = 3

// Refresh on monitor moves and mode changes without postponing ticks on every move.
func (state *windowState) refreshResizeTimer() {
	if !state.sizingMove {
		return
	}
	state.paceResize(state.resizeInterval(), func(interval uintptr) error {
		if timer, _, err := setTimer.Call(state.window, resizeTimerID, interval, 0); timer == 0 {
			return fmt.Errorf("windows: start resize timer: %w", err)
		}
		return nil
	})
}

// paceResize keeps a drag paced at interval. If the timer cannot start, the drag
// falls back to synchronous presents: WM_SIZE and WM_PAINT present each size
// change themselves, as they do outside a drag. The window stays open, and the
// next drag arms the timer again.
func (state *windowState) paceResize(interval uintptr, arm func(uintptr) error) {
	if err := state.rearmResizeTimer(interval, arm); err == nil {
		return
	}
	if state.timerPeriodSet {
		timeEndPeriod.Call(1)
		state.timerPeriodSet = false
	}
	killTimer.Call(state.window, resizeTimerID)
	state.sizingMove = false
	state.resizeTimerInterval = 0
	state.invalidatePendingFrame()
}

func (state *windowState) rearmResizeTimer(interval uintptr, arm func(uintptr) error) error {
	interval = max(10, interval)
	if !state.sizingMove || state.resizeTimerInterval == interval {
		return nil
	}
	if err := arm(interval); err != nil {
		return err
	}
	state.resizeTimerInterval = interval
	return nil
}

var enumDisplaySettings = user.NewProc("EnumDisplaySettingsW")

// displayMode is DEVMODEW, including the 16-byte printer/display union.
type displayMode struct {
	DeviceName                                                        [32]uint16
	SpecVersion, DriverVersion, Size, DriverExtra                     uint16
	Fields                                                            uint32
	Display                                                           [4]uint32
	Color, Duplex, YResolution, TTOption, Collate                     int16
	FormName                                                          [32]uint16
	LogPixels                                                         uint16
	BitsPerPixel, Width, Height, Flags, Frequency                     uint32
	ICMMethod, ICMIntent, MediaType, DitherType, Reserved1, Reserved2 uint32
	PanningWidth, PanningHeight                                       uint32
}

// resizeInterval is the drag timer interval for the monitor this window is on.
// The display mode is queried only when the window moves to another monitor, or
// after WM_DISPLAYCHANGE clears resizeMonitorInterval.
func (state *windowState) resizeInterval() uintptr {
	monitor, _, _ := monitorFromWindow.Call(state.window, 2)
	if monitor != state.resizeMonitor || state.resizeMonitorInterval == 0 {
		hertz := monitorRefresh(monitor)
		state.resizeMonitor = monitor
		state.resizeMonitorInterval = resizeTimerPeriod(hertz)
		state.resizeMonitorFrame = time.Second / time.Duration(hertz)
	}
	return state.resizeMonitorInterval
}

// resizeFrame is the refresh period of the monitor the window is on: the
// shortest time a drag waits between two layouts.
func (state *windowState) resizeFrame() time.Duration {
	state.resizeInterval()
	return state.resizeMonitorFrame
}

// resizeClock is time.Now, and a test's own clock.
var resizeClock = time.Now

// resizeTimerPeriod is the drag timer interval in milliseconds for a refresh
// rate: its period rounded up, and no less than SetTimer's 10 ms minimum.
func resizeTimerPeriod(hertz uint32) uintptr {
	return uintptr(max(10, (1000+hertz-1)/hertz))
}

// monitorRefresh is the refresh rate of monitor's current mode, not the primary
// display's. Unavailable display information falls back to 60 Hz.
func monitorRefresh(monitor uintptr) uint32 {
	var info struct {
		monitorInfo
		Device [32]uint16
	}
	info.Size = uint32(unsafe.Sizeof(info))
	mode := displayMode{Size: uint16(unsafe.Sizeof(displayMode{}))}
	frequency := uint32(60)
	if ok, _, _ := getMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info))); ok != 0 {
		if ok, _, _ := enumDisplaySettings.Call(uintptr(unsafe.Pointer(&info.Device[0])), uintptr(^uint32(0)), uintptr(unsafe.Pointer(&mode))); ok != 0 && mode.Frequency > 1 {
			frequency = mode.Frequency
		}
	}
	return frequency
}

func (state *windowState) invalidatePendingFrame() {
	if state.window != 0 && !state.sizingMove && (state.redrawRequested || state.paintPending || state.resizePending) && !state.iconic() {
		invalidateRect.Call(state.window, 0, 0)
	}
}

// serviceResize consumes one batch. Clear requests before callbacks so updates
// delivered reentrantly survive for the next tick (or paint after modal exit).
func (state *windowState) serviceResize() {
	if state.sizing || !state.ready || state.window == 0 || state.iconic() {
		return
	}
	var bounds rect
	if ok, _, _ := getClientRect.Call(state.window, uintptr(unsafe.Pointer(&bounds))); ok == 0 || bounds.Right <= 0 || bounds.Bottom <= 0 {
		return
	}
	width, height := int(bounds.Right), int(bounds.Bottom)
	layout := state.resizePending || state.renderer.width != width || state.renderer.height != height
	if !layout && !state.redrawRequested && !state.paintPending {
		return
	}
	state.sizing = true
	defer func() {
		state.sizing = false
		state.invalidatePendingFrame()
	}()
	state.resizeServed = resizeClock()
	redraw := state.redrawRequested
	state.redrawRequested, state.resizePending = false, false
	state.paintPending = true
	if redraw {
		state.redraws.begin()
		if state.config.OnRedraw != nil {
			frame, err := state.config.OnRedraw()
			if state.frameWithText(frame, err, false) != nil || state.window == 0 {
				return
			}
		}
	}
	if layout && !state.layoutClientSize(width, height) {
		return
	}
	if state.window == 0 || !state.ready {
		return
	}
	// Validate before Present/FramePresented: callbacks may invalidate another frame.
	validateRect.Call(state.window, 0)
	if err := state.presentImmediate(width, height); err != nil {
		state.fail(err)
	} else {
		state.scheduleTrim()
	}
}

// presentClientSize handles synchronous, non-modal size changes.
func (state *windowState) presentClientSize(width, height int) {
	if state.sizing {
		return
	}
	state.sizing = true
	defer func() {
		state.sizing = false
		state.invalidatePendingFrame()
	}()
	state.resizePending = false
	state.paintPending = true
	if !state.layoutClientSize(width, height) {
		return
	}
	if state.ready && state.window != 0 {
		validateRect.Call(state.window, 0)
		if err := state.presentImmediate(width, height); err != nil {
			state.fail(err)
		} else {
			state.scheduleTrim()
		}
	}
}

func (state *windowState) layoutClientSize(width, height int) bool {
	defer func() {
		if err := state.syncWatermark(); err != nil {
			platform.ReportFault("window watermark", err)
		}
	}()
	if state.config.OnResize != nil {
		state.resizeEvents++
		frame, err := state.config.OnResize(state.logicalSize(width, height))
		if err := state.frameWithText(frame, err, false); err != nil || state.window == 0 {
			return false
		}
	}
	state.reportFrame()
	if state.web != nil {
		state.web.layoutAll(true)
	}
	return state.window != 0
}

// logicalSize is a client size of width by height device pixels in logical pixels, with
// the display scale it was divided by.
func (state *windowState) logicalSize(width, height int) platform.Size {
	return platform.Size{Width: float32(width) / state.scale, Height: float32(height) / state.scale, Scale: state.scale}
}

// scaleOverride reads VIVA_SCALE, a display scale for Viva alone, as on Linux: it lets a
// window be drawn and tested at 125% or 150% on a display that is at 100%. It is never below
// 1 or above 8 and snaps to quarters, like the scales Windows offers.
func scaleOverride(value string) (float32, bool) {
	scale, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil || math.IsNaN(scale) || scale <= 0 {
		return 0, false
	}
	return float32(math.Round(min(max(scale, 1), 8)*4) / 4), true
}

func (state *windowState) frame(frame platform.Frame, err error) {
	_ = state.frameWithText(frame, err, false)
}

// frameWithText applies a frame and reports an error that stopped it, as well as
// handling it through fail. A caller that presents synchronously (WM_SIZE does)
// must not present a frame that was never applied.
func (state *windowState) frameWithText(frame platform.Frame, err error, nativeVisualChanged bool) error {
	return state.frameWithTextAndCancel(frame, err, nativeVisualChanged, state.cancelNativeComposition)
}

func (state *windowState) frameWithTextAndCancel(frame platform.Frame, err error, nativeVisualChanged bool, cancelNative func()) error {
	if err == nil && state.window == 0 {
		return nil
	}
	if err == nil {
		state.syncMenuKeyboard()
	}
	views := frame.NativeViews
	transparencyChanged := false
	if err == nil {
		transparencyChanged = state.applyTransparency()
		state.applyBackdrop()
		borderChanged := state.applyBorderColor()
		var dirty bool
		frame, dirty, err = state.prepareFrameWithCancel(frame, nativeVisualChanged, cancelNative)
		if err == errSupersededTextFrame {
			if state.window != 0 && !state.paintPending && !state.sizing && !state.resizePending {
				state.framePresented()
			}
			return nil
		}
		defer func() {
			if state.web != nil && state.ready {
				state.web.frame(views)
			}
		}()
		if err == nil {
			err = state.applyFrame(frame)
		}
		if err == nil {
			if dirty || transparencyChanged || borderChanged {
				state.paintPending = true
				invalidateRect.Call(state.window, 0, 0)
			} else if !state.paintPending && !state.sizing && !state.resizePending {
				state.framePresented()
			}
		}
	}
	if err != nil {
		state.fail(err)
		return err
	}
	if frame.Accessibility != nil {
		if err := state.accessibility.update(frame.Accessibility); err != nil {
			state.fail(err)
			return err
		}
	}
	return nil
}

// destroyed releases what the window held when the system destroys it. The
// window count goes down however a step fails: a count left standing keeps the
// message loop running with no window to show, and the single-instance claim held
// by a process nobody can see.
func (state *windowState) destroyed(window uintptr) {
	request := &state.pendingWatermark
	request.mu.Lock()
	request.handle, request.pending = 0, false
	request.mu.Unlock()
	if state.watermark != nil {
		state.watermark.close()
		state.watermark = nil
	}
	// Native teardown can reenter the dispatcher; retire text callbacks first.
	state.ready = false
	if request := state.decoration.close(); request != nil {
		defer request.done(fmt.Errorf("windows: window closed before its decoration change completed"))
	}
	killTimer.Call(window, resizeTimerID)
	if state.timerPeriodSet {
		timeEndPeriod.Call(1)
		state.timerPeriodSet = false
	}
	state.sizingMove = false
	state.resizeTimerInterval = 0
	state.closeText()
	forgetClipboardListener(window)
	released := false
	release := func() {
		if released {
			return
		}
		released = true
		windowStates.Delete(window)
		state.window = 0
		state.application.windows--
	}
	defer func() {
		release()
		active.CompareAndSwap(state, nil)
		if state.application != nil && state.application.inGetMessage && state.application.windows == 0 {
			postQuitMessage.Call(0)
		}
	}()
	state.stopCaretTimer()
	state.closeBackdropPower()
	state.closeDrop()
	if state.web != nil {
		state.web.closeAll()
	}
	state.accessibility.close()
	state.renderer.close()
	if state.config.Waker != nil && state.config.OnRedraw != nil {
		state.config.Waker.Unbind()
	}
	state.destroyIcons()
	state.clearTaskbarProperties()
	removeNotificationIcon(window)
	release()
	if state.application.firstErr == nil && state.err != nil {
		state.application.firstErr = state.err
	}
	if state.config.OnClosed != nil {
		state.config.OnClosed()
	}
}

func (state *windowState) fail(err error) {
	if state.err == nil {
		state.err = err
	}
	if state.window != 0 {
		postMessage.Call(state.window, wmAllowClose, 0, 0)
	}
}
func normalizedKey(key uintptr) input.Key {
	switch key {
	case 9:
		return input.KeyTab
	case 13:
		return input.KeyEnter
	case 32:
		return input.KeySpace
	case 27:
		return input.KeyEscape
	case 37:
		return input.KeyLeft
	case 39:
		return input.KeyRight
	case 38:
		return input.KeyUp
	case 40:
		return input.KeyDown
	case 36:
		return input.KeyHome
	case 35:
		return input.KeyEnd
	case 8:
		return input.KeyBackspace
	case 46:
		return input.KeyDelete
	case 33:
		return input.KeyPageUp
	case 34:
		return input.KeyPageDown
	case 45:
		return input.KeyInsert
	case 0x14: // VK_CAPITAL
		return input.KeyCapsLock
	}
	if key >= 0x70 && key <= 0x7b {
		return input.KeyF1 + input.Key(key-0x70)
	}
	return input.KeyUnknown
}

func shortcutText(key uintptr) string {
	const digits = "0123456789"
	const letters = "abcdefghijklmnopqrstuvwxyz"
	switch {
	case key >= '0' && key <= '9':
		index := int(key - '0')
		return digits[index : index+1]
	case key >= 'A' && key <= 'Z':
		index := int(key - 'A')
		return letters[index : index+1]
	default:
		return ""
	}
}
func modifiers() input.Modifiers {
	var result input.Modifiers
	for index, key := range [...]uintptr{16, 17, 18, 91} {
		if keyIsDown(key) {
			result |= input.Modifiers(1 << index)
		}
	}
	if keyIsDown(0x5c) { // the right Windows key is a second Meta
		result |= input.ModifierMeta
	}
	return result
}
func (state *windowState) testEvents() {
	if value := os.Getenv("VIVA_TEST_CLICK_POINT"); value != "" {
		parts := strings.Split(value, ",")
		if len(parts) == 2 {
			horizontal, horizontalErr := strconv.Atoi(parts[0])
			vertical, verticalErr := strconv.Atoi(parts[1])
			if horizontalErr == nil && verticalErr == nil {
				position := uintptr(uint16(float32(horizontal)*state.scale)) | uintptr(uint16(float32(vertical)*state.scale))<<16
				windowProc(state.window, wmLeftDown, 1, position)
				updateWindow.Call(state.window)
				windowProc(state.window, wmLeftUp, 0, position)
				updateWindow.Call(state.window)
			}
		}
	}
	if os.Getenv("VIVA_TEST_KEY") != "" {
		windowProc(state.window, wmKeyDown, 9, 0)
		updateWindow.Call(state.window)
	}
	if os.Getenv("VIVA_TEST_AUTOCLOSE") != "" {
		postMessage.Call(state.window, wmAllowClose, 0, 0)
	}
}

// sideButton is the button a WM_XBUTTON message is for. The high word of wParam
// says which: XBUTTON1 is the Back button of a mouse, XBUTTON2 Forward.
func sideButton(wParam uintptr) (gfx.PointerButton, bool) {
	switch uint16(wParam >> 16) {
	case 1:
		return gfx.PointerButtonBack, true
	case 2:
		return gfx.PointerButtonForward, true
	}
	return gfx.PointerButtonNone, false
}

// configureClicks sets the double-click time and distance from the system
// settings. The distance is a rectangle in device pixels centered on the first
// press, so a press may land half of it away on each axis.
func (state *windowState) configureClicks() {
	state.clicks.Interval = 500 * time.Millisecond
	state.clicks.Distance = 2
	if getDoubleClickTime.Find() == nil {
		if milliseconds, _, _ := getDoubleClickTime.Call(); milliseconds > 0 {
			state.clicks.Interval = time.Duration(milliseconds) * time.Millisecond
		}
	}
	if getSystemMetrics.Find() == nil {
		const smCxDoubleClick = 36
		if width, _, _ := getSystemMetrics.Call(smCxDoubleClick); width > 0 && state.scale > 0 {
			state.clicks.Distance = float32(width) / 2 / state.scale
		}
	}
}

// iconic reports whether the window manager has the window minimized. WM_SIZE
// normally sets state.minimized first, but a paint caused by the resize can arrive
// before that message; the window itself is already iconic by then.
func (state *windowState) iconic() bool {
	if state.minimized {
		return true
	}
	minimized, _, _ := isIconic.Call(state.window)
	return minimized != 0
}

// reportVisibility tells OnVisibility when the window stopped or started being something the
// user can see: hidden with ShowWindow, or minimized. A covered window or one on another virtual
// desktop is not reported; Windows has no message for either that this window receives.
func (state *windowState) reportVisibility() {
	if state.config.OnVisibility == nil || !state.ready {
		return
	}
	visible := !state.hiddenByShow && !state.minimized
	if state.shownKnown && state.shownVisible == visible {
		return
	}
	state.shownKnown, state.shownVisible = true, visible
	state.config.OnVisibility(visible)
	if !visible {
		state.renderer.trim()
	}
}
