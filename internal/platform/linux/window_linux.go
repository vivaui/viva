package linux

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/vivaui/viva/internal/platform/windowframe"
	"github.com/vivaui/viva/internal/render"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/diag"
	"github.com/vivaui/viva/internal/input"
	"github.com/vivaui/viva/internal/platform"
)

type window struct {
	preview           bool
	fullscreen        atomic.Bool
	topmost           atomic.Bool
	topmostConfigured atomic.Bool
	fullscreenHandler func(bool)
	// spanning says the window was asked to be fullscreen across every monitor
	// and has not been asked for one since; spanReturn is the monitor it was on
	// before, the one a return to a single monitor names. The event loop owns
	// both (fullscreen_linux.go).
	spanning                  bool
	spanReturn                int
	minimumSize               *minimumSizeCache
	mu                        sync.Mutex
	decorationRequest         *x11DecorationRequest // guarded by mu
	api                       *xcbAPI
	connection                uintptr
	screen                    *xcbScreen
	id, wmProtocols, wmDelete uint32
	redrawAtom                uint32
	caretAtom                 uint32
	closeAtom                 uint32
	commandAtom               uint32
	userTimeAtom              uint32
	// titleMu guards pendingTitle, the title SetTitle asked for that the event loop
	// has not written to the window yet.
	titleMu        sync.Mutex
	pendingTitle   string
	iconMu         sync.Mutex
	pendingIcon    platform.WindowIcon
	moveResizeAtom uint32
	cursor         uint32
	// themed is the cursor theme's loader through libxcb-cursor, tried once.
	themed       *themedCursors
	cursorsTried bool
	// xcursor is the pointer theme's picture loader through libXcursor, used
	// when libxcb-cursor is absent; tried once, like themed.
	xcursor      *xcursorLibrary
	xcursorTried bool
	// render is what application cursor pictures need, tried once; renderErr says why it is nil.
	render              *xcbRender
	renderTried         bool
	renderErr           error
	clipboard           string
	clipboardHTML       string
	clipboardFiles      []string
	clipboardImage      []byte
	clipboardAtom       uint32
	htmlAtom            uint32
	utf8Atom            uint32
	textAtom            uint32
	targetsAtom         uint32
	uriListAtom         uint32
	gnomeFilesAtom      uint32
	pngAtom             uint32
	passwordHintAtom    uint32
	ownsClipboard       bool
	clipboardSecret     bool
	clipboardGeneration uint64
	// clipboardFocusedAt is monotonicNow of the last time this window gained the
	// keyboard. A clipboard read in the moment after that can see no selection
	// owner (system_linux.go).
	clipboardFocusedAt atomic.Int64
	// selections is the PRIMARY selection and the streams of data too large for one
	// property (selection_linux.go).
	selections selectionState
	// width and height are the window's size in device pixels, as X reports it;
	// the application sees them divided by the display scale.
	width, height uint32
	// windowBlur is the application's blur radius callback. blurAtom caches
	// _KDE_NET_WM_BLUR_BEHIND_REGION; blurApplied and the size remember the
	// property last sent, so a compositor sees one update per change.
	windowBlur  func() int
	blurAtom    uint32
	blurApplied bool
	blurWidth   uint32
	blurHeight  uint32
	// depth is the drawable depth the window was created with: the root depth,
	// or 32 for a window whose drawn frame needs alpha. It decides how a CPU
	// renderer sends its pixels.
	depth uint8
	// scaleBits is the display scale as float32 bits (zero is 1): the event loop
	// changes it and Frame reads it from any goroutine.
	scaleBits atomic.Uint32
	// tracker finds the scale and notices when it changes.
	tracker *scaleTracker
	keymap  xcbKeymap
	frame   frameState
	xdnd    xdndAtoms
	// source is the drag out of this window (drag_linux.go). The event-loop
	// thread owns it; lastRootX/Y and lastEventTime are the pointer event that
	// started it, which the source must know while the application handles it.
	source      xdndSource
	application *linuxApplication
	// redrawAsked is set by a thread that wants one OnRedraw. The event loop
	// clears it. A client message cannot carry this: the thread that flushes
	// it can read the reply into libxcb's queue, and poll on the X socket
	// never sees those bytes.
	redrawAsked          atomic.Bool
	lastRootX, lastRootY int16
	lastEventTime        uint32
	dragGeneration       uint64
	// wmStateAtom is WM_STATE, resolved when the application asked for
	// minimize changes; minimized is what it last said.
	wmStateAtom uint32
	minimized   bool
	// minimizeHandler is the application's callback, run on the loop.
	minimizeHandler platform.MinimizeHandler
	// maximizeHandler is the application's callback, run on the loop.
	maximizeHandler platform.MaximizeHandler
	// fullscreenNotified says the fullscreen callback ran since the window
	// state was last read: what tells a redraw that follows it from one the
	// window asks for. The event loop owns it.
	fullscreenNotified bool
	// attentionRequested says the window asked the window manager for the
	// demands-attention state and has not taken the keyboard since.
	attentionRequested atomic.Bool
	// lastFrame is the content rectangle last reported to OnFrameChange.
	lastFrame       gfx.Rect
	configureX      int16
	configureY      int16
	hasConfigurePos bool
	cachedRootX     int32
	cachedRootY     int32
	hasCachedRoot   bool
	backPixel       uint32
	// pingAtom and syncRequestAtom are the WM_PROTOCOLS messages the window
	// manager checks it is alive with and paces a resize with; syncCounter is
	// nil without the XSYNC extension (window_sync_linux.go).
	pingAtom, syncRequestAtom uint32
	syncCounter               *syncCounter
	syncPending               syncRequest
	// margin is the transparent margin around the content of a window whose frame
	// Viva draws, in device pixels: 0 for any other, and for such a window while
	// it is maximized. frameWanted says the window has a drawn frame at all
	// (window_frame.go).
	margin          uint32
	frameWanted     bool
	framelessAlpha  bool // ARGB alpha surface without a drawn CSD margin/shadow/rounded corners
	colormap        uint32
	// shapeRectangles and shapeLibrary set the input region (window_margin_linux.go).
	shapeRectangles func(uintptr, uint8, uint8, uint8, uint32, int16, int16, uint32, unsafe.Pointer) xcbVoidCookie
	shapeLibrary    uintptr
}

var activeWindow atomic.Pointer[window]

// displayScale is the device pixels per logical pixel of this window's display.
func (win *window) displayScale() float32 {
	if bits := win.scaleBits.Load(); bits != 0 {
		return math.Float32frombits(bits)
	}
	return 1
}

func (win *window) storeScale(scale float32) { win.scaleBits.Store(math.Float32bits(scale)) }

// logicalSize is the window's size in logical pixels.
func (win *window) logicalSize() platform.Size {
	scale := win.displayScale()
	return platform.Size{Width: float32(windowframe.ContentSize(win.width, win.margin)) / scale, Height: float32(windowframe.ContentSize(win.height, win.margin)) / scale, Scale: scale}
}

func Run(config platform.Config) error {
	return RunApplication(func(application platform.Application) error {
		_, err := application.OpenWindow(config)
		return err
	})
}

type linuxWindowState struct {
	refresh                 *refreshTracker
	application             *linuxApplication
	config                  platform.Config
	win                     *window
	text                    *linuxTextInput
	renderer                windowRenderer
	router                  eventRouter
	pendingKeyReleaseDetail uint8
	pendingKeyReleaseTime   uint32
	// held is an event read ahead for key autorepeat or drag motion compression;
	// the loop handles it next.
	held         unsafe.Pointer
	heldQueue    []unsafe.Pointer
	drag         xdndDrag
	resizeEvents uint64
	profile      bool
	started      time.Time
	// frameGeometryDirty means a maximization property changed the client-side
	// margin before its matching ConfigureNotify supplied the final dimensions.
	frameGeometryDirty bool
	decorationChange   *x11DecorationChange
	normalDecoration   *x11DecorationHints
	// hidden records the application's request, independently of the asynchronous
	// MapNotify/UnmapNotify events. exposed records that a mapped frame was shown;
	// it must not suppress later server requests to restore lost pixels.
	hidden  bool
	exposed bool
	// visible is the last visibility reported to OnVisibility; a window starts as visible.
	visible bool
	// touch is the window's touch events through the X Input extension; nil where the
	// server or the library lacks it, and the finger then reaches the window as a pointer.
	touch *xinputTouch
}

type linuxApplication struct {
	lastUserTime uint32 // X server timestamp of the last user press in any of our windows
	windows      []*linuxWindowState
	pollFDs      []pollFD
	pollStates   []*linuxWindowState // parallel to pollFDs; nil for the status bus
	firstErr     error
	quit         bool

	// desktopServices are the connections to the session bus: the status icons, the watch on the
	// desktop's settings and the accessibility bridge.
	desktopServices

	// inputMethod is the connection to the input method daemon, shared by the
	// windows that take text; inputMethodTried says it has been looked for.
	inputMethod      inputMethodDaemon
	inputMethodTried bool

	// live is every window that can still be posted to, for requests that come
	// from another goroutine (see post); the loop's own slice is not safe to read
	// from there.
	liveMu sync.Mutex
	live   []*window

	// posts are the functions other goroutines handed to Post; the loop drains
	// them when commandPost arrives. postWake coalesces the messages.
	postMu   sync.Mutex
	posts    []func()
	postWake atomic.Bool

	// loopWake is the pipe the loop polls beside the X socket, so a thread
	// other than the loop can wake it. loopWakeReady is false until the pipe
	// exists and after it is closed; the write end is not a safe fd then.
	loopWake      [2]int
	loopWakeReady atomic.Bool
}

// Commands another goroutine posts to a window's event loop through
// win.commandAtom, in the first word of the client message.
const (
	commandHide uint32 = iota + 1
	commandShow
	commandQuit
	commandStatus
	commandDesktop
	commandEnterFullscreen
	commandExitFullscreen
	commandSetSize
	commandSetTitle
	commandPost
	commandSetIcon
	commandFullscreenAllMonitors
	// commandWake does nothing but make the loop look at its connection again.
	commandWake
	commandSetPosition
	commandMinimize
	commandBeginMoveResize
)

type nativeWindow struct {
	state  *linuxWindowState
	closed atomic.Bool
}

func (window *nativeWindow) Close() {
	if window != nil && !window.closed.Swap(true) {
		window.state.win.postClientMessage(window.state.win.closeAtom, 0)
	}
}

// errnoINTR is the error poll reports when a signal interrupts it.
const errnoINTR = 4

func RunApplication(start platform.ApplicationStart) error {
	// errno belongs to the thread; the loop reads it right after poll fails, and
	// must still be on the thread that failed.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	application := &linuxApplication{}
	application.openLoopWake()
	defer application.closeLoopWake()
	defer stopClipboardWatch()
	defer application.closeStatus()
	defer application.atspiClose()
	defer application.closeDesktop()
	// Whoever starts to watch the appearance, from any goroutine, wakes the loop to open the
	// connection that hears the desktop.
	platform.SetWatchHook(func() {
		application.desktopRetryRequested.Store(true)
		application.post(commandDesktop)
	})
	defer platform.SetWatchHook(nil)
	if err := start(application); err != nil {
		application.closeAll()
		return err
	}
	for len(application.windows) > 0 {
		// Whoever started to watch the desktop's settings during the last events is
		// heard from now on.
		application.syncDesktopWatch()
		fds := application.pollFDs
		states := application.pollStates
		if len(fds) == 0 {
			break
		}
		timeout := application.pollTimeout()
		// A synchronous XCB reply, including the flush that posts a client
		// message from another thread, can move events out of the socket into
		// libxcb's queue. poll cannot see those bytes. Dispatch them before
		// sleeping, without polling an idle application. The loop wake pipe
		// covers the same hole after this check: that flush can still read
		// the reply while this thread is already blocked in poll.
		for _, state := range states {
			if state != nil && state.bufferedEvent() {
				timeout = 0
			}
		}
		if result := application.windows[0].win.api.poll(&fds[0], uintptr(len(fds)), timeout); result < 0 {
			// A signal that reaches the thread while it sleeps ends the wait
			// early without anything being wrong: wait again.
			if errno := *application.windows[0].win.api.errnoLocation(); errno == errnoINTR {
				continue
			}
			application.fail(fmt.Errorf("linux: poll X11 connections failed (errno %d)", *application.windows[0].win.api.errnoLocation()))
			break
		}
		application.trimIdleRenderers()
		if application.inputMethod != nil {
			// A key the input method never answered gives up here, not before.
			application.inputMethod.Expire()
			application.checkInputMethod()
		}
		for index, descriptor := range fds {
			state := states[index]
			if state != nil && !application.contains(state) {
				continue
			}
			if descriptor.REvents == 0 && (state == nil || !state.bufferedEvent()) {
				continue
			}
			if state == nil {
				application.serveDescriptor(int(descriptor.FD))
				continue
			}
			for application.contains(state) {
				event := state.nextEvent()
				if event == nil {
					if code := state.win.api.connectionHasError(state.win.connection); code != 0 {
						application.fail(fmt.Errorf("linux: XCB connection failed with code %d", code))
					}
					break
				}
				closeWindow, err := state.handleEvent(event)
				state.win.api.free(event)
				if err != nil {
					application.fail(err)
					break
				}
				if closeWindow {
					application.closeWindow(state)
					break
				}
			}
		}
		if err := application.dispatchAskedRedraws(); err != nil {
			application.fail(err)
		}
		if application.quit {
			application.closeAll()
		}
	}
	return application.firstErr
}

// poll returns a snapshot. Expiring the input method or handling an earlier
// event can remove a service before we reach its descriptor in that snapshot.
// Only dispatch a ready descriptor to a service that still owns it.
func (application *linuxApplication) serveDescriptor(fd int) {
	switch {
	case application.loopWakeReady.Load() && fd == application.loopWake[0]:
		application.drainLoopWake()
	case application.inputMethod != nil && fd == application.inputMethod.FD():
		application.serveInputMethod()
	case application.desktop != nil && fd == application.desktop.conn.FD():
		application.serveDesktop()
	case application.atspi.fd() >= 0 && fd == application.atspi.fd():
		application.serveAtspi()
	case application.status != nil && fd == application.status.conn.FD():
		application.serveStatus()
	}
}

func (application *linuxApplication) OpenWindow(config platform.Config) (platform.Window, error) {
	if err := validateConfig(config); err != nil {
		return nil, err
	}
	state := &linuxWindowState{application: application, config: config, visible: true, profile: os.Getenv("VIVA_PROFILE_STARTUP") != ""}
	// The launcher entry the progress bar is drawn on is the desktop file of
	// the window's class, so the entry is told which one the program is.
	launcherProgress.noteClass(config.Class)
	if state.profile {
		state.started = time.Now()
	}
	win, err := application.openWindow(config)
	if err != nil {
		return nil, err
	}
	state.win = win
	state.touch = loadXInputTouch(win.api, win.connection, win.id)
	textInput, err := newLinuxTextInput(&config)
	if err != nil {
		win.close()
		return nil, err
	}
	state.text = textInput
	textInput.bindCaretWaker(win.postCaretBlink)
	textInput.bindScale(win.displayScale)
	initialRectangles, initialLabels := textInput.initial()
	renderer, err := newWindowPainter(win, win.displayScale(), config.ClearColor, initialRectangles, initialLabels)
	if err != nil {
		textInput.close()
		win.close()
		return nil, err
	}
	state.renderer = renderer
	if config.SetFrameInterval != nil {
		if _, vulkan := renderer.(*vulkanWindow); vulkan {
			// A FIFO present blocks until the compositor takes the frame, so the
			// display paces the window; the runtime asks for the next frame as
			// soon as the last one is shown.
			config.SetFrameInterval(0)
		} else {
			state.trackRefresh()
		}
	}
	if win.margin > 0 && !renderer.alpha() {
		// The surface cannot composite with alpha, and a transparent margin would
		// show black: the window goes without its drawn frame.
		win.setMargin(0)
		win.frameWanted = false
		if err := renderer.setFrameMargin(0); err != nil {
			renderer.close()
			textInput.close()
			win.close()
			return nil, err
		}
	}
	var ime *linuxIME
	state.router = eventRouter{
		config: config, text: textInput, scale: win.displayScale, modifierKeys: newModifierTracker(),
		clicks: &input.ClickCounter{Interval: 500 * time.Millisecond, Distance: 4},
		present: func(frame platform.Frame) error {
			win.applyWindowBlur()
			if ime != nil {
				defer ime.sync()
			}
			if frame.Accessibility != nil {
				application.atspiFrame(state, frame.Accessibility)
			}
			merged, dirty, err := textInput.prepare(frame)
			if err == nil && dirty {
				var changed bool
				if changed, err = renderer.apply(merged); err == nil && changed {
					err = renderer.present()
				}
			}
			if err == nil && config.FramePresented != nil {
				// The frame is shown, or had nothing to show: a present-paced
				// frame clock may ask for the next one only now, so the event
				// loop stays idle between frames and keeps reading input.
				config.FramePresented()
			}
			return err
		},
	}
	if err := renderer.present(); err != nil {
		renderer.close()
		textInput.close()
		win.close()
		return nil, err
	}
	if config.DynamicTextInput || config.TextInput != nil {
		if ime = application.newIME(win, textInput, state.router); ime != nil {
			state.router.ime = ime
		}
	}
	if config.Waker != nil && config.OnRedraw != nil {
		config.Waker.Bind(win.postRedraw)
	}
	application.windows = append(application.windows, state)
	application.liveMu.Lock()
	application.live = append(application.live, win)
	application.liveMu.Unlock()
	application.rebuildPoll()
	application.wakePosts()
	application.atspiOpened(state)
	application.retryDesktopWatch()
	if !win.preview {
		activeWindow.Store(win)
	}
	if state.profile {
		elapsed := float64(time.Since(state.started).Microseconds()) / 1000
		fmt.Fprintf(os.Stderr, "viva_backend=xcb\nviva_first_frame_ms=%.3f\n", elapsed)
		if diag.Enabled(diag.Debug) {
			diag.Report(diag.Debug, "render", "first-frame", "first frame presented",
				diag.Float("milliseconds", elapsed))
		}
	}
	if os.Getenv("VIVA_TEST_AUTOCLOSE") != "" {
		win.postClientMessage(win.closeAtom, 0)
	}
	return &nativeWindow{state: state}, nil
}

// openLoopWake creates the pipe the event loop polls so another thread can
// wake it. A failure leaves the loop on client messages alone.
func (application *linuxApplication) openLoopWake() {
	var fds [2]int
	if err := unix.Pipe(fds[:]); err != nil {
		return
	}
	for _, fd := range fds {
		unix.CloseOnExec(fd)
		_ = unix.SetNonblock(fd, true)
	}
	application.loopWake = fds
	application.loopWakeReady.Store(true)
}

// closeLoopWake closes the pipe. Later wakes do nothing.
func (application *linuxApplication) closeLoopWake() {
	if !application.loopWakeReady.Swap(false) {
		return
	}
	_ = unix.Close(application.loopWake[0])
	_ = unix.Close(application.loopWake[1])
}

// notifyLoop asks the event loop to look at its connections and at any redraw
// a window has asked for. It is safe from any goroutine.
func (application *linuxApplication) notifyLoop() {
	if application == nil || !application.loopWakeReady.Load() {
		return
	}
	var token [1]byte
	_, _ = unix.Write(application.loopWake[1], token[:])
}

// drainLoopWake reads every byte waiting on the pipe. A byte left there makes
// the next poll return immediately.
func (application *linuxApplication) drainLoopWake() {
	var buf [256]byte
	for {
		n, err := unix.Read(application.loopWake[0], buf[:])
		if n == 0 || err != nil {
			return
		}
	}
}

// dispatchAskedRedraws runs the redraws other threads asked for. The client
// message that used to carry the same request is not what wakes the loop.
func (application *linuxApplication) dispatchAskedRedraws() error {
	for _, state := range application.windows {
		if state == nil || state.win == nil || !state.win.redrawAsked.Swap(false) {
			continue
		}
		if !application.contains(state) || state.config.OnRedraw == nil {
			continue
		}
		frame, err := state.config.OnRedraw()
		if err != nil {
			return err
		}
		if err := state.router.present(frame); err != nil {
			return err
		}
	}
	return nil
}

func (application *linuxApplication) rebuildPoll() {
	count := len(application.windows)
	if application.status != nil {
		count++
	}
	if application.inputMethod != nil {
		count++
	}
	if application.desktop != nil {
		count++
	}
	if application.atspi.fd() >= 0 {
		count++
	}
	if application.loopWakeReady.Load() {
		count++
	}
	application.pollFDs = make([]pollFD, count)
	application.pollStates = make([]*linuxWindowState, count)
	for index, state := range application.windows {
		application.pollFDs[index] = pollFD{FD: state.win.api.fileDescriptor(state.win.connection), Events: 1}
		application.pollStates[index] = state
	}
	next := len(application.windows)
	if application.status != nil {
		application.pollFDs[next] = pollFD{FD: int32(application.status.conn.FD()), Events: 1}
		next++
	}
	if application.inputMethod != nil {
		application.pollFDs[next] = pollFD{FD: int32(application.inputMethod.FD()), Events: 1}
		next++
	}
	if application.desktop != nil {
		application.pollFDs[next] = pollFD{FD: int32(application.desktop.conn.FD()), Events: 1}
		next++
	}
	if fd := application.atspi.fd(); fd >= 0 {
		application.pollFDs[next] = pollFD{FD: int32(fd), Events: 1}
		next++
	}
	if application.loopWakeReady.Load() {
		application.pollFDs[next] = pollFD{FD: int32(application.loopWake[0]), Events: 1}
	}
}

// sleepsUntilWoken is false: the X11 loop bounds its own poll, by the input
// method's and the desktop retry's deadlines, so it wakes itself for a retry.
func (application *linuxApplication) sleepsUntilWoken() bool { return false }

// pollTimeout is how long the loop may sleep: forever, unless the input method
// or a desktop retry has a bounded deadline.
func (application *linuxApplication) pollTimeout() int32 {
	timeout := int32(-1)
	if application.inputMethod != nil {
		if deadline, waiting := application.inputMethod.Deadline(); waiting {
			timeout = int32(max(time.Until(deadline).Milliseconds()+1, 0))
		}
	}
	if deadline, waiting := application.desktopRetry.deadline(platform.DesktopWatched(), application.desktop != nil); waiting {
		retryTimeout := int32(max(deadline.Sub(application.timeNow()).Milliseconds()+1, 0))
		if timeout < 0 || retryTimeout < timeout {
			timeout = retryTimeout
		}
	}
	for _, state := range application.windows {
		if state.renderer == nil {
			continue
		}
		if deadline, waiting := state.renderer.trimDeadline(); waiting {
			trimTimeout := int32(max(time.Until(deadline).Milliseconds()+1, 0))
			if timeout < 0 || trimTimeout < timeout {
				timeout = trimTimeout
			}
		}
	}
	return timeout
}

// trimIdleRenderers lets the renderers of windows that have been idle since
// their trim deadline give back what only drawing needs.
func (application *linuxApplication) trimIdleRenderers() {
	now := time.Now()
	for _, state := range application.windows {
		if state.renderer == nil {
			continue
		}
		if deadline, waiting := state.renderer.trimDeadline(); waiting && !now.Before(deadline) {
			state.renderer.trimIdle()
		}
	}
}

// bufferedEvent peeks only at events already read from the socket. Preserve
// their order with any input held by motion/configure coalescing.
func (state *linuxWindowState) bufferedEvent() bool {
	if state.held != nil {
		return true
	}
	if poll := state.win.api.pollForQueuedEvent; poll != nil {
		state.held = poll(state.win.connection)
	}
	return state.held != nil
}

// takeHeld returns the event read ahead, once.
func (state *linuxWindowState) takeHeld() unsafe.Pointer {
	if state.held == nil {
		return nil
	}
	event := state.held
	if len(state.heldQueue) > 0 {
		state.held = state.heldQueue[0]
		state.heldQueue[0] = nil
		state.heldQueue = state.heldQueue[1:]
	} else {
		state.held = nil
		state.heldQueue = nil
	}
	return event
}

// readEvent is shared by dispatch and read-ahead: replayed events precede
// anything newly arriving from the X server, including input boundaries.
func (state *linuxWindowState) readEvent() unsafe.Pointer {
	if event := state.takeHeld(); event != nil {
		return event
	}
	return state.win.api.pollForEvent(state.win.connection)
}

// holdEvents puts read-ahead back before the unread suffix, in its original
// order. A single boundary with no suffix needs no queue allocation.
func (state *linuxWindowState) holdEvents(events ...unsafe.Pointer) {
	count := 0
	for _, event := range events {
		if event != nil {
			count++
		}
	}
	if count == 0 {
		return
	}
	previous := state.held
	prefix := count - 1
	if previous != nil {
		prefix++
	}
	length := len(state.heldQueue)
	state.heldQueue = append(state.heldQueue, make([]unsafe.Pointer, prefix)...)
	copy(state.heldQueue[prefix:], state.heldQueue[:length])
	next := -1
	for _, event := range events {
		if event == nil {
			continue
		}
		if next < 0 {
			state.held = event
			next = 0
		} else {
			state.heldQueue[next] = event
			next++
		}
	}
	if previous != nil {
		state.heldQueue[next] = previous
	}
}

// maxQueuedDragMotions bounds the queued drag positions one dispatch may
// discard, so a queue under continuous input cannot keep the loop inside a
// single window's connection: every batch ends and the outer loop serves the
// other descriptors and the window-closed and error checks between batches.
const maxQueuedDragMotions = 256

// nextEvent returns the next event of the window, with the queued positions of
// a primary-button drag or window resize collapsed to their latest one: an
// application only paints the pointer or window size where it ended up, so an
// obsolete step would cost a frame and a present for nothing. Every other
// event, and a motion that moves to another window, root, child, screen or set
// of held buttons and modifiers, is a boundary and is delivered as it was
// read, in order.
func (state *linuxWindowState) nextEvent() unsafe.Pointer {
	event := state.readEvent()
	if event == nil {
		return nil
	}
	switch (*xcbGenericEvent)(event).ResponseType & 0x7f {
	case xcbMotionNotify:
		return state.coalesceMotions(event)
	case xcbConfigureNotify:
		return state.coalesceConfigures(event)
	default:
		return event
	}
}

func (state *linuxWindowState) coalesceMotions(event unsafe.Pointer) unsafe.Pointer {
	motion := (*xcbInputEvent)(event)
	if motion.State&xcbButton1Mask == 0 {
		return event
	}
	// Skip stale drag positions, bounding each read-ahead batch under continuous input.
	for range maxQueuedDragMotions {
		next := state.readEvent()
		if next == nil {
			break
		}
		if (*xcbGenericEvent)(next).ResponseType&0x7f != xcbMotionNotify {
			state.holdEvents(next)
			break
		}
		newer := (*xcbInputEvent)(next)
		if newer.Event != motion.Event || newer.Root != motion.Root || newer.Child != motion.Child || newer.State != motion.State || newer.SameScreen != motion.SameScreen {
			state.holdEvents(next)
			break
		}
		*motion = *newer
		state.win.api.free(next)
	}
	return event
}

func (state *linuxWindowState) coalesceConfigures(event unsafe.Pointer) unsafe.Pointer {
	configure := (*xcbConfigureEvent)(event)
	var heldSync unsafe.Pointer
	var heldExpose unsafe.Pointer
	var heldPointers []unsafe.Pointer
	finish := func(boundary unsafe.Pointer) unsafe.Pointer {
		if len(heldPointers) == 0 {
			state.holdEvents(heldExpose, heldSync, boundary)
		} else {
			replay := make([]unsafe.Pointer, 0, len(heldPointers)+3)
			replay = append(replay, heldExpose, heldSync)
			replay = append(replay, heldPointers...)
			replay = append(replay, boundary)
			state.holdEvents(replay...)
		}
		return event
	}
	for range maxQueuedDragMotions {
		next := state.readEvent()
		if next == nil {
			break
		}
		switch (*xcbGenericEvent)(next).ResponseType & 0x7f {
		case xcbConfigureNotify:
			newer := (*xcbConfigureEvent)(next)
			if newer.Window != configure.Window {
				return finish(next)
			}
			if heldSync != nil {
				state.win.protocolMessage((*xcbClientEvent)(heldSync))
				state.win.api.free(heldSync)
				heldSync = nil
			}
			// Only stale positions are obsolete. Enter and Leave change hover
			// state that no later motion necessarily restores, so they replay
			// in order after the merged configure.
			kept := heldPointers[:0]
			for _, pointer := range heldPointers {
				if (*xcbGenericEvent)(pointer).ResponseType&0x7f == xcbMotionNotify {
					state.win.api.free(pointer)
				} else {
					kept = append(kept, pointer)
				}
			}
			clear(heldPointers[len(kept):])
			heldPointers = kept
			*configure = *newer
			state.win.api.free(next)
		case xcbExpose:
			expose := (*xcbExposeEvent)(next)
			if expose.Window == state.win.id {
				if state.hidden {
					state.win.api.free(next)
				} else {
					// A position-only Configure does not repaint. Preserve one
					// exposure after the final geometry instead of losing damage.
					if heldExpose != nil {
						state.win.api.free(heldExpose)
					}
					heldExpose = next
				}
				continue
			}
			return finish(next)
		case xcbClientMessage:
			message := (*xcbClientEvent)(next)
			if message.Window == state.win.id && message.Format == 32 && message.Type == state.win.wmProtocols &&
				state.win.syncRequestAtom != 0 && binary.LittleEndian.Uint32(message.Data[:4]) == state.win.syncRequestAtom && state.win.syncCounter != nil {
				if heldSync != nil {
					state.win.protocolMessage((*xcbClientEvent)(heldSync))
					state.win.api.free(heldSync)
				}
				heldSync = next
				continue
			}
			return finish(next)
		case xcbMotionNotify, xcbEnterNotify, xcbLeaveNotify:
			input := (*xcbInputEvent)(next)
			if input.Event == state.win.id {
				heldPointers = append(heldPointers, next)
				continue
			}
			return finish(next)
		default:
			return finish(next)
		}
	}
	return finish(nil)
}

// syncMaximized reads the window's maximized state from the window manager
// and notifies the application if it changed. It reports whether the state
// changed and whether an application callback ran for the change.
func (state *linuxWindowState) syncMaximized() (changed, notified bool, err error) {
	win := state.win
	beforeFullscreen := win.fullscreen.Load()
	win.fullscreenNotified = false
	maximized, err := win.readMaximized()
	if err != nil {
		return false, false, err
	}
	if win.frame.maximizePending {
		if maximized == win.frame.maximizeTarget {
			win.frame.maximizePending = false
		} else {
			maximized = win.frame.maximizeTarget
		}
	}
	changed, notified = win.setMaximized(maximized)
	return changed || beforeFullscreen != win.fullscreen.Load(), notified || win.fullscreenNotified, nil
}

func (application *linuxApplication) contains(target *linuxWindowState) bool {
	for _, state := range application.windows {
		if state == target {
			return true
		}
	}
	return false
}

// removeLive takes a closing window out of the live set. Work posted to that
// window may not have been drained, so the wake is re-armed for the rest.
func (application *linuxApplication) removeLive(win *window) {
	application.liveMu.Lock()
	for at, live := range application.live {
		if live == win {
			application.live = append(application.live[:at], application.live[at+1:]...)
			break
		}
	}
	application.liveMu.Unlock()
	application.rearmPosts()
}

func (application *linuxApplication) closeWindow(target *linuxWindowState) {
	index := -1
	for candidate, state := range application.windows {
		if state == target {
			index = candidate
			break
		}
	}
	if index < 0 {
		return
	}
	copy(application.windows[index:], application.windows[index+1:])
	application.windows[len(application.windows)-1] = nil
	application.windows = application.windows[:len(application.windows)-1]
	application.removeLive(target.win)
	if target.config.Waker != nil && target.config.OnRedraw != nil {
		target.config.Waker.Unbind()
	}
	if target.profile {
		stats := target.renderer.stats()
		fmt.Fprintf(os.Stderr, "viva_renderer=%s\n", stats.backend)
		if stats.backend == "vulkan" {
			fmt.Fprintf(os.Stderr, "viva_gpu_submissions=%d\nviva_gpu_full_rebuilds=%d\nviva_gpu_partial_updates=%d\n", stats.presents, stats.rebuilds, stats.partials)
		} else {
			fmt.Fprintf(os.Stderr, "viva_cpu_presents=%d\nviva_cpu_full_paints=%d\nviva_cpu_partial_paints=%d\n", stats.presents, stats.rebuilds, stats.partials)
		}
		fmt.Fprintf(os.Stderr, "viva_resize_events=%d\nviva_goroutines=%d\n", target.resizeEvents, runtime.NumGoroutine())
		if diag.Enabled(diag.Debug) {
			goroutines := runtime.NumGoroutine()
			diag.Report(diag.Debug, "render", "window-stats", "window closed",
				diag.String("renderer", stats.backend),
				diag.Int("presents", int64(stats.presents)),
				diag.Int("full_rebuilds", int64(stats.rebuilds)),
				diag.Int("partial_updates", int64(stats.partials)),
				diag.Int("resize_events", int64(target.resizeEvents)),
				diag.Int("goroutines", int64(goroutines)))
		}
	}
	if target.router.ime != nil {
		target.router.ime.close()
	}
	application.atspiClosed(target)
	if target.held != nil && target.win.api != nil {
		target.win.api.free(target.held)
		target.held = nil
	}
	for _, event := range target.heldQueue {
		if event != nil && target.win.api != nil {
			target.win.api.free(event)
		}
	}
	target.heldQueue = nil
	target.win.saveClipboardToManager()
	target.renderer.close()
	target.text.close()
	target.win.close()
	target.finishDecorationChange(fmt.Errorf("linux: window closed during decoration change"))
	target.win.finishDecorationRequest(nil, fmt.Errorf("linux: window closed during decoration change"))
	application.rebuildPoll()
	if len(application.windows) == 0 {
		activeWindow.CompareAndSwap(target.win, nil)
	} else if activeWindow.Load() == target.win {
		activeWindow.Store(nil)
		for i := len(application.windows) - 1; i >= 0; i-- {
			if win := application.windows[i].win; !win.preview {
				activeWindow.Store(win)
				break
			}
		}
	}
	if target.config.OnClosed != nil {
		target.config.OnClosed()
	}
}

func (application *linuxApplication) closeAll() {
	for len(application.windows) > 0 {
		application.closeWindow(application.windows[len(application.windows)-1])
	}
}

func (application *linuxApplication) fail(err error) {
	if application.firstErr == nil {
		application.firstErr = err
	}
	application.closeAll()
}

func (win *window) configureRootOrigin() (int32, int32) {
	if !win.hasCachedRoot {
		win.cachedRootX, win.cachedRootY = win.rootOrigin()
		win.hasCachedRoot = true
	}
	return win.cachedRootX, win.cachedRootY
}

// reportFrame tells the application where its content area is now, in logical
// pixels. It asks the X server for the window's origin inside the frame the
// window manager may have put it in, and reports only changes.
// reportFrame reports the content rectangle to OnFrameChange. It returns the
// content's root position when it had to read it, so a caller that also needs
// the position (the minimum-size constraint) shares one query.
func (state *linuxWindowState) reportFrame() (int32, int32, bool) {
	win, config := state.win, state.config
	if config.OnFrameChange == nil || win.frame.maximized || win.fullscreen.Load() {
		return 0, 0, false
	}
	rx, ry := win.configureRootOrigin()
	x, y := rx+int32(win.margin), ry+int32(win.margin)
	scale := win.displayScale()
	frame := gfx.Rect{
		X: float32(x) / scale, Y: float32(y) / scale,
		Width: float32(windowframe.ContentSize(win.width, win.margin)) / scale, Height: float32(windowframe.ContentSize(win.height, win.margin)) / scale,
	}
	if frame == win.lastFrame {
		return x, y, true
	}
	win.lastFrame = frame
	config.OnFrameChange(frame)
	return x, y, true
}

// A read-only hit can become writable outside the app. Publish its current
// input owner before a queued key is routed through the old disabled owner.
func (state *linuxWindowState) refreshReadOnlyTextInput() error {
	config := state.config
	redraw := config.AppRedraw()
	if !config.DynamicTextInput || state.text == nil || state.text.enabled ||
		config.ReadOnlyTextFocused == nil || !config.ReadOnlyTextFocused() || redraw == nil {
		return nil
	}
	return state.router.presentFrame(redraw())
}

// presentCaret draws a frame that changed only the native caret.
func presentCaret(renderer windowRenderer, frame platform.Frame) error {
	dirty, err := renderer.apply(frame)
	if err == nil && dirty {
		err = renderer.present()
	}
	return err
}

// followFocus shows or hides the native caret as the window gains or loses the
// keyboard.
func followFocus(renderer windowRenderer, textInput *linuxTextInput, focused bool) error {
	if frame, changed := textInput.setWindowFocused(focused); changed {
		return presentCaret(renderer, frame)
	}
	return nil
}

func (state *linuxWindowState) handleEvent(event unsafe.Pointer) (bool, error) {
	win, config, textInput, renderer, router := state.win, state.config, state.text, state.renderer, state.router
	if !win.preview {
		activeWindow.Store(win)
	}
	kind := (*xcbGenericEvent)(event).ResponseType & 0x7f
	if state.refresh != nil && kind == state.refresh.notify && (*xcbGenericEvent)(event).Padding == 0 { // RRNotify_CrtcChange
		state.reloadRefresh()
		return false, nil
	}
	if state.touch != nil && kind == xcbGenericEventType {
		if touch, ok := state.touch.read(event); ok {
			if touch.kind == platform.PointerDown {
				state.application.lastUserTime = touch.timestamp
				win.setUserTime(touch.timestamp)
			}
			return false, router.touch(touch, float32(win.margin))
		}
	}
	if kind == xcbButtonPress || kind == xcbKeyPress {
		if timestamp := (*xcbInputEvent)(event).Time; timestamp != 0 {
			state.application.lastUserTime = timestamp
			win.setUserTime(timestamp)
		}
	}
	if win.margin != 0 {
		win.shiftPointer(kind, event)
	}
	if kind != xcbKeyPress && kind != xcbKeyRelease {
		state.pendingKeyReleaseDetail, state.pendingKeyReleaseTime = 0, 0
	}
	switch kind {
	case xcbDestroyNotify:
		return true, nil
	case xcbMapNotify, xcbUnmapNotify:
		if (*xcbMapEvent)(event).Window == win.id && kind == xcbUnmapNotify {
			state.exposed = false
			// Nothing shows the window's pixels until it is mapped and exposed again,
			// and the present that answers the exposure draws them all.
			renderer.releaseUnmapped()
		}
		if kind == xcbMapNotify && (*xcbMapEvent)(event).Window == win.id && state.hidden {
			// The window manager mapped the window after Hide raced its first
			// map: ask it to go away again, rather than show a hidden window.
			win.api.unmapWindow(win.connection, win.id)
			win.api.flush(win.connection)
			return false, nil
		}
		// Mapped is what the user can see here: the window manager unmaps a minimized window
		// and one that is on a desktop that is not showing. A compositor can hide a window
		// that is mapped and covered without telling it; that is not reported.
		if mapped := kind == xcbMapNotify; (*xcbMapEvent)(event).Window == win.id && config.OnVisibility != nil && state.visible != mapped {
			state.visible = mapped
			config.OnVisibility(mapped)
		}
	case xcbClientMessage:
		message := (*xcbClientEvent)(event)
		switch {
		case message.Window == win.id && win.isDragMessage(message.Type):
			return false, state.handleDragMessage(message)
		case message.Window == win.id && win.isSourceDragMessage(message.Type):
			win.handleSourceDragMessage(message)
			return false, nil
		case message.Format == 32 && message.Window == win.id && message.Type == win.closeAtom:
			return true, nil
		case message.Format == 32 && message.Window == win.id && message.Type == win.commandAtom:
			return false, state.command(binary.LittleEndian.Uint32(message.Data[:4]), message.Data[:])
		case message.Format == 32 && message.Window == win.id && message.Type == win.caretAtom:
			generation := binary.LittleEndian.Uint32(message.Data[:4])
			if frame, changed := textInput.blinkCaret(generation); changed {
				return false, presentCaret(renderer, frame)
			}
		case message.Format == 32 && message.Window == win.id && message.Type == win.redrawAtom && config.OnRedraw != nil:
			frame, err := config.OnRedraw()
			if err == nil {
				err = router.present(frame)
			}
			return false, err
		case message.Format == 32 && message.Window == win.id && message.Type == win.wmProtocols && win.protocolMessage(message):
			// A ping or a sync request: handled.
		case message.Format == 32 && message.Window == win.id && message.Type == win.wmProtocols && binary.LittleEndian.Uint32(message.Data[:4]) == win.wmDelete:
			if config.OnCloseRequest != nil && config.WindowMode != platform.WindowPanel {
				config.OnCloseRequest(func() { win.postClientMessage(win.closeAtom, 0) })
				return false, nil
			}
			return true, nil
		}
	case xcbPropertyNotify:
		if change := state.decorationChange; change != nil {
			property := (*xcbPropertyEvent)(event)
			if property.Window == win.id && property.Atom == change.extents {
				state.observeDecorationChange()
			}
		}
		if win.incrEvent((*xcbPropertyEvent)(event)) {
			return false, nil
		}
		win.minimumSizeProperty(config, (*xcbPropertyEvent)(event))
		if win.tracker != nil && win.tracker.settingsEvent((*xcbPropertyEvent)(event)) {
			// The desktop's settings changed: the user may have chosen another scale.
			return false, state.refreshScale(true)
		}
		changed, notified, err := win.propertyChanged((*xcbPropertyEvent)(event))
		if err != nil {
			return false, err
		}
		if changed {
			marginChanged := false
			if win.frameWanted {
				marginChanged, err = state.syncMargin()
				if err != nil {
					return false, err
				}
				state.frameGeometryDirty = state.frameGeometryDirty || marginChanged
			}
			if !marginChanged {
				// The buttons show whether the window is maximized: a redraw
				// that follows the application's callback, or one the window
				// asks for when there is none to run.
				redraw := config.OnRedraw
				if notified {
					redraw = config.AppRedraw()
				}
				if redraw != nil {
					var frame platform.Frame
					if frame, err = redraw(); err == nil {
						err = router.present(frame)
					}
				}
			}
		}
		return false, err
	case xcbConfigureNotify:
		configure := (*xcbConfigureEvent)(event)
		width, height := uint32(configure.Width), uint32(configure.Height)
		if renderer != nil {
			// Capabilities can be shared with this configure's resize only. An
			// obsolete event may need no resize; a later present must then query
			// the surface again instead of rebuilding for these old dimensions.
			renderer.forgetSurfaceCapabilities()
			defer renderer.forgetSurfaceCapabilities()
		}
		moved := !win.hasConfigurePos || configure.X != win.configureX || configure.Y != win.configureY
		if configure.Window == win.id {
			win.configureX, win.configureY, win.hasConfigurePos = configure.X, configure.Y, true
			if configure.ResponseType&0x80 != 0 {
				win.cachedRootX, win.cachedRootY, win.hasCachedRoot = int32(configure.X), int32(configure.Y), true
			} else if moved {
				win.hasCachedRoot = false
			}
			if width > 0 && height > 0 && (width != win.width || height != win.height) {
				if sw, sh := renderer.surfaceSize(width, height); sw > 0 && sh > 0 {
					width, height = sw, sh
				}
			}
		} else {
			win.hasCachedRoot = false
		}
		marginChanged := false
		maximizedChanged := false
		maximizedNotified := false
		if win.frame.stateAtom != 0 && (win.frame.maximizePending || win.frameWanted || configure.Window != win.id) {
			var err error
			maximizedChanged, maximizedNotified, err = state.syncMaximized()
			if err != nil {
				return false, err
			}
		}
		if win.frameWanted {
			var err error
			marginChanged, err = state.syncMargin()
			if err != nil {
				return false, err
			}
		}
		resized := false
		if width > 0 && height > 0 && (width != win.width || height != win.height || marginChanged || state.frameGeometryDirty) {
			win.width, win.height = width, height
			if err := state.resized(); err != nil {
				return false, err
			}
			win.updateInputRegion()
			state.frameGeometryDirty = false
			resized = true
		}
		if !resized && maximizedChanged {
			redraw := config.OnRedraw
			if maximizedNotified {
				redraw = config.AppRedraw()
			}
			if redraw != nil {
				if frame, err := redraw(); err == nil {
					_ = router.present(frame)
				}
			}
		}
		if (moved || resized) && state.refresh != nil && len(state.refresh.active) > 1 {
			state.selectRefresh()
		}
		if (moved || resized) && win.tracker != nil && win.tracker.followsPosition() {
			// A window dragged to another monitor may be on another scale.
			if err := state.refreshScale(false); err != nil {
				return false, err
			}
		}
		// A scale change can present another frame. Acknowledge the configure
		// only after that frame succeeds too.
		win.answerSync()
		x, y, frameKnown := state.reportFrame()
		if frameKnown {
			win.updateMinimumSizeAt(config, x, y, true)
		} else {
			win.updateMinimumSize(config)
		}
		if configure.Window == win.id {
			state.observeDecorationChange()
		}
	case xcbButtonPress:
		inputEvent := (*xcbInputEvent)(event)
		win.noteInputEvent(inputEvent)
		if win.beginWindowMove(config, inputEvent) {
			break
		}
		handledScroll, err := router.scroll(inputEvent)
		if err == nil && !handledScroll && xcbPointerButton(inputEvent.Detail) != 0 {
			err = router.pointer(platform.PointerDown, inputEvent)
		}
		return false, err
	case xcbButtonRelease:
		inputEvent := (*xcbInputEvent)(event)
		win.noteInputEvent(inputEvent)
		win.sourceDragRelease(inputEvent)
		win.endPress()
		if xcbPointerButton(inputEvent.Detail) != 0 {
			return false, router.pointer(platform.PointerUp, inputEvent)
		}
	case xcbMotionNotify, xcbEnterNotify:
		inputEvent := (*xcbInputEvent)(event)
		win.noteInputEvent(inputEvent)
		win.sourceDragMotion(inputEvent)
		consumed, cancelled := win.dragMotion(inputEvent)
		if cancelled {
			if err := router.pointerCancel(); err != nil {
				return false, err
			}
		}
		if consumed {
			return false, nil
		}
		return false, router.pointer(platform.PointerMove, (*xcbInputEvent)(event))
	case xcbLeaveNotify:
		return false, router.pointerExit()
	case xcbKeyPress:
		inputEvent := (*xcbInputEvent)(event)
		win.noteLockKeys(inputEvent.State)
		if win.source.active && normalizedKeysym(win.keymap.keysym(inputEvent.Detail, 0)) == input.KeyEscape {
			win.sourceDragEscape()
		}
		repeat := state.pendingKeyReleaseDetail == inputEvent.Detail && state.pendingKeyReleaseTime == inputEvent.Time
		state.pendingKeyReleaseDetail, state.pendingKeyReleaseTime = 0, 0
		if !win.keymap.key(inputEvent.Detail).IsModifier() {
			if err := state.refreshReadOnlyTextInput(); err != nil {
				return false, err
			}
		}
		return false, router.key(&win.keymap, inputEvent, repeat)
	case xcbKeyRelease:
		inputEvent := (*xcbInputEvent)(event)
		win.noteLockKeys(inputEvent.State)
		state.pendingKeyReleaseDetail, state.pendingKeyReleaseTime = inputEvent.Detail, inputEvent.Time
		if state.keyReleased(inputEvent) {
			return false, router.release(&win.keymap, inputEvent)
		}
	case xcbMappingNotify:
		mapping := (*xcbMappingEvent)(event)
		if config.OnKey != nil && mapping.Request == xcbMappingKeyboard {
			if err := win.reloadKeymap(); err != nil {
				return false, err
			}
			// A held key can change class with the layout: AltGr may become Alt.
			state.refreshModifierKeys()
			return false, nil
		}
	case xcbFocusIn:
		state.application.atspiActive(state, true)
		platform.NotifyAppearanceChanged()
		if win.tracker != nil {
			// A desktop whose manager was not running when the window opened, or
			// changed it without our hearing, is asked again.
			if err := state.refreshScale(true); err != nil {
				return false, err
			}
		}
		focus := (*xcbFocusEvent)(event)
		realFocus := focus.Mode != xcbNotifyGrab && focus.Mode != xcbNotifyUngrab && focus.Detail != xcbNotifyInferior
		// Only a focus that reached this window starts a new span. NotifyPointer
		// and the virtual details accompany a change that happened elsewhere and
		// must not forget keys held here.
		keyboardFocus := focus.Detail == xcbNotifyAncestor || focus.Detail == xcbNotifyNonlinear
		// The same details, outside a grab, are the window becoming active.
		if realFocus && keyboardFocus {
			win.clipboardFocusedAt.Store(monotonicNow())
			if win.attentionRequested.Swap(false) {
				// The window manager usually clears the hint on focus; asking it
				// again keeps the taskbar entry from staying highlighted when a
				// manager only clears it on its own focus path.
				win.mu.Lock()
				if win.connection != 0 {
					win.sendToRoot(win.frame.stateAtom, [5]uint32{netWMStateRemove, win.frame.demandsAttention, 0, sourceApp})
				}
				win.mu.Unlock()
			}
			if config.OnActivate != nil {
				config.OnActivate()
				if err := state.refreshReadOnlyTextInput(); err != nil {
					return false, err
				}
			}
		}
		if keyboardFocus {
			// The lock keys may have been changed in another window while this
			// one had no keyboard, and no event here said so.
			if modifiers, ok := win.modifierState(); ok {
				win.noteLockKeys(modifiers)
			}
			// A key pressed or released while another window or a grab held the
			// keyboard left no event here. The server's bitmap says which keys
			// are really down, including ones still held across the change; a
			// tracked key the bitmap no longer has came up while the keyboard
			// was elsewhere, so its release is told now.
			if keys, ok := win.keysDown(); ok {
				dropped := router.modifierKeys.retain(keys)
				if err := state.releaseScancodes(dropped); err != nil {
					return false, err
				}
				router.modifierKeys.addHeld(keys, func(scancode uint32) input.Modifiers {
					if scancode > 255 {
						return 0
					}
					key := win.keymap.key(uint8(scancode))
					return modifierBit(win.keymap.modifierKeysym(uint8(scancode), 0), key)
				})
				router.modifierKeys.seedLevel3(keys, func(scancode uint32) bool {
					if scancode > 255 {
						return false
					}
					return win.keymap.level3Key(uint8(scancode))
				})
			} else {
				router.modifierKeys.reset()
			}
		}
		if router.ime != nil && realFocus {
			router.ime.setFocused(true)
		}
		if realFocus {
			if err := followFocus(renderer, textInput, true); err != nil {
				return false, err
			}
		}
	case xcbFocusOut:
		state.application.atspiActive(state, false)
		focus := (*xcbFocusEvent)(event)
		focusLeft := focus.Detail != xcbNotifyInferior
		// Moving into or out of a grab is not the user leaving.
		realFocusLoss := focusLeft && focus.Mode != xcbNotifyGrab && focus.Mode != xcbNotifyUngrab
		if focusLeft && config.OnFocusLost != nil {
			// A grab (a window manager's Alt+Tab) takes the keys' releases too.
			frame, err := config.OnFocusLost()
			if err := router.presentFrame(frame, err); err != nil {
				return false, err
			}
		}
		if realFocusLoss && config.OnDeactivate != nil {
			frame, err := config.OnDeactivate()
			if err := router.presentFrame(frame, err); err != nil {
				return false, err
			}
		}
		if router.ime != nil && realFocusLoss {
			router.ime.setFocused(false)
		}
		if realFocusLoss {
			if err := followFocus(renderer, textInput, false); err != nil {
				return false, err
			}
		}
		if realFocusLoss {
			if err := state.releaseHeldKeys(); err != nil {
				return false, err
			}
		}
		// The held key set is left for the next FocusIn, which starts a new
		// focus span; dropping it here would lose a pair that is still down
		// across a grab.
		if config.WindowMode == platform.WindowPanel && realFocusLoss {
			panelDismissedAt.Store(monotonicNow())
			return true, nil
		}
	case xcbExpose:
		if expose := (*xcbExposeEvent)(event); !state.hidden && expose.Window == win.id && expose.Count == 0 {
			state.exposed = true
			return false, renderer.presentFull()
		}
	case xcbSelectionRequest:
		return false, win.handleSelectionRequest((*xcbSelectionRequestEvent)(event))
	case xcbSelectionClear:
		win.handleSelectionClear((*xcbSelectionClearEvent)(event))
	}
	return false, nil
}

// resized tells the application the window's logical size, updates the scene
// and swapchain for the new device size, and presents the frame it answers with.
func (state *linuxWindowState) resized() error {
	win, config, renderer := state.win, state.config, state.renderer
	deviceWidth, deviceHeight := renderer.deviceSize()
	willResizeSwapchain := win.width > 0 && win.height > 0 && (win.width != deviceWidth || win.height != deviceHeight)
	if config.OnResize != nil {
		frame, err := config.OnResize(win.logicalSize())
		if err == nil {
			if frame.Accessibility != nil {
				state.application.atspiFrame(state, frame.Accessibility)
			}
			var merged platform.Frame
			var dirty bool
			merged, dirty, err = state.text.prepare(frame)
			if err == nil && dirty {
				if willResizeSwapchain {
					_, err = renderer.stage(merged)
				} else {
					_, err = renderer.apply(merged)
				}
			}
		}
		if err != nil {
			return err
		}
	}
	if !win.frameWanted && win.connection != 0 && win.id != 0 {
		if first, ok := renderer.firstRectangle(); ok && first.Kind == 0 && first.Radius == 0 && first.Bounds.X <= 0 && first.Bounds.Y <= 0 && first.Color.Alpha >= 1 {
			if pixel := clearPixel(platform.Color{Red: float64(first.Color.Red), Green: float64(first.Color.Green), Blue: float64(first.Color.Blue), Alpha: 1}); pixel != win.backPixel {
				win.backPixel = pixel
				win.api.changeWindow(win.connection, win.id, xcbCWBackPixel, &pixel)
			}
		}
	}
	if willResizeSwapchain {
		if err := renderer.resize(win.width, win.height); err != nil {
			return err
		}
	}
	if err := renderer.present(); err != nil {
		return err
	}
	state.resizeEvents++
	return nil
}

// refreshScale looks for the display scale again, after the desktop's settings
// changed (reload) or the window moved, and applies it when it differs.
func (state *linuxWindowState) refreshScale(reload bool) error {
	win := state.win
	if win.tracker == nil {
		return nil
	}
	if reload {
		win.hasCachedRoot = false
		win.tracker.reload()
		// The look, the motion preference or the fonts may be what changed.
		state.application.announce(win.tracker.publish())
	}
	x, y := win.configureRootOrigin()
	if win.tracker.followsPosition() || reload {
		win.tracker.reloadMonitors()
	}
	scale := win.tracker.scale(int(x)+int(win.width)/2, int(y)+int(win.height)/2)
	if scale == win.displayScale() {
		return nil
	}
	return state.applyScale(scale)
}

// applyScale moves the window to a new scale. The logical size is kept: the
// window asks for the device size that gives it, and what the window manager
// grants (a maximized window stays as it is) is what ConfigureNotify then
// reports. Until that arrives the window is drawn at the new scale on the old
// size, and the application is told the logical size that gives.
func (state *linuxWindowState) applyScale(scale float32) error {
	win := state.win
	old := win.displayScale()
	logicalWidth := int(math.Round(float64(windowframe.ContentSize(win.width, win.margin)) / float64(old)))
	logicalHeight := int(math.Round(float64(windowframe.ContentSize(win.height, win.margin)) / float64(old)))
	win.storeScale(scale)
	if err := state.renderer.setScale(scale); err != nil {
		return err
	}
	margin := uint32(0)
	if win.margin > 0 {
		// The margin is a whole number of device pixels at every scale.
		margin = windowframe.Margin(scale)
		win.setMargin(margin)
		if err := state.renderer.setFrameMargin(margin); err != nil {
			return err
		}
	}
	win.updateMinimumSize(state.config)
	size := [2]uint32{deviceLength(logicalWidth, scale) + 2*margin, deviceLength(logicalHeight, scale) + 2*margin}
	win.api.configureWindow(win.connection, win.id, xcbConfigWindowWidth|xcbConfigWindowHeight, &size[0])
	win.api.flush(win.connection)
	return state.resized()
}

func clearPixel(color platform.Color) uint32 {
	channel := func(v float64) uint32 {
		if !(v > 0) {
			return 0
		}
		if v >= 1 {
			return 255
		}
		return uint32(math.Round(v * 255))
	}
	return channel(color.Red)<<16 | channel(color.Green)<<8 | channel(color.Blue)
}

func validateConfig(config platform.Config) error {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		return fmt.Errorf("linux: only amd64 and arm64 are supported")
	}
	if config.Width < 1 || config.Height < 1 || config.Width > math.MaxUint16 || config.Height > math.MaxUint16 {
		return fmt.Errorf("linux: X11 window dimensions must be between 1 and %d, got %dx%d", uint32(math.MaxUint16), config.Width, config.Height)
	}
	if config.WindowMode > platform.WindowNotification {
		return fmt.Errorf("linux: invalid window mode %d", config.WindowMode)
	}
	if err := render.ValidateRectangles(config.Rectangles); err != nil {
		return err
	}
	if err := platform.ValidateTextLabels(config.TextLabels); err != nil {
		return err
	}
	return nil
}

func (application *linuxApplication) openWindow(config platform.Config) (*window, error) {
	api, err := loadXCB()
	if err != nil {
		return nil, err
	}
	var screenIndex int32
	connection := api.connect(nil, &screenIndex)
	if connection == 0 || api.connectionHasError(connection) != 0 {
		if connection != 0 {
			api.disconnect(connection)
		}
		return nil, fmt.Errorf("linux: connect to X server")
	}
	iterator := api.rootsIterator(api.getSetup(connection))
	for index := int32(0); index < screenIndex && iterator.Remaining > 0; index++ {
		api.screenNext(&iterator)
	}
	if iterator.Data == nil || iterator.Remaining == 0 {
		api.disconnect(connection)
		return nil, fmt.Errorf("linux: X server has no screen")
	}
	win := &window{api: api, connection: connection, screen: iterator.Data, application: application, windowBlur: config.WindowBlur}
	// The scale decides the window's size in device pixels. Where the window
	// will be is not known yet; the requested origin is the best guess of which
	// monitor, and the first ConfigureNotify corrects it.
	win.tracker = newScaleTracker(api, connection, iterator.Data, screenIndex)
	win.tracker.publish()
	guessX, guessY := -1, -1
	if config.HasOrigin {
		guessX, guessY = int(config.Origin.X), int(config.Origin.Y)
	}
	scale := win.tracker.scale(guessX, guessY)
	win.storeScale(scale)
	win.width, win.height = deviceLength(config.Width, scale), deviceLength(config.Height, scale)
	frameVisual := uint32(0)
	if config.WindowMode == platform.WindowPreview {
		win.preview = true
		var ok bool
		if win.compositing(screenIndex) {
			frameVisual, ok = win.argbVisual()
		}
		if !ok {
			win.close()
			return nil, platform.ErrDragPreviewUnsupported
		}
	}
	if config.WindowMode == platform.WindowCustomTitlebar {
		// The application draws the frame of this window, and on a desktop that
		// composites it draws the shadow and the round corners too, in a margin.
		// VIVA_LINUX_FRAME=alpha decouples the ARGB alpha surface from that drawn
		// frame: the window stays transparent with zero margin and no shadow.
		if visual, framed := win.wantsFrame(screenIndex); framed {
			frameVisual, win.frameWanted = visual, true
			if frameMode() == "alpha" {
				win.framelessAlpha = true
			} else {
				win.margin = windowframe.Margin(scale)
				win.width, win.height = win.width+2*win.margin, win.height+2*win.margin
			}
		}
	}
	if win.width > math.MaxUint16 || win.height > math.MaxUint16 {
		win.close()
		return nil, fmt.Errorf("linux: window of %dx%d at %gx is beyond the %d pixels X11 allows", config.Width, config.Height, scale, uint32(math.MaxUint16))
	}
	if config.OnKey != nil || config.OnShortcut != nil {
		// An XKB-aware XCB client receives the effective keyboard group in core
		// key-event state. If the optional XKB client library or server extension
		// is unavailable, keep using core XCB behavior without guessing a group.
		api.negotiateXKB(connection)
		if err := win.reloadKeymap(); err != nil {
			win.close()
			return nil, err
		}
	}
	win.id = api.generateID(connection)
	eventMask := uint32(xcbEventExposure | xcbEventStructure)
	// Focus changes are heard by every window: a panel dismisses itself when it
	// loses focus, a window that takes text tells the input method when the
	// keyboard is its own, and gaining it is when a desktop that does not
	// announce its light or dark switch is asked again which it is.
	eventMask |= xcbEventFocusChange
	eventMask |= xcbEventPropertyChange
	if config.OnPointer != nil {
		eventMask |= xcbEventButtonPress | xcbEventButtonRelease | xcbEventEnterWindow | xcbEventLeaveWindow | xcbEventPointerMotion
	}
	if config.OnScroll != nil {
		eventMask |= xcbEventButtonPress
	}
	if config.OnKey != nil || config.OnShortcut != nil {
		eventMask |= xcbEventKeyPress | xcbEventKeyRelease
	}
	win.backPixel = clearPixel(config.ClearColor)
	values := [3]uint32{win.backPixel, xcbGravityNorthWest, eventMask}
	x, y := win.panelOrigin(config)
	if win.frameWanted || win.preview {
		win.createFrameWindow(frameVisual, eventMask, x, y)
		win.depth = 32
		if !win.preview {
			win.setFrameExtents(win.margin)
			win.updateInputRegion()
		}
	} else {
		api.createWindow(connection, xcbCopyFromParent, win.id, win.screen.Root, x, y, uint16(win.width), uint16(win.height), 0, xcbWindowClassInput, win.screen.RootVisual, xcbCWBackPixel|xcbCWBitGravity|xcbCWEventMask, &values[0])
		win.depth = win.screen.RootDepth
	}
	if config.Transparent && config.OnTransparentChange != nil {
		// Only the drawn frame has an alpha surface, and it exists only where a
		// compositing manager owns the screen.
		config.OnTransparentChange(win.frameWanted)
	}
	if config.WindowMode != platform.WindowTitled {
		motifHints, atomErr := api.atom(connection, "_MOTIF_WM_HINTS")
		if atomErr != nil {
			win.close()
			return nil, atomErr
		}
		hints := [5]uint32{2, 0, 0, 0, 0}
		api.changeProperty(connection, xcbPropertyReplace, win.id, motifHints, motifHints, 32, uint32(len(hints)), unsafe.Pointer(&hints[0]))
	}
	{
		win.moveResizeAtom, err = api.atom(connection, "_NET_WM_MOVERESIZE")
		if err == nil {
			err = win.openFrame()
		}
		if err != nil {
			win.close()
			return nil, err
		}
		if config.WindowMode == platform.WindowCustomTitlebar {
			win.installActions(config.Actions)
		}
	}
	if config.OnMaximize != nil {
		win.maximizeHandler = config.OnMaximize
	}
	win.fullscreenHandler = config.OnFullscreen
	if config.OnMinimize != nil {
		win.wmStateAtom, err = api.atom(connection, "WM_STATE")
		if err != nil {
			win.close()
			return nil, err
		}
		win.minimizeHandler = config.OnMinimize
	}
	if config.HasOrigin && config.WindowMode != platform.WindowPanel && config.WindowMode != platform.WindowNotification {
		// The user-specified position hint: without it a window manager places the
		// window as it likes and ignores where it was created.
		const usPosition = 1
		hints := [18]uint32{usPosition, uint32(int32(x)), uint32(int32(y))}
		if config.MinWidth > 0 || config.MinHeight > 0 {
			win.minimumSize = &minimumSizeCache{normalHints: hints}
		}
		api.changeProperty(connection, xcbPropertyReplace, win.id, xcbAtomWMNormalHints, xcbAtomWMSizeHints, 32, uint32(len(hints)), unsafe.Pointer(&hints[0]))
	}
	win.updateMinimumSize(config)
	if class := wmClass(config.Class); class != nil {
		api.changeProperty(connection, xcbPropertyReplace, win.id, xcbAtomWMClass, xcbAtomString, 8, uint32(len(class)), unsafe.Pointer(&class[0]))
	}
	if icon := netWMIcon(config.Icon); len(icon) > 0 {
		if atom, err := api.atom(connection, "_NET_WM_ICON"); err == nil {
			api.changeProperty(connection, xcbPropertyReplace, win.id, atom, xcbAtomCardinal, 32, uint32(len(icon)), unsafe.Pointer(&icon[0]))
		}
	}
	win.setIdentity(config.Title)
	if config.WindowMode == platform.WindowTitled || config.WindowMode == platform.WindowFrameless || config.WindowMode == platform.WindowCustomTitlebar {
		win.userTimeAtom, err = api.atom(connection, "_NET_WM_USER_TIME")
		if err != nil {
			win.close()
			return nil, err
		}
		win.setUserTime(application.lastUserTime)
	}
	win.wmProtocols, err = api.atom(connection, "WM_PROTOCOLS")
	if err != nil {
		win.close()
		return nil, err
	}
	win.wmDelete, err = api.atom(connection, "WM_DELETE_WINDOW")
	if err != nil {
		win.close()
		return nil, err
	}
	win.closeAtom, err = api.atom(connection, "VIVA_CLOSE_WINDOW")
	if err != nil {
		win.close()
		return nil, err
	}
	win.commandAtom, err = api.atom(connection, "VIVA_COMMAND")
	if err != nil {
		win.close()
		return nil, err
	}
	if config.WindowMode == platform.WindowPanel || config.WindowMode == platform.WindowNotification {
		if err := win.markPanel(config, x, y); err != nil {
			win.close()
			return nil, err
		}
	}
	if config.Waker != nil && config.OnRedraw != nil {
		win.redrawAtom, err = api.atom(connection, "VIVA_REDRAW")
		if err != nil {
			win.close()
			return nil, err
		}
	}
	if config.TextInput != nil || config.DynamicTextInput {
		win.caretAtom, err = api.atom(connection, "VIVA_CARET_BLINK")
		if err != nil {
			win.close()
			return nil, err
		}
	}
	protocols := append([]uint32{win.wmDelete}, win.openSync()...)
	api.changeProperty(connection, xcbPropertyReplace, win.id, win.wmProtocols, xcbAtomAtom, 32, uint32(len(protocols)), unsafe.Pointer(&protocols[0]))
	if config.OnFileDrop != nil {
		if err := win.setupFileDrop(); err != nil {
			win.close()
			return nil, err
		}
	}
	if win.preview {
		if err := win.markPreview(); err != nil {
			win.close()
			return nil, fmt.Errorf("%w: %v", platform.ErrDragPreviewUnsupported, err)
		}
	}
	if config.Maximized && config.WindowMode != platform.WindowPanel && config.WindowMode != platform.WindowPreview && win.frame.stateAtom != 0 {
		win.requestInitialMaximized()
	}
	api.mapWindow(connection, win.id)
	if api.flush(connection) <= 0 || api.connectionHasError(connection) != 0 {
		win.close()
		return nil, fmt.Errorf("linux: create X window")
	}
	return win, nil
}

func (win *window) postRedraw() {
	// The frame clock posts this from a timer goroutine. xcb_flush on that
	// thread polls the X socket and reads whatever the server already wrote,
	// including this message's own echo, into libxcb's queue. The event loop
	// is blocked in poll on that same socket and does not wake, so an
	// animation with no other X event never paints again. The pipe is polled
	// beside the socket; the loop runs the redraw from the flag.
	if win.application != nil && win.application.loopWakeReady.Load() {
		win.redrawAsked.Store(true)
		win.application.notifyLoop()
		return
	}
	win.postClientMessage(win.redrawAtom, 0)
}

func (win *window) postCaretBlink(generation uint32) {
	win.postClientMessage(win.caretAtom, generation)
}

func (win *window) postClientMessage(atom, value uint32) {
	win.mu.Lock()
	defer win.mu.Unlock()
	if win.connection == 0 || atom == 0 {
		return
	}
	event := xcbClientEvent{
		ResponseType: xcbClientMessage,
		Format:       32,
		Window:       win.id,
		Type:         atom,
	}
	binary.LittleEndian.PutUint32(event.Data[:4], value)
	win.api.sendEvent(win.connection, 0, win.id, 0, (*byte)(unsafe.Pointer(&event)))
	win.api.flush(win.connection)
	if win.application != nil {
		win.application.notifyLoop()
	}
}

func (win *window) postClientSize(width, height uint32) {
	win.mu.Lock()
	defer win.mu.Unlock()
	if win.connection == 0 || win.commandAtom == 0 {
		return
	}
	event := xcbClientEvent{
		ResponseType: xcbClientMessage,
		Format:       32,
		Window:       win.id,
		Type:         win.commandAtom,
	}
	binary.LittleEndian.PutUint32(event.Data[0:4], commandSetSize)
	binary.LittleEndian.PutUint32(event.Data[4:8], width)
	binary.LittleEndian.PutUint32(event.Data[8:12], height)
	win.api.sendEvent(win.connection, 0, win.id, 0, (*byte)(unsafe.Pointer(&event)))
	win.api.flush(win.connection)
	if win.application != nil {
		win.application.notifyLoop()
	}
}

func (win *window) postClientPosition(x, y int32) {
	win.mu.Lock()
	defer win.mu.Unlock()
	if win.connection == 0 || win.commandAtom == 0 {
		return
	}
	event := xcbClientEvent{
		ResponseType: xcbClientMessage,
		Format:       32,
		Window:       win.id,
		Type:         win.commandAtom,
	}
	binary.LittleEndian.PutUint32(event.Data[0:4], commandSetPosition)
	binary.LittleEndian.PutUint32(event.Data[4:8], uint32(x))
	binary.LittleEndian.PutUint32(event.Data[8:12], uint32(y))
	win.api.sendEvent(win.connection, 0, win.id, 0, (*byte)(unsafe.Pointer(&event)))
	win.api.flush(win.connection)
	if win.application != nil {
		win.application.notifyLoop()
	}
}

func (win *window) postClientMoveResize(direction uint32) {
	win.mu.Lock()
	defer win.mu.Unlock()
	if win.connection == 0 || win.commandAtom == 0 {
		return
	}
	event := xcbClientEvent{
		ResponseType: xcbClientMessage,
		Format:       32,
		Window:       win.id,
		Type:         win.commandAtom,
	}
	binary.LittleEndian.PutUint32(event.Data[0:4], commandBeginMoveResize)
	binary.LittleEndian.PutUint32(event.Data[4:8], direction)
	win.api.sendEvent(win.connection, 0, win.id, 0, (*byte)(unsafe.Pointer(&event)))
	win.api.flush(win.connection)
	if win.application != nil {
		win.application.notifyLoop()
	}
}

func (win *window) close() {
	win.mu.Lock()
	defer win.mu.Unlock()
	// A drag out is over with the window that owned it, and a target still
	// waiting has nothing left to ask.
	win.source = xdndSource{}
	if win.tracker != nil {
		win.tracker.close()
		win.tracker = nil
	}
	win.themed.close()
	win.themed = nil
	win.xcursor.close()
	win.xcursor = nil
	if win.connection != 0 {
		win.closeSync()
		win.closeFrame()
		if win.cursor != 0 {
			win.api.freeCursor(win.connection, win.cursor)
			win.cursor = 0
		}
		if win.id != 0 {
			win.api.destroyWindow(win.connection, win.id)
			win.api.flush(win.connection)
		}
		win.api.disconnect(win.connection)
		win.connection = 0
	}
	if win.api != nil {
		win.api = nil
	}
}

// refreshModifierKeys re-reads the bit each held key sets under the keymap the
// server just installed.
func (state *linuxWindowState) refreshModifierKeys() {
	tracker := state.router.modifierKeys
	if tracker == nil || state.win == nil {
		return
	}
	for scancode := range tracker.down {
		if scancode > 255 {
			continue
		}
		key := state.win.keymap.key(uint8(scancode))
		keysym := state.win.keymap.modifierKeysym(uint8(scancode), 0)
		tracker.down[scancode] = modifierBit(keysym, key)
		if keysym == keysymLevel3 {
			tracker.level3[scancode] = true
		} else {
			delete(tracker.level3, scancode)
		}
	}
}

// releaseHeldKeys tells a terminal that the keys it saw go down have come up,
// so losing focus leaves no key stuck.
func (state *linuxWindowState) releaseHeldKeys() error {
	router := state.router
	if router.modifierKeys == nil || len(router.modifierKeys.down) == 0 {
		return nil
	}
	scancodes := make([]uint32, 0, len(router.modifierKeys.down))
	for scancode := range router.modifierKeys.down {
		scancodes = append(scancodes, scancode)
	}
	return state.releaseScancodes(scancodes)
}

// releaseScancodes tells a terminal that asked for key releases that these keys
// came up, in scan order, each carrying the modifier bits the keys still held
// leave set. The keys need not be tracked anymore: one that came up while
// another window or a grab held the keyboard left no event here, and its
// release is synthesized from the drop retain reported.
func (state *linuxWindowState) releaseScancodes(scancodes []uint32) error {
	router := state.router
	if router.modifierKeys == nil || !router.wantsKeyReleases() || len(scancodes) == 0 || state.win == nil {
		return nil
	}
	slices.Sort(scancodes)
	// The first event carries every bit the keyboard still holds: the keys that
	// stay tracked, and the ones being released here, which retain already
	// dropped but whose class the keymap still names.
	var modifiers input.Modifiers
	for _, bit := range router.modifierKeys.down {
		modifiers |= bit
	}
	for _, scancode := range scancodes {
		if scancode > 255 {
			continue
		}
		if _, held := router.modifierKeys.down[scancode]; held {
			continue
		}
		key := state.win.keymap.key(uint8(scancode))
		modifiers |= modifierBit(state.win.keymap.modifierKeysym(uint8(scancode), 0), key)
	}
	for _, scancode := range scancodes {
		if scancode > 255 {
			continue
		}
		key := state.win.keymap.key(uint8(scancode))
		keysym := state.win.keymap.modifierKeysym(uint8(scancode), 0)
		modifiers = router.releaseModifiers(modifiers, key, keysym, scancode)
		keyEvent := platform.KeyEvent{
			Key:       key,
			Code:      scancode,
			Modifiers: modifiers,
		}
		if err := router.deliverRelease(keyEvent); err != nil {
			return err
		}
	}
	return nil
}

// keyReleased handles a key coming up. X reports an autorepeating key as a
// release and a press at the same instant, which is not a release, so the next
// event is read first: when it is that press, nothing is sent anywhere. The
// event is kept for the loop to handle next. It tells the input method and
// reports whether the key is really up, for a terminal that wants releases.
func (state *linuxWindowState) keyReleased(release *xcbInputEvent) bool {
	ime := state.router.ime
	wanted := state.router.wantsKeyReleases() || state.router.wantsModifierTap(state.win.keymap.key(release.Detail))
	if (ime == nil || !ime.active) && !wanted {
		// No delivery path runs for this release; forget the key here so it
		// cannot linger as held when a terminal takes over.
		state.router.modifierKeys.release(uint32(release.Detail))
		return false
	}
	if next := state.readEvent(); next != nil {
		state.holdEvents(next)
		if (*xcbGenericEvent)(next).ResponseType&0x7f == xcbKeyPress {
			press := (*xcbInputEvent)(next)
			if press.Detail == release.Detail && press.Time == release.Time {
				return false
			}
		}
	}
	if ime != nil && ime.active {
		ime.release(&state.win.keymap, release)
	}
	if !wanted {
		// The input method took this release; release() is not called for it.
		state.router.modifierKeys.release(uint32(release.Detail))
	}
	return wanted
}
