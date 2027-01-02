//go:build darwin

// Package darwin implements the native macOS application and Metal backend.
package darwin

/*
#cgo darwin LDFLAGS: -framework Cocoa -framework CoreGraphics -framework CoreText -framework IOSurface -framework Metal -framework QuartzCore
#include <stdlib.h>
#include "native.h"
#include "web_darwin.h"
*/
import "C"

import (
	"fmt"
	"math"
	"runtime/cgo"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/input"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
	"github.com/vivaui/viva/text"
)

type Color = platform.Color
type Config = platform.Config
type TextLabel = platform.TextLabel
type PointerEventKind = platform.PointerEventKind
type PointerEvent = platform.PointerEvent
type Size = platform.Size
type KeyEvent = platform.KeyEvent
type AccessibilityNode = platform.AccessibilityNode
type Frame = platform.Frame
type PointerHandler = platform.PointerHandler
type ResizeHandler = platform.ResizeHandler
type KeyHandler = platform.KeyHandler
type ShortcutHandler = platform.ShortcutHandler
type ScrollEvent = platform.ScrollEvent
type ScrollHandler = platform.ScrollHandler
type FileDropEvent = platform.FileDropEvent
type FileDropHandler = platform.FileDropHandler
type FileDropPhase = platform.FileDropPhase

const FileDropDrop = platform.FileDropDrop

type WindowMode = platform.WindowMode
type CloseRequestHandler = platform.CloseRequestHandler
type TextInput = platform.TextInput
type TextInputUpdate = platform.TextInputUpdate
type TextState = platform.TextState
type TextEventKind = platform.TextEventKind
type TextCommand = platform.TextCommand
type TextEvent = platform.TextEvent
type TextHandler = platform.TextHandler

const (
	PointerDown                     = platform.PointerDown
	PointerMove                     = platform.PointerMove
	PointerUp                       = platform.PointerUp
	PointerExit                     = platform.PointerExit
	PointerCancel                   = platform.PointerCancel
	WindowTitled                    = platform.WindowTitled
	WindowFrameless                 = platform.WindowFrameless
	WindowCustomTitlebar            = platform.WindowCustomTitlebar
	WindowPanel                     = platform.WindowPanel
	WindowPreview                   = platform.WindowPreview
	TextInsert                      = platform.TextInsert
	TextSetMarked                   = platform.TextSetMarked
	TextUnmark                      = platform.TextUnmark
	TextCommandEvent                = platform.TextCommandEvent
	TextSetSelection                = platform.TextSetSelection
	TextPaste                       = platform.TextPaste
	TextPasteNoText                 = platform.TextPasteNoText
	TextCancelComposition           = platform.TextCancelComposition
	TextDeleteBackward              = platform.TextDeleteBackward
	TextDeleteForward               = platform.TextDeleteForward
	TextMoveLeft                    = platform.TextMoveLeft
	TextMoveRight                   = platform.TextMoveRight
	TextMoveLeftAndModifySelection  = platform.TextMoveLeftAndModifySelection
	TextMoveRightAndModifySelection = platform.TextMoveRightAndModifySelection
	TextInsertNewline               = platform.TextInsertNewline
	TextInsertTab                   = platform.TextInsertTab
	TextInsertLineBreak             = platform.TextInsertLineBreak
	TextUndo                        = platform.TextUndo
	TextRedo                        = platform.TextRedo
)

func EditorState(editor *text.Editor) TextState {
	return platform.EditorState(editor)
}

func (window *nativeWindow) SetFullscreen(fullscreen bool) error {
	if window == nil || window.closed.Load() {
		return fmt.Errorf("darwin: window is closed")
	}
	value := C.int(0)
	if fullscreen {
		value = 1
	}
	status := C.viva_application_set_fullscreen(window.token, value)
	if status < 0 {
		return platform.ErrFullscreenUnsupported
	}
	if status == 0 {
		return fmt.Errorf("darwin: fullscreen window is unavailable")
	}
	return nil
}

// SetTitle changes the NSWindow's title on the main thread.
func (window *nativeWindow) SetTitle(title string) error {
	if window == nil || window.closed.Load() {
		return fmt.Errorf("darwin: window is closed")
	}
	value := C.CString(title)
	defer C.free(unsafe.Pointer(value))
	if C.viva_application_set_title(window.token, value) == 0 {
		return fmt.Errorf("darwin: window is unavailable")
	}
	return nil
}

func (window *nativeWindow) Minimize() error {
	if window == nil || window.closed.Load() {
		return fmt.Errorf("darwin: window is closed")
	}
	status := C.viva_application_minimize_window(window.token)
	if status < 0 {
		return fmt.Errorf("darwin: window cannot be minimized")
	}
	if status == 0 {
		return fmt.Errorf("darwin: window is unavailable")
	}
	return nil
}

func (window *nativeWindow) SetDocumentIdentity(path string, edited bool) error {
	if window == nil || window.closed.Load() {
		return fmt.Errorf("darwin: window is closed")
	}
	value := C.CString(path)
	defer C.free(unsafe.Pointer(value))
	if C.viva_application_set_document_identity(window.token, value, C.int(boolInt(edited))) == 0 {
		return fmt.Errorf("darwin: window is unavailable")
	}
	return nil
}

func (window *nativeWindow) Fullscreen() bool {
	return window != nil && !window.closed.Load() && C.viva_application_fullscreen(window.token) != 0
}

func (window *nativeWindow) SetAlwaysOnTop(enabled bool) error {
	if window == nil || window.closed.Load() {
		return fmt.Errorf("darwin: window is closed")
	}
	value := C.int(0)
	if enabled {
		value = 1
	}
	switch C.viva_application_set_always_on_top(window.token, value) {
	case 1:
		return nil
	case -1:
		return platform.ErrAlwaysOnTopUnsupported
	default:
		return fmt.Errorf("darwin: always-on-top window is unavailable")
	}
}

type runState struct {
	application    *nativeApplication
	window         *nativeWindow
	callbackHandle cgo.Handle
	onClosed       func()
	waker          *platform.Waker
	closed         bool
	pointerHandler PointerHandler
	// takeTextMenu is the runtime's text menu for the press just delivered.
	takeTextMenu        func() (platform.TextMenuRequest, bool)
	pressAt             func(x, y float32) platform.PressKind
	resizeHandler       ResizeHandler
	frameHandler        platform.FrameChangeHandler
	minimizeHandler     platform.MinimizeHandler
	visibilityHandler   platform.VisibilityHandler
	fullscreenHandler   func(bool)
	windowBorderColor   func() platform.Color
	windowChrome        *platform.WindowChrome
	trafficLightsHidden bool
	transparency        platform.WindowTransparency
	transparencyChanged func(bool)
	lastBorderColor     platform.Color
	borderColorSet      bool
	borderVisible       bool
	// windowBlur is the application's blur radius callback; blurSet and
	// lastBlur remember the radius the window server already has, and
	// blurUnavailable stops asking after the private symbols were not found.
	windowBlur        func() int
	blurSet           bool
	blurUnavailable   bool
	lastBlur          int
	customTitlebar    bool
	fullscreen        bool
	onReopen          func()
	onActivate        func()
	keyHandler        KeyHandler
	focusLostHandler  platform.FocusLostHandler
	deactivateHandler platform.DeactivateHandler
	accessibility     platform.AccessibilityHandler
	// nodes is the accessibility tree last presented, for turning the UTF-16
	// ranges AppKit sends back into code points. It is the application's slice,
	// valid on the thread that presents it.
	nodes           []platform.AccessibilityNode
	shortcutHandler ShortcutHandler
	scrollHandler   ScrollHandler
	dropHandler     FileDropHandler
	redrawHandler   platform.RedrawHandler
	// textRedrawHandler repaints after a native text event, without running the
	// application's OnWake; see platform.Config.OnTextRedraw.
	textRedrawHandler platform.RedrawHandler
	// appRedrawHandler repaints after an application callback the adapter ran
	// without a wake of its own; see platform.Config.OnAppRedraw.
	appRedrawHandler platform.RedrawHandler
	// framePresented tells the runtime a frame it handed over is on the screen,
	// so a present-paced frame clock asks for the next one only then.
	framePresented    func()
	idle              platform.IdleHeap
	closeHandler      CloseRequestHandler
	textHandler       TextHandler
	textState         TextState
	textInput         TextInput
	textInputActive   bool
	textInputRevision uint64
	textEventRedraw   bool
	textComposition   *nativeTextComposition
	// web hosts the pages of the window when the application asked for any.
	web            *webState
	webReady       func()
	rectangleData  []C.viva_rectangle
	rectangleClips []C.viva_clip
	// devices decides how many times this window may make its Metal resources
	// again when the renderer loses them.
	devices platform.DeviceRecovery
	// cpu draws the window when the machine has no Metal device (see cpu.go).
	cpu *cpuWindow
	// rebuildNextFrame says the window's instance buffers are empty because its
	// resources were made again, so the next frame sends the whole scene.
	rebuildNextFrame bool
	err              error
}

type nativeApplication struct {
	windows  int
	firstErr error
}

type nativeWindow struct {
	token        unsafe.Pointer
	closed       atomic.Bool
	mode         WindowMode
	decorationMu sync.Mutex
	decoration   *decorationRequest
}

type decorationRequest struct {
	done func(error)
}

func (window *nativeWindow) finishDecoration(request *decorationRequest, err error) {
	window.decorationMu.Lock()
	pending := window.decoration
	if request != nil && pending != request {
		window.decorationMu.Unlock()
		return
	}
	window.decoration = nil
	var done func(error)
	if pending != nil {
		done, pending.done = pending.done, nil
	}
	window.decorationMu.Unlock()
	if done != nil {
		done(err)
	}
}

func (window *nativeWindow) Close() {
	if window != nil && !window.closed.Swap(true) {
		C.viva_application_close_window(window.token)
	}
}

// Hide and Show post to the event loop like Close, and do nothing for a window
// that is closing.
func (window *nativeWindow) Hide() {
	if window != nil && !window.closed.Load() {
		C.viva_application_hide_window(window.token)
	}
}

func (window *nativeWindow) Show() {
	if window != nil && !window.closed.Load() {
		C.viva_application_show_window(window.token)
	}
}

// Frame is the content area in screen coordinates.
func (window *nativeWindow) Frame() (gfx.Rect, bool) {
	if window == nil || window.closed.Load() {
		return gfx.Rect{}, false
	}
	var out [4]C.double
	if C.viva_application_window_frame(window.token, &out[0]) == 0 {
		return gfx.Rect{}, false
	}
	return gfx.Rect{X: float32(out[0]), Y: float32(out[1]), Width: float32(out[2]), Height: float32(out[3])}, true
}

// MoveTo puts the top-left of the content area at origin. It runs on the
// event-loop thread, where window callbacks are.
func (window *nativeWindow) MoveTo(origin gfx.Point) {
	if window != nil && !window.closed.Load() {
		C.viva_application_move_window(window.token, C.double(origin.X), C.double(origin.Y))
	}
}

func (state *runState) setTextInput(input *TextInput) {
	state.textInputRevision++
	keepComposition := state.textComposition != nil && input != nil && input.State.TentativeComposition && state.textInputKeepsComposition(input)
	if input == nil {
		state.textHandler = nil
		state.textState = TextState{}
		state.textInput = TextInput{}
		state.textInputActive = false
		state.textComposition = nil
		return
	}
	state.textHandler = input.OnEvent
	state.textState = input.State
	state.textInput = *input
	state.textInputActive = true
	if !input.State.TentativeComposition {
		state.textComposition = nil
	} else if state.textComposition == nil {
		state.textComposition = &nativeTextComposition{}
	} else if !keepComposition {
		state.textComposition.epoch++
		state.textComposition.pending = false
	}
}

func (state *runState) textInputAlreadyUpdated(input *TextInput) bool {
	return state.textEventRedraw && input != nil && state.textInputActive &&
		sameTextInputPresentation(state.textInput, *input)
}

// textInputKeepsComposition reports whether next is the same focused editor
// with the text state the application already acknowledged. A field that grows
// a row, scrolls or moves under the pointer keeps what the input method is
// composing; another field, another kind of editor, or text and selection
// rewritten from outside replaces the editor and ends the composition.
func (state *runState) textInputKeepsComposition(next *TextInput) bool {
	return state.textInputActive && next != nil &&
		state.textInput.Target == next.Target &&
		state.textInput.Multiline == next.Multiline && state.textInput.Secure == next.Secure &&
		state.textInput.Terminal == next.Terminal && state.textInput.Placed == next.Placed &&
		state.textInput.PointerPlacement == next.PointerPlacement &&
		state.textInput.DisableIME == next.DisableIME &&
		state.textState == next.State.WithoutRedraw()
}

func sameTextInputPresentation(left, right TextInput) bool {
	return left.Target == right.Target && left.X == right.X && left.Y == right.Y &&
		left.Width == right.Width && left.Height == right.Height &&
		left.FontSize == right.FontSize && left.Weight == right.Weight && left.Face == right.Face && left.FontGeneration == right.FontGeneration &&
		left.Alignment == right.Alignment && left.Layer == right.Layer && left.Multiline == right.Multiline && left.Secure == right.Secure &&
		left.Terminal == right.Terminal && left.Placed == right.Placed && left.PointerPlacement == right.PointerPlacement &&
		left.HideNativeOverlays == right.HideNativeOverlays &&
		left.CaretX == right.CaretX && left.CaretY == right.CaretY && left.CaretWidth == right.CaretWidth && left.CaretHeight == right.CaretHeight &&
		left.MonoFace == right.MonoFace && left.CellWidth == right.CellWidth && left.Baseline == right.Baseline &&
		left.AltSendsEscape == right.AltSendsEscape && left.KeyReleases == right.KeyReleases && left.DisableIME == right.DisableIME &&
		left.NavigationKeys == right.NavigationKeys && left.EnterRouting == right.EnterRouting && left.Color == right.Color &&
		left.CopyOverride == right.CopyOverride && left.CopyRectangular == right.CopyRectangular &&
		left.State == right.State
}

// onlyMoved reports whether next is the same terminal editor as previous but
// somewhere else: the cursor moved while nothing about the text did.
func onlyMoved(previous, next TextInput) bool {
	if !previous.Terminal || !next.Terminal {
		return false
	}
	previous.X, previous.Y, previous.Width, previous.Height = next.X, next.Y, next.Width, next.Height
	return sameTextInputPresentation(previous, next)
}

// SupportsDragPreview marks an adapter whose windows can be a drag preview.
func (application *nativeApplication) SupportsDragPreview() {}

func (application *nativeApplication) OpenWindow(config Config) (platform.Window, error) {
	watermark, err := platform.NormalizeWatermark(config.Watermark)
	if err != nil {
		return nil, err
	}
	config.Watermark = watermark
	watermarkText := C.CString(config.Watermark.Text)
	defer C.free(unsafe.Pointer(watermarkText))
	watermarkFamily := C.CString(config.Watermark.FontFamily)
	defer C.free(unsafe.Pointer(watermarkFamily))
	title := C.CString(config.Title)
	defer C.free(unsafe.Pointer(title))

	if err := validateTextInput(config.TextInput); err != nil {
		return nil, err
	}

	var shaderMemory unsafe.Pointer
	var rectangleMemory, clipMemory unsafe.Pointer
	mode := config.Renderer.Resolve()
	needsShaderLibrary := mode != platform.RendererCPU && needsSceneShader(config)
	if needsShaderLibrary {
		shaderMemory = C.CBytes(sceneShaderLibrary)
		defer C.free(shaderMemory)
	}
	labelStaging, err := makeNativeTextLabels(config.TextLabels)
	if err != nil {
		return nil, err
	}
	defer labelStaging.free()
	if len(config.Rectangles) > 0 {
		rectangleSize := C.size_t(unsafe.Sizeof(C.viva_rectangle{}))
		rectangleMemory = C.malloc(C.size_t(len(config.Rectangles)) * rectangleSize)
		if rectangleMemory == nil {
			return nil, fmt.Errorf("darwin: failed to allocate rectangle staging memory")
		}
		defer C.free(rectangleMemory)

		nativeRectangles := unsafe.Slice((*C.viva_rectangle)(rectangleMemory), len(config.Rectangles))
		for index, rectangle := range config.Rectangles {
			nativeRectangles[index] = makeNativeRectangle(rectangle)
		}

		clipSize := C.size_t(unsafe.Sizeof(C.viva_clip{}))
		clipMemory = C.malloc(C.size_t(len(config.Rectangles)) * clipSize)
		if clipMemory == nil {
			return nil, fmt.Errorf("darwin: failed to allocate rectangle clip staging memory")
		}
		defer C.free(clipMemory)
		nativeClips := unsafe.Slice((*C.viva_clip)(clipMemory), len(config.Rectangles))
		for index, rectangle := range config.Rectangles {
			nativeClips[index] = makeNativeClip(rectangle)
		}
	}

	state := &runState{application: application, onClosed: config.OnClosed, waker: config.Waker, closeHandler: config.OnCloseRequest, pressAt: config.PressAt,
		frameHandler: config.OnFrameChange, minimizeHandler: config.OnMinimize, visibilityHandler: config.OnVisibility, fullscreenHandler: config.OnFullscreen,
		windowBorderColor: config.WindowBorderColor, customTitlebar: config.WindowMode == platform.WindowCustomTitlebar,
		windowBlur: config.WindowBlur, onReopen: config.OnReopen, onActivate: config.OnActivate}
	if state.customTitlebar && config.WindowChrome != nil {
		state.windowChrome = config.WindowChrome
		state.trafficLightsHidden = config.WindowChrome.HideControls
	}
	state.transparency = config.DynamicTransparency()
	if state.transparency.Enabled() {
		state.transparencyChanged = config.OnTransparentChange
		config.ClearColor = state.transparency.Clear()
	}
	state.pointerHandler = config.OnPointer
	state.takeTextMenu = config.TakeTextMenu
	state.resizeHandler = config.OnResize
	state.keyHandler = config.OnKey
	state.focusLostHandler = config.OnFocusLost
	state.deactivateHandler = config.OnDeactivate
	state.accessibility, state.nodes = config.OnAccessibility, config.Accessibility
	state.shortcutHandler = config.OnShortcut
	state.scrollHandler = config.OnScroll
	state.dropHandler = config.OnFileDrop
	state.redrawHandler = config.OnRedraw
	state.textRedrawHandler = config.TextRedraw()
	state.appRedrawHandler = config.AppRedraw()
	state.framePresented = config.FramePresented
	if config.TextInput != nil {
		state.setTextInput(config.TextInput)
	}
	state.callbackHandle = cgo.NewHandle(state)
	if config.Web != nil {
		state.web = newWebState(state, config.Web, config.NativeViews)
		state.webReady = config.Web.Ready
	}

	shaderLength := 0
	if needsShaderLibrary {
		shaderLength = len(sceneShaderLibrary)
	}

	var nativeText C.viva_text_input_config
	var textMemory unsafe.Pointer
	if config.TextInput != nil {
		textMemory = textBytes(config.TextInput.State.Value)
		if textMemory != nil {
			defer C.free(textMemory)
		}
		nativeText = makeNativeTextInput(*config.TextInput, textMemory)
	}

	accessibilityMemory := makeNativeAccessibility(config.Accessibility)
	if accessibilityMemory != nil {
		defer freeAccessibility(accessibilityMemory)
	}

	if config.Waker != nil && config.OnRedraw != nil {
		config.Waker.Bind(func() { C.viva_request_redraw(C.uintptr_t(state.callbackHandle)) })
	}
	token := C.viva_application_open_window(C.viva_window_config{
		force_cpu:                 C.int(boolInt(mode == platform.RendererCPU)),
		require_gpu:               C.int(boolInt(mode == platform.RendererGPU)),
		title:                     title,
		watermark:                 nativeWatermark(config.Watermark, watermarkText, watermarkFamily),
		width:                     C.int(config.Width),
		height:                    C.int(config.Height),
		min_width:                 C.int(config.MinWidth),
		min_height:                C.int(config.MinHeight),
		clear_red:                 C.double(config.ClearColor.Red),
		clear_green:               C.double(config.ClearColor.Green),
		clear_blue:                C.double(config.ClearColor.Blue),
		clear_alpha:               C.double(config.ClearColor.Alpha),
		dynamic_transparency:      C.int(boolInt(state.transparency.Enabled())),
		shader_library:            (*C.uchar)(shaderMemory),
		shader_library_length:     C.size_t(shaderLength),
		rectangles:                (*C.viva_rectangle)(rectangleMemory),
		rectangle_clips:           (*C.viva_clip)(clipMemory),
		rectangle_count:           C.size_t(len(config.Rectangles)),
		text_labels:               labelStaging.labels(),
		text_label_count:          C.size_t(labelStaging.count),
		accessibility:             accessibilityMemory,
		accessibility_count:       C.size_t(len(config.Accessibility)),
		text_input:                nativeText,
		pointer_events_enabled:    C.int(boolInt(config.OnPointer != nil)),
		resize_events_enabled:     C.int(boolInt(config.OnResize != nil)),
		frame_events_enabled:      C.int(boolInt(config.OnFrameChange != nil)),
		minimize_events_enabled:   C.int(boolInt(config.OnMinimize != nil)),
		visibility_events_enabled: C.int(boolInt(config.OnVisibility != nil)),
		key_events_enabled:        C.int(boolInt(config.OnKey != nil || config.OnShortcut != nil || config.ModifierTaps)),
		modifier_taps_enabled:     C.int(boolInt(config.ModifierTaps)),
		scroll_events_enabled:     C.int(boolInt(config.OnScroll != nil)),
		file_drop_enabled:         C.int(boolInt(config.OnFileDrop != nil)),
		redraw_events_enabled:     C.int(boolInt(config.OnRedraw != nil)),
		dynamic_text_input:        C.int(boolInt(config.DynamicTextInput)),
		window_mode:               C.int(int(config.WindowMode)),
		titlebar_height:           C.float(config.TitlebarStrip()),
		traffic_light_scale:       C.float(config.TrafficLightScale),
		hide_traffic_lights:       C.int(boolInt(state.trafficLightsHidden)),
		close_intercept_enabled:   C.int(boolInt(config.OnCloseRequest != nil)),
		callback_handle:           C.uintptr_t(state.callbackHandle),
		has_anchor:                C.int(boolInt(config.HasAnchor)),
		anchor_x:                  C.float(config.Anchor.X),
		anchor_y:                  C.float(config.Anchor.Y),
		anchor_width:              C.float(config.Anchor.Width),
		anchor_height:             C.float(config.Anchor.Height),
		has_origin:                C.int(boolInt(config.HasOrigin)),
		origin_x:                  C.float(config.Origin.X),
		origin_y:                  C.float(config.Origin.Y),
	})
	if token == nil {
		if config.Waker != nil && config.OnRedraw != nil {
			config.Waker.Unbind()
		}
		if !state.closed {
			state.callbackHandle.Delete()
		}
		return nil, nativeStatusError(C.viva_application_last_status())
	}
	application.windows++
	if (config.Transparent || state.transparency.Enabled()) && config.OnTransparentChange != nil {
		// The Metal layer and the window turn non-opaque for any clear alpha below one.
		config.OnTransparentChange(config.ClearColor.Alpha < 1)
	}
	setApplicationIcon(config.Icon)
	if config.SetFrameInterval != nil {
		// Metal's nextDrawable blocks once both drawables are in flight, so the
		// display paces the frames; the runtime needs no interval of its own.
		config.SetFrameInterval(0)
	}
	if state.web != nil {
		state.web.token = token
		if state.webReady != nil {
			C.viva_web_ready_later(C.uintptr_t(state.callbackHandle))
		}
	}
	state.window = &nativeWindow{token: token, mode: config.WindowMode}
	state.idle.Painted() // the frame the window opened with
	if view := C.viva_application_window_view(token); view != nil {
		if err := state.presentWindowChrome(view); err != nil {
			C.viva_application_close_window(token)
			state.closed = true
			return nil, err
		}
		var logicalWidth, logicalHeight, viewScale C.double
		if C.viva_view_cpu_geometry(view, &logicalWidth, &logicalHeight, &viewScale) == 1 {
			// The window has no Metal device and is drawn by the CPU renderer.
			scale := float32(viewScale)
			deviceWidth := int(math.Ceil(float64(logicalWidth) * float64(viewScale)))
			deviceHeight := int(math.Ceil(float64(logicalHeight) * float64(viewScale)))
			cpu, err := newCPUWindow(view, config.ClearColor, config.Rectangles, config.TextLabels, scale, deviceWidth, deviceHeight)
			if err == nil {
				err = cpu.refreshOverlay(view, scale)
			}
			if err == nil {
				err = cpu.present(view)
			}
			if err != nil {
				cpu.close()
				C.viva_application_close_window(token)
				state.closed = true
				return nil, err
			}
			state.cpu = cpu
		}
		// The application painted its first frame before this window existed,
		// when the display scale was unknown. Report the size and scale the
		// window really has now, with the CPU renderer ready if this window uses
		// one, so the repaint lands on the display's pixel grid.
		C.viva_view_report_size(view)
	}
	return state.window, nil
}

func nativeStatusError(status C.int) error {
	switch status {
	case 0:
		return nil
	case 1:
		return fmt.Errorf("darwin: Metal is unavailable: %w", platform.ErrNoGraphics)
	case 2:
		return fmt.Errorf("darwin: failed to create Metal command queue")
	case 3:
		return fmt.Errorf("darwin: failed to load precompiled Metal shader library")
	case 4:
		return fmt.Errorf("darwin: failed to create rectangle render pipeline")
	case 5:
		return fmt.Errorf("darwin: failed to create rectangle instance buffer")
	case 6:
		return fmt.Errorf("darwin: failed to create text render pipeline")
	case 7:
		return fmt.Errorf("darwin: failed to create initial text texture")
	case 8:
		return fmt.Errorf("darwin: application loop is already running")
	case C.VIVA_APPLICATION_NOT_MAIN_THREAD:
		return fmt.Errorf("darwin: start the application on the process main thread by calling runtime.LockOSThread in an init function in package main")
	default:
		return fmt.Errorf("darwin: native application failed with status %d", status)
	}
}

// AppKit copies the snapshot synchronously. Keep the records, aligned
// selection rectangles and NUL-terminated UTF-8 in one native allocation.
// Even empty strings have a non-nil address, as they did with C.CString.
func makeNativeAccessibility(nodes []AccessibilityNode) *C.viva_accessibility_node {
	if len(nodes) == 0 {
		return nil
	}
	const nodeSize = int(unsafe.Sizeof(C.viva_accessibility_node{}))
	const rectSize = int(unsafe.Sizeof(C.viva_accessibility_rect{}))
	bytes := accessibilitySize(0, len(nodes), nodeSize)
	rectStart := bytes
	for i := range nodes {
		if selection := nodes[i].TextSelection; selection != nil {
			bytes = accessibilitySize(bytes, len(selection.Bounds), rectSize)
		}
	}
	textStart := bytes
	bytes = accessibilitySize(bytes, len(nodes), 4) // string terminators
	for i := range nodes {
		n := &nodes[i]
		bytes = accessibilitySize(bytes, len(n.Label), 1)
		bytes = accessibilitySize(bytes, len(n.Value), 1)
		bytes = accessibilitySize(bytes, len(n.Hint), 1)
		bytes = accessibilitySize(bytes, len(invalidHintSuffix(n)), 1)
		bytes = accessibilitySize(bytes, len(n.Description), 1)
	}
	memory := C.malloc(C.size_t(bytes))
	native := unsafe.Slice((*C.viva_accessibility_node)(memory), len(nodes))
	rects := unsafe.Slice((*C.viva_accessibility_rect)(unsafe.Add(memory, rectStart)), (textStart-rectStart)/rectSize)
	text := unsafe.Slice((*byte)(unsafe.Add(memory, textStart)), bytes-textStart)
	put := func(value, suffix string) *C.char {
		start := (*C.char)(unsafe.Pointer(&text[0]))
		n := copy(text, value)
		n += copy(text[n:], suffix)
		text[n] = 0
		text = text[n+1:]
		return start
	}
	for index := range nodes {
		node := &nodes[index]
		label := put(node.Label, "")
		value := put(node.Value, "")
		suffix := invalidHintSuffix(node)
		hint := put(node.Hint, suffix)
		description := put(node.Description, "")
		selectionStart, selectionEnd, textLength := nativeSelection(*node)
		var selectionBounds *C.viva_accessibility_rect
		selectionBoundsCount := 0
		if node.TextSelection != nil && len(node.TextSelection.Bounds) > 0 {
			selectionBoundsCount = len(node.TextSelection.Bounds)
			bounds := rects[:selectionBoundsCount]
			rects = rects[selectionBoundsCount:]
			for row, rect := range node.TextSelection.Bounds {
				bounds[row] = C.viva_accessibility_rect{
					x: C.float(rect.X), y: C.float(rect.Y), width: C.float(rect.Width), height: C.float(rect.Height),
				}
			}
			selectionBounds = &bounds[0]
		}
		native[index] = C.viva_accessibility_node{
			role:         C.uint8_t(node.Role),
			x:            C.float(node.X),
			y:            C.float(node.Y),
			width:        C.float(node.Width),
			height:       C.float(node.Height),
			label:        label,
			label_length: C.size_t(len(node.Label)),
			value:        value,
			value_length: C.size_t(len(node.Value)),
			hint:         hint,
			hint_length:  C.size_t(len(node.Hint) + len(suffix)),
			focused:      C.int(boolInt(node.Focused)),
			disabled:     C.int(boolInt(node.Disabled)),
			checked:      C.int(boolInt(node.Checked)),
			mixed:        C.int(boolInt(node.Mixed)),
			selected:     C.int(boolInt(node.Selected)),
			expanded:     C.int(boolInt(node.Expanded)),
			multiline:    C.int(boolInt(node.Multiline)),
			read_only:    C.int(boolInt(node.ReadOnly)),
			secure:       C.int(boolInt(node.Secure)),

			id:                     C.uint64_t(node.ID.Bits()),
			focusable:              C.int(boolInt(node.Focusable)),
			expandable:             C.int(boolInt(node.Expandable)),
			description:            description,
			description_length:     C.size_t(len(node.Description)),
			level:                  C.int(node.Level),
			pos_in_set:             C.int(node.PosInSet),
			set_size:               C.int(node.SetSize),
			live:                   C.int(node.Live),
			range_set:              C.int(boolInt(node.Range.Set)),
			range_now:              C.double(node.Range.Now),
			range_min:              C.double(node.Range.Min),
			range_max:              C.double(node.Range.Max),
			range_step:             C.double(node.Range.Step),
			selection_valid:        C.int(boolInt(node.Selection.Valid)),
			selection_start:        C.int(selectionStart),
			selection_end:          C.int(selectionEnd),
			text_length:            C.int(textLength),
			selection_bounds:       selectionBounds,
			selection_bounds_count: C.size_t(selectionBoundsCount),
			sort_direction:         C.int(node.Sort),
		}
	}
	return &native[0]
}

func accessibilitySize(bytes, count, size int) int {
	if count > (math.MaxInt-bytes)/size {
		panic("darwin: accessibility snapshot too large")
	}
	return bytes + count*size
}

// AppKit has no invalid-form property. Append the state to the help text.
func invalidHintSuffix(node *AccessibilityNode) string {
	if !node.Invalid {
		return ""
	}
	if node.Hint == "" {
		return "Invalid entry"
	}
	return ". Invalid entry"
}

// nativeSelection is a node's selection in the UTF-16 units AppKit counts text
// in, and the length of its text in the same.
func nativeSelection(node AccessibilityNode) (start, end, length int) {
	if !node.Selection.Valid {
		return 0, 0, 0
	}
	// Accessibility uses a negative offset for the end, while the input
	// service clamps it to zero. A byte count is an upper bound on runes.
	start, end = int(node.Selection.Start), int(node.Selection.End)
	if start < 0 {
		start = len(node.Value)
	}
	if end < 0 {
		end = len(node.Value)
	}
	start, end, length, _ = nativeOffsets(node.Value, text.Range{Start: start, End: end}, text.Range{Start: len(node.Value)})
	return start, end, length
}

func freeAccessibility(memory *C.viva_accessibility_node) {
	C.free(unsafe.Pointer(memory))
}

// native.h's VIVA_RUN_* bits. Keep these values in step with that enum.
const (
	runItalic    = 1
	runUnderline = 2
	runStrike    = 4
	runLigatures = 8
)

// textRunFlags is the native flag word of one fixed-pitch run.
func textRunFlags(run gfx.TextRun) uint32 {
	var flags uint32
	if run.Italic {
		flags |= runItalic
	}
	if run.Underline {
		flags |= runUnderline
	}
	if run.Strike {
		flags |= runStrike
	}
	if run.Ligatures {
		flags |= runLigatures
	}
	return flags
}

// labelStaging is the C memory one batch of labels is packed into: one block
// holding the label structs, then their runs, then their text and uploaded
// pixels. A frame with N labels used to make up to 3N separate C allocations
// and a Go copy of every string; it now makes one. The native side copies
// what it keeps before the call returns, so the block is freed right after.
type labelStaging struct {
	memory unsafe.Pointer
	count  int
}

func (staging labelStaging) labels() *C.viva_text_label {
	return (*C.viva_text_label)(staging.memory)
}

func (staging labelStaging) free() {
	if staging.memory != nil {
		C.free(staging.memory)
	}
}

// stageLabel checks one label and reports what packing it takes: whether it
// is drawn at all, how many bytes of its pixels make up the picture (the slice
// may run longer), and whether those are copied this time. Both passes of
// makeNativeTextLabels ask it, so the first need not keep a record per label.
func stageLabel(index int, label *TextLabel) (drawn bool, bitmap int, upload bool, err error) {
	hasBitmap := len(label.Bitmap) > 0
	texture := label.TextureID != 0
	if label.Width <= 0 || label.Height <= 0 || !hasBitmap && !texture && label.FontSize <= 0 {
		return false, 0, false, nil
	}
	if len(label.Runs) > 0 && label.CellWidth <= 0 {
		return false, 0, false, fmt.Errorf("darwin: text label %d has runs but no cell width", index)
	}
	if hasBitmap {
		if label.BitmapWidth <= 0 || label.BitmapHeight <= 0 || label.BitmapStride < label.BitmapWidth*4 {
			return false, 0, false, fmt.Errorf("darwin: bitmap label %d has invalid dimensions", index)
		}
		bitmap = (label.BitmapHeight-1)*label.BitmapStride + label.BitmapWidth*4
		if bitmap < 0 || len(label.Bitmap) < bitmap {
			return false, 0, false, fmt.Errorf("darwin: bitmap label %d has a short payload", index)
		}
		upload = label.BitmapUpload
	}
	if texture && (label.TextureHandle == 0 || label.TextureWidth <= 0 || label.TextureHeight <= 0) {
		return false, 0, false, fmt.Errorf("darwin: texture label %d has invalid dimensions", index)
	}
	return true, bitmap, upload, nil
}

func makeNativeTextLabels(labels []TextLabel) (labelStaging, error) {
	if len(labels) == 0 {
		return labelStaging{}, nil
	}
	syncMonoFamilies()

	// First pass: validate, and size the block.
	valid, runs, bytes := 0, 0, 0
	for index := range labels {
		label := &labels[index]
		drawn, bitmap, upload, err := stageLabel(index, label)
		if err != nil {
			return labelStaging{}, err
		}
		if !drawn {
			continue
		}
		content, _ := platform.ValidLabelText(label.Value, label.Runs)
		valid++
		runs += len(label.Runs)
		bytes += len(content)
		if upload {
			bytes += bitmap
		}
	}
	if valid == 0 {
		return labelStaging{}, nil
	}
	labelSize := int(unsafe.Sizeof(C.viva_text_label{}))
	runSize := int(unsafe.Sizeof(C.viva_text_run{}))
	runOffset := valid * labelSize
	byteOffset := runOffset + runs*runSize
	memory := C.malloc(C.size_t(byteOffset + bytes))
	if memory == nil {
		return labelStaging{}, fmt.Errorf("darwin: failed to allocate text label staging memory")
	}
	native := unsafe.Slice((*C.viva_text_label)(memory), valid)
	var packedRuns []C.viva_text_run
	if runs > 0 {
		packedRuns = unsafe.Slice((*C.viva_text_run)(unsafe.Add(memory, runOffset)), runs)
	}
	block := unsafe.Slice((*byte)(memory), byteOffset+bytes)[byteOffset:]

	// Second pass: pack.
	validCount := 0
	for index := range labels {
		label := &labels[index]
		drawn, bitmapLength, upload, _ := stageLabel(index, label)
		if !drawn {
			continue
		}
		bitmap := len(label.Bitmap) > 0
		texture := label.TextureID != 0
		content, runBytes := platform.ValidLabelText(label.Value, label.Runs)
		var value unsafe.Pointer
		if content != "" {
			value = unsafe.Pointer(&block[0])
			block = block[copy(block, content):]
		}
		var runs *C.viva_text_run
		if len(label.Runs) > 0 {
			packed := packedRuns[:len(label.Runs)]
			packedRuns = packedRuns[len(label.Runs):]
			for at, run := range label.Runs {
				bytes := run.Bytes
				if runBytes != nil {
					bytes = runBytes[at]
				}
				packed[at] = C.viva_text_run{
					column: C.uint32_t(max(run.Column, 0)),
					bytes:  C.uint32_t(max(bytes, 0)),
					cells:  C.uint32_t(max(run.Cells, 0)),
					flags:  C.uint32_t(textRunFlags(run)),
					weight: C.float(run.Weight),
					red:    C.float(run.Color.Red),
					green:  C.float(run.Color.Green),
					blue:   C.float(run.Color.Blue),
					alpha:  C.float(run.Color.Alpha),
				}
			}
			runs = &packed[0]
		}
		var flags C.uint32_t
		if label.Mono || len(label.Runs) > 0 {
			flags |= C.VIVA_LABEL_MONO
		}
		if label.Italic && !label.Mono && len(label.Runs) == 0 {
			flags |= C.VIVA_LABEL_ITALIC
		}
		if label.TabularNums && !label.Mono && len(label.Runs) == 0 {
			flags |= C.VIVA_LABEL_TABULAR
		}
		if label.Clipped {
			flags |= C.VIVA_LABEL_CLIPPED
		}
		var bitmapMemory unsafe.Pointer
		if bitmap {
			if upload {
				bitmapMemory = unsafe.Pointer(&block[0])
				block = block[copy(block, label.Bitmap[:bitmapLength]):]
			}
			flags |= C.VIVA_LABEL_BITMAP
		}
		if texture {
			flags |= C.VIVA_LABEL_TEXTURE
		}
		native[validCount] = C.viva_text_label{
			utf8:            (*C.uchar)(value),
			utf8_length:     C.size_t(len(content)),
			x:               C.float(label.X),
			y:               C.float(label.Y),
			width:           C.float(label.Width),
			height:          C.float(label.Height),
			font_size:       C.float(label.FontSize),
			font_weight:     C.float(label.Weight),
			red:             C.float(label.Color.Red),
			green:           C.float(label.Color.Green),
			blue:            C.float(label.Color.Blue),
			alpha:           C.float(label.Color.Alpha),
			layer:           C.uint16_t(label.Layer),
			mono_face:       C.uint16_t(label.MonoFace),
			face:            C.uint16_t(label.Face),
			runs:            runs,
			run_count:       C.size_t(len(label.Runs)),
			cell_width:      C.float(label.CellWidth),
			baseline:        C.float(label.Baseline),
			flags:           flags,
			bitmap:          (*C.uchar)(bitmapMemory),
			bitmap_length:   C.size_t(bitmapLength),
			bitmap_width:    C.uint32_t(max(label.BitmapWidth, 0)),
			bitmap_height:   C.uint32_t(max(label.BitmapHeight, 0)),
			bitmap_stride:   C.uint32_t(max(label.BitmapStride, 0)),
			bitmap_id:       C.uint64_t(label.BitmapID),
			bitmap_version:  C.uint32_t(label.BitmapVersion),
			image_radius:    C.float(label.ImageRadius),
			image_fade:      C.float(label.ImageFade),
			bitmap_upload:   C.uint32_t(boolInt(label.BitmapUpload)),
			clip_x:          C.float(label.Clip.X),
			clip_y:          C.float(label.Clip.Y),
			clip_width:      C.float(label.Clip.Width),
			clip_height:     C.float(label.Clip.Height),
			origin_x:        C.float(label.OriginX),
			origin_y:        C.float(label.OriginY),
			font_generation: C.uint32_t(label.FontGeneration),
			shapes_before:   C.uint32_t(label.ShapesBefore),
			texture_handle:  C.uint64_t(label.TextureHandle),
			texture_id:      C.uint64_t(label.TextureID),
			texture_version: C.uint32_t(label.TextureVersion),
			texture_width:   C.uint32_t(max(label.TextureWidth, 0)),
			texture_height:  C.uint32_t(max(label.TextureHeight, 0)),
		}
		if label.HasQuad {
			// The corners and their colours decide where the label's picture
			// lands; an all-zero quad is the axis-aligned box (see native.h).
			for corner, point := range label.Quad {
				native[validCount].quad[corner*2] = C.float(point.X)
				native[validCount].quad[corner*2+1] = C.float(point.Y)
			}
			for corner, tint := range label.Tint {
				native[validCount].tint[corner*4] = C.float(tint.Red)
				native[validCount].tint[corner*4+1] = C.float(tint.Green)
				native[validCount].tint[corner*4+2] = C.float(tint.Blue)
				native[validCount].tint[corner*4+3] = C.float(tint.Alpha)
			}
		} else if label.HasImageTint {
			native[validCount].flags |= C.VIVA_LABEL_IMAGE_TINT
			native[validCount].tint[0] = C.float(label.ImageTint.Red)
			native[validCount].tint[1] = C.float(label.ImageTint.Green)
			native[validCount].tint[2] = C.float(label.ImageTint.Blue)
			native[validCount].tint[3] = C.float(label.ImageTint.Alpha)
		}
		validCount++
	}
	return labelStaging{memory: memory, count: validCount}, nil
}

func validateTextInput(input *TextInput) error {
	if input == nil {
		return nil
	}
	if input.Width <= 0 || input.Height <= 0 || input.FontSize <= 0 {
		return fmt.Errorf("darwin: text input dimensions and font size must be positive")
	}
	if input.OnEvent == nil {
		return fmt.Errorf("darwin: text input handler is required")
	}
	return validateTextState(input.State)
}

func needsSceneShader(config Config) bool {
	return len(config.Rectangles) > 0 || len(config.TextLabels) > 0 ||
		config.OnPointer != nil || config.OnResize != nil ||
		config.OnKey != nil || config.OnShortcut != nil || config.OnRedraw != nil || config.TextInput != nil ||
		config.DynamicTextInput
}

func validateTextState(state TextState) error {
	runeCount := state.RuneCount()
	if !validTextRange(state.Selection, runeCount) {
		return fmt.Errorf("darwin: invalid text selection %+v for %d runes", state.Selection, runeCount)
	}
	if state.Composing && !validTextRange(state.Composition, runeCount) {
		return fmt.Errorf("darwin: invalid text composition %+v for %d runes", state.Composition, runeCount)
	}
	return nil
}

func validTextRange(value text.Range, length int) bool {
	return value.Start >= 0 && value.End >= value.Start && value.End <= length
}

func makeNativeTextInput(input TextInput, value unsafe.Pointer) C.viva_text_input_config {
	syncMonoFamilies()
	selectedStart, selectedEnd, markedStart, markedEnd := inputOffsets(input.State)
	return C.viva_text_input_config{
		utf8:                  (*C.uchar)(value),
		utf8_length:           C.size_t(len(input.State.Value)),
		copy_override:         C.int(boolInt(input.CopyOverride)),
		x:                     C.float(input.X),
		y:                     C.float(input.Y),
		width:                 C.float(input.Width),
		height:                C.float(input.Height),
		font_size:             C.float(input.FontSize),
		font_weight:           C.float(input.Weight),
		alignment:             C.int(input.Alignment),
		red:                   C.float(input.Color.Red),
		green:                 C.float(input.Color.Green),
		blue:                  C.float(input.Color.Blue),
		alpha:                 C.float(input.Color.Alpha),
		selected_start:        C.size_t(selectedStart),
		selected_length:       C.size_t(selectedEnd - selectedStart),
		marked_start:          C.size_t(markedStart),
		marked_length:         C.size_t(markedEnd - markedStart),
		has_marked_text:       C.int(boolInt(input.State.Composing)),
		tentative_composition: C.int(boolInt(input.State.TentativeComposition)),
		multiline:             C.int(boolInt(input.Multiline)),
		secure:                C.int(boolInt(input.Secure)),
		terminal:              C.int(boolInt(input.Terminal)),
		hide_native_overlays:  C.int(boolInt(input.HideNativeOverlays)),
		pointer_placement:     C.int(boolInt(input.PointerPlacement)),
		mono_face:             C.int(input.MonoFace),
		face:                  C.int(input.Face),
		cell_width:            C.float(input.CellWidth),
		baseline:              C.float(input.Baseline),
		alt_sends_escape:      C.int(boolInt(input.AltSendsEscape)),
		key_releases:          C.int(boolInt(input.KeyReleases)),
		disable_ime:           C.int(boolInt(input.DisableIME)),
		navigation_keys:       C.int(boolInt(input.NavigationKeys)),
		enter_routing:         C.int(boolInt(input.EnterRouting)),
		placed:                C.int(boolInt(input.Placed)),
		layer:                 C.uint16_t(input.Layer),
		caret_x:               C.float(input.CaretX),
		caret_y:               C.float(input.CaretY),
		caret_width:           C.float(input.CaretWidth),
		caret_height:          C.float(input.CaretHeight),
		enabled:               1,
	}
}

func nativeTextInputRowKeyIsRaw(placed, composing bool, key int, command bool) bool {
	return C.viva_text_input_row_key_is_raw(
		C.int(boolInt(placed)), C.int(boolInt(composing)), C.int(key), C.int(boolInt(command)),
	) != 0
}

func nativeTextInputNavigationKeyIsRaw(navigationKeys, composing bool, key int) bool {
	return C.viva_text_input_navigation_key_is_raw(
		C.int(boolInt(navigationKeys)), C.int(boolInt(composing)), C.int(key),
	) != 0
}

func nativeTextInputShouldInterpretKey(enabled, multiline, composing bool, key int) bool {
	return C.viva_text_input_should_interpret_key(
		C.int(boolInt(enabled)), C.int(boolInt(multiline)), C.int(boolInt(composing)), C.int(key),
	) != 0
}

func nativeTextInputShouldInterpretKeyEx(enabled, multiline, composing, enterRouting bool, key int) bool {
	return C.viva_text_input_should_interpret_key_ex(
		C.int(boolInt(enabled)), C.int(boolInt(multiline)), C.int(boolInt(composing)), C.int(boolInt(enterRouting)), C.int(key),
	) != 0
}

func textBytes(value string) unsafe.Pointer {
	if value == "" {
		return nil
	}
	return C.CBytes([]byte(value))
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

// fragmentBlendsPremultiplied reports whether the named Metal fragment function
// outputs premultiplied colors and so needs a One source blend factor.
func fragmentBlendsPremultiplied(name string) bool {
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))
	return C.viva_fragment_blends_premultiplied(cName) != 0
}

func nativeCaretShouldBlink(enabled bool, selectedLength int, composing, terminal, hideNativeOverlays bool) bool {
	return C.viva_text_input_caret_should_blink(
		C.int(boolInt(enabled)),
		C.size_t(selectedLength),
		C.int(boolInt(composing)),
		C.int(boolInt(terminal)),
		C.int(boolInt(hideNativeOverlays)),
	) != 0
}

// nativeTerminalKeyRoutesRaw reports whether a key typed into a terminal goes
// to the application as a raw key event rather than to the text system.
func nativeTerminalKeyRoutesRaw(composing, namedKey, control, command, alt, altSendsEscape bool) bool {
	return C.viva_terminal_key_routes_raw(
		C.int(boolInt(composing)), C.int(boolInt(namedKey)), C.int(boolInt(control)), C.int(boolInt(command)),
		C.int(boolInt(alt)), C.int(boolInt(altSendsEscape)),
	) != 0
}

// nativeTerminalKeyCode names the key a character stands for in a terminal, or
// KeyUnknown for characters that are text.
func nativeTerminalKeyCode(character uint16) input.Key {
	return input.Key(C.viva_terminal_key_code(C.ushort(character)))
}

type compositeCommand struct {
	Layer    uint16
	Kind     uint16
	First    uint32
	Count    uint32
	Clipped  bool
	Clip     scene.Rect
	Sequence uint32
}

func planComposite(rectangles []render.Rectangle, labels []TextLabel) ([]compositeCommand, error) {
	nativeRectangles := make([]C.viva_rectangle, len(rectangles))
	nativeClips := make([]C.viva_clip, len(rectangles))
	for index, rectangle := range rectangles {
		nativeRectangles[index] = C.viva_rectangle{reserved0: C.float(rectangle.Layer)}
		// The clip fields are sent as they are, so it is the native plan that
		// ignores a Clip on an instance that is not Clipped.
		nativeClips[index] = C.viva_clip{
			x: C.float(rectangle.Clip.X), y: C.float(rectangle.Clip.Y),
			width: C.float(rectangle.Clip.Width), height: C.float(rectangle.Clip.Height),
			clipped: C.uint32_t(boolInt(rectangle.Clipped)),
		}
	}
	textLayers := make([]C.uint16_t, len(labels))
	textShapesBefore := make([]C.uint32_t, len(labels))
	for index, label := range labels {
		textLayers[index] = C.uint16_t(label.Layer)
		textShapesBefore[index] = C.uint32_t(label.ShapesBefore)
	}
	nativeCommands := make([]C.viva_composite_command, len(rectangles)+len(labels))
	var rectanglePointer *C.viva_rectangle
	var clipPointer *C.viva_clip
	if len(nativeRectangles) > 0 {
		rectanglePointer = &nativeRectangles[0]
		clipPointer = &nativeClips[0]
	}
	var textPointer *C.uint16_t
	if len(textLayers) > 0 {
		textPointer = &textLayers[0]
	}
	var shapesBeforePointer *C.uint32_t
	if len(textShapesBefore) > 0 {
		shapesBeforePointer = &textShapesBefore[0]
	}
	var commandPointer *C.viva_composite_command
	if len(nativeCommands) > 0 {
		commandPointer = &nativeCommands[0]
	}
	var count C.size_t
	status := C.viva_plan_composite(
		rectanglePointer,
		clipPointer,
		C.size_t(len(nativeRectangles)),
		textPointer,
		shapesBeforePointer,
		C.size_t(len(textLayers)),
		commandPointer,
		C.size_t(len(nativeCommands)),
		&count,
	)
	if status != 0 {
		return nil, fmt.Errorf("darwin: failed to plan composite commands with status %d", status)
	}
	commands := make([]compositeCommand, int(count))
	for index := range commands {
		commands[index] = compositeCommand{
			Layer:    uint16(nativeCommands[index].layer),
			Kind:     uint16(nativeCommands[index].kind),
			First:    uint32(nativeCommands[index].first),
			Count:    uint32(nativeCommands[index].count),
			Sequence: uint32(nativeCommands[index].sequence),
		}
		if nativeCommands[index].clipped != 0 {
			commands[index].Clipped = true
			commands[index].Clip = scene.Rect{
				X:      float32(nativeCommands[index].clip_x),
				Y:      float32(nativeCommands[index].clip_y),
				Width:  float32(nativeCommands[index].clip_width),
				Height: float32(nativeCommands[index].clip_height),
			}
		}
	}
	return commands, nil
}

func compositeABI() (rectangleSize, rectangleLayerOffset, textSize, textLayerOffset, commandSize uintptr) {
	return unsafe.Sizeof(C.viva_rectangle{}),
		unsafe.Offsetof(C.viva_rectangle{}.reserved0),
		unsafe.Sizeof(C.viva_text_label{}),
		unsafe.Offsetof(C.viva_text_label{}.layer),
		unsafe.Sizeof(C.viva_composite_command{})
}

// labelABI reports the layout of the label structures shared with native code.
func labelABI() (labelSize, runsOffset, runSize uintptr) {
	return unsafe.Sizeof(C.viva_text_label{}),
		unsafe.Offsetof(C.viva_text_label{}.runs),
		unsafe.Sizeof(C.viva_text_run{})
}

// labelQuadABI reports where the quad and tint arrays sit in the label
// structure shared with native code.
func labelQuadABI() (quadOffset, tintOffset uintptr) {
	return unsafe.Offsetof(C.viva_text_label{}.quad),
		unsafe.Offsetof(C.viva_text_label{}.tint)
}

// labelTextureRebuilds is how many label textures have been drawn since the
// process started; a test reads it before and after an update.
func labelTextureRebuilds() uint64 {
	return uint64(C.viva_label_texture_rebuild_count)
}

// rectangleCapacity is the instance slots the renderer's rectangle buffers
// need for count instances, given the slots they already hold.
func rectangleCapacity(capacity, count uintptr) uintptr {
	return uintptr(C.viva_rectangle_capacity(C.size_t(capacity), C.size_t(count)))
}

// planLabelReuse runs the native plan that decides which old label texture each
// new label takes over: source[i] is the old index or -1.
func planLabelReuse(old, next []uint64) ([]int64, error) {
	source := make([]int64, len(next))
	var oldPointer, nextPointer *C.uint64_t
	var sourcePointer *C.int64_t
	if len(old) > 0 {
		oldPointer = (*C.uint64_t)(unsafe.Pointer(&old[0]))
	}
	if len(next) > 0 {
		nextPointer = (*C.uint64_t)(unsafe.Pointer(&next[0]))
		sourcePointer = (*C.int64_t)(unsafe.Pointer(&source[0]))
	}
	if status := C.viva_plan_label_reuse(oldPointer, C.size_t(len(old)), nextPointer, C.size_t(len(next)), sourcePointer); status != 0 {
		return nil, fmt.Errorf("darwin: label reuse planning failed with status %d", status)
	}
	return source, nil
}
