//go:build darwin || windows || linux

package app

import (
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/frametrace"
	"github.com/vivaui/viva/internal/platform"
)

// RunCanvas presents a retained canvas and blocks until the native window
// closes. When config.Paint is set the canvas is repainted on window resizes
// and pointer interactions; otherwise the initial canvas stays unchanged.
// On macOS, call runtime.LockOSThread in an init function in package main and
// start the native canvas from main to satisfy AppKit's main-thread requirement.
func RunCanvas(config Config, canvas *gfx.Canvas) error {
	if runtime.GOOS != "windows" {
		config.CaptureMenuKeys = nil
	}
	attendFaults()
	normalized, err := config.normalize()
	if err != nil {
		return err
	}
	// RunCanvas returns no Window to call Show on, so a hidden start would
	// never reach the screen; StartHidden is for Application.OpenWindow.
	normalized.StartHidden = false
	if normalized.Watermark.Text != "" && !Supports(CapabilityWindowWatermark) {
		reportUnsupportedWatermark()
	}
	if runner == nil {
		// A reload worker opens no window: it binds no Delivery and ends none.
		if handled, err := runReloadWorkerIfEnabled(normalized, canvas); handled {
			return err
		}
	}
	normalized.attachDelivery()
	defer normalized.closeDelivery()
	if runner != nil {
		return runner(normalized, canvas)
	}
	if canvas == nil {
		canvas = &gfx.Canvas{}
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := checkNativeApplicationThread(); err != nil {
		return err
	}
	// The window opens once the first frame is laid out: what its graphics
	// need is made meanwhile.
	defer prepareNativeGraphics()()
	canvas.SetReduceMotion(nativeReduceMotion())
	canvas.SetTextEngine(nativeTextEngine())
	painter, err := newPainter(canvas, &normalized)
	if err != nil {
		return err
	}
	painter.setClipboardText = func(value string) { _ = nativeSetClipboardText(value) }
	painter.clipboardReader = readNativeMenuClipboard
	painter.enableTextMenu(nativeTextMenus())
	painter.setCursor = nativeSetCursor
	painter.setCursorImage = nativeSetCursorImage
	native, frames := nativeWindowConfig(&normalized, painter)
	if frames != nil {
		defer frames.stop()
	}
	defer watchDesktopSettings(canvas, native.Waker)()
	return runNative(native)
}

// Give a failed menu paste the same feedback as a keyboard paste.
func readNativeMenuClipboard() (string, error) {
	value, err := nativeClipboardText()
	if err != nil {
		_ = PlaySystemSound(SoundDefault)
	}
	return value, err
}

// frameChangeHandler adapts the application's frame callback to the platform's.
func frameChangeHandler(callback func(gfx.Rect)) platform.FrameChangeHandler {
	if callback == nil {
		return nil
	}
	return platform.FrameChangeHandler(callback)
}

// minimizeHandler adapts the application's minimize callback to the platform's.
// OpenWindow always installs one, so the runtime's own state stays current.
func minimizeHandler(callback func(bool)) platform.MinimizeHandler {
	if callback == nil {
		return nil
	}
	return platform.MinimizeHandler(callback)
}

// borderColorHandler adapts the application's window border color callback to
// the platform's. It runs on the window thread with every frame.
func borderColorHandler(callback func() Color) func() platform.Color {
	if callback == nil {
		return nil
	}
	return func() platform.Color {
		color := callback()
		return platform.Color{Red: color.Red, Green: color.Green, Blue: color.Blue, Alpha: color.Alpha}
	}
}

// traceVisibility reports the window's visibility changes in its frame trace
// before handler, which may be nil; an untraced window gets handler itself.
func traceVisibility(trace *frametrace.Window, handler platform.VisibilityHandler) platform.VisibilityHandler {
	if trace == nil {
		return handler
	}
	return func(visible bool) {
		detail := "hidden"
		if visible {
			detail = "shown"
		}
		trace.Event(frametrace.Visibility, detail)
		if handler != nil {
			handler(visible)
		}
	}
}

// traceMinimize reports minimizing and restoring in the window's frame trace
// before handler, which may be nil; an untraced window gets handler itself.
func traceMinimize(trace *frametrace.Window, handler platform.MinimizeHandler) platform.MinimizeHandler {
	if trace == nil {
		return handler
	}
	return func(minimized bool) {
		detail := "restore"
		if minimized {
			detail = "minimize"
		}
		trace.Event(frametrace.Visibility, detail)
		if handler != nil {
			handler(minimized)
		}
	}
}

// traceClosed writes the window's last trace line before handler, which may be
// nil; an untraced window gets handler itself.
func traceClosed(trace *frametrace.Window, handler func()) func() {
	if trace == nil {
		return handler
	}
	return func() {
		trace.Closed()
		if handler != nil {
			handler()
		}
	}
}

// nativeWindowConfig is the window a platform adapter opens: the painter's
// initial scene, input and text state, plus the callbacks that keep it current.
// It reads no native API, so the wiring can be assembled and driven without the
// window loop's main thread. Callers have already given the canvas the
// platform's own preferences. Frames, when not nil, runs the window's
// animations and is stopped when the window closes.
func nativeWindowConfig(normalized *Config, painter *painter) (platform.Config, *frameTimer) {
	// Transitions wake the event loop through the adapter's thread-safe post
	// primitive: no reader goroutine, and no timer until something animates.
	var waker *platform.Waker
	if normalized.Invalidator != nil {
		waker = &normalized.Invalidator.waker
	}
	var frames *frameTimer
	if normalized.Paint != nil {
		if waker == nil {
			waker = &platform.Waker{}
		}
		frames = newFrameTimer(waker.WakeFor)
		painter.scheduleFrame = frames.request
		painter.noteFrameStart = frames.redrawing
		painter.inputWaker = waker
		painter.scheduleIfAnimating()
	}
	var setFrameInterval func(time.Duration)
	var framePresented func()
	if frames != nil {
		framePresented = frames.presented
		if trace := painter.trace; trace != nil {
			trace.AwaitPresent()
			framePresented = func() {
				frames.presented()
				trace.Presented()
			}
		}
		setFrameInterval = func(interval time.Duration) {
			frames.setInterval(interval)
			if waker != nil {
				waker.SetSpacing(frames.spacing())
			}
		}
	}
	normalized.Web.repaintWith(painter)
	var resizeHandler platform.ResizeHandler
	var pointerHandler platform.PointerHandler
	var keyHandler platform.KeyHandler
	var scrollHandler platform.ScrollHandler
	// A redraw without a waker is one the platform asked for.
	redrawHandler := func() (platform.Frame, error) { return painter.repaint(frametrace.System) }
	// The repaint a text event asks for: like the pointer and key handlers it
	// paints without running OnWake (see textRedrawHandler). Falls back to the
	// plain repaint until the waker, and so the visibility gate, is built.
	textRedraw := redrawHandler
	appRedrawHandler := func() (platform.Frame, error) { return painter.repaint(frametrace.Invalidate) }
	var gate *visibilityGate
	if normalized.Paint != nil || painter.controls != nil || normalized.OnResize != nil || normalized.OnFullscreen != nil {
		resizeHandler = painter.resize
	}
	if normalized.Paint != nil || normalized.OnPointer != nil || normalized.TextInput != nil {
		pointerHandler = painter.pointerEvent
	}
	if normalized.Paint != nil || normalized.OnKey != nil || normalized.OnModifierTap != nil || normalized.TextInput != nil {
		keyHandler = painter.key
	}
	if normalized.Paint != nil || normalized.OnScroll != nil {
		scrollHandler = painter.scroll
	}
	var dropHandler platform.FileDropHandler
	if normalized.OnFileDrop != nil {
		dropHandler = painter.fileDrop
	}
	if waker != nil {
		waker.SetSpacing(frameInterval)
		gate = &visibilityGate{waker: waker}
		var trace *wakeTrace
		if painter.trace != nil {
			trace = &wakeTrace{window: painter.trace, frames: frames}
		}
		redrawHandler = wakeHandler(waker, gate, normalized.wakeFunc(), painter.repaint, frames, trace, 0)
		textRedraw = textRedrawHandler(gate, painter.repaint, trace)
		// A redraw an application callback asks for reaches the handler without
		// a wake of its own: it is told apart from one the pointer's hover or a
		// timer asked for, whose reasons it would otherwise take. It drains the
		// Delivery and runs OnWake all the same: a wake it consumes is a wake
		// something was waiting for.
		appRedrawHandler = wakeHandler(waker, gate, normalized.wakeFunc(), painter.repaint, frames, trace, frametrace.Invalidate)
	}
	activateHandler := painter.activateHandler(normalized.OnActivate)
	if gate != nil {
		baseActivate := activateHandler
		activateHandler = func() {
			gate.reveal()
			baseActivate()
		}
		if pointerHandler != nil {
			pointerHandler = func(event platform.PointerEvent) (platform.Frame, error) {
				if event.Kind != platform.PointerExit && event.Kind != platform.PointerCancel {
					gate.reveal()
				}
				return painter.pointerEvent(event)
			}
		}
		if scrollHandler != nil {
			scrollHandler = func(event platform.ScrollEvent) (platform.Frame, error) {
				gate.reveal()
				return painter.scroll(event)
			}
		}
		if keyHandler != nil {
			keyHandler = func(event platform.KeyEvent) (platform.Frame, error) {
				gate.reveal()
				return painter.key(event)
			}
		}
	}
	var closeHandler platform.CloseRequestHandler
	if normalized.OnCloseRequest != nil {
		closeHandler = platform.CloseRequestHandler(normalized.OnCloseRequest)
	}
	config := platform.Config{
		Watermark:    normalized.Watermark.platform(),
		Actions:      painter.windowActions(),
		TextInput:    painter.initialTextInput(),
		TakeTextMenu: painter.textMenuTaker(),
		Title:        normalized.Title, Class: normalized.Class, Icon: normalized.Icon.platform(), Width: normalized.Width, Height: normalized.Height,
		TaskbarRelaunchName: normalized.TaskbarRelaunchName,
		MinWidth:            normalized.MinWidth, MinHeight: normalized.MinHeight,
		Origin: normalized.originPoint(), HasOrigin: normalized.Origin != nil,
		Maximized:           normalized.Maximized,
		StartHidden:         normalized.StartHidden,
		WindowMode:          platform.WindowMode(normalized.WindowMode),
		WindowMaterials:     normalized.windowMaterials(),
		Transparent:         normalized.Transparent,
		WindowTransparency:  normalized.WindowTransparency,
		OnTransparentChange: normalized.OnTransparentChange,
		WindowBlur:          blurRadius(normalized.WindowBlur),
		TitlebarHeight:      normalized.TitlebarHeight,
		TrafficLightScale:   normalized.TrafficLightScale,
		Anchor:              normalized.Anchor.rect, HasAnchor: normalized.Anchor.set,
		ClearColor: platform.Color{
			Red: normalized.ClearColor.Red, Green: normalized.ClearColor.Green,
			Blue: normalized.ClearColor.Blue, Alpha: normalized.ClearColor.Alpha,
		},
		Web:              normalized.Web.bind(),
		NativeViews:      slices.Clone(painter.lastViews),
		Rectangles:       painter.frame.Rectangles(),
		TextLabels:       painter.frame.Labels(),
		Accessibility:    painter.accessibility,
		OnResize:         resizeHandler,
		OnFrameChange:    frameChangeHandler(normalized.OnFrameChange),
		OnMinimize:       traceMinimize(painter.trace, minimizeHandler(normalized.OnMinimize)),
		OnVisibility:     traceVisibility(painter.trace, gate.handler()),
		OnMaximize:       painter.maximizeHandler(normalized.OnMaximize),
		OnFullscreen:     painter.fullscreenHandler(normalized.OnFullscreen),
		OnReopen:         normalized.onReopen,
		OnPointer:        pointerHandler,
		PressAt:          painter.pressAt,
		EdgeClaimAt:      painter.takesEdgeAt,
		MaxButtonAt:      painter.maxButtonAt,
		OnKey:            keyHandler,
		ModifierTaps:     normalized.OnModifierTap != nil,
		OnShortcut:       painter.shortcutHandler(normalized),
		CaptureMenuKeys:  normalized.CaptureMenuKeys,
		OnAccessibility:  painter.accessibilityHandler(normalized),
		OnFocusLost:      painter.focusLostHandler(),
		OnActivate:       activateHandler,
		OnDeactivate:     painter.deactivateHandler(),
		OnScroll:         scrollHandler,
		OnFileDrop:       dropHandler,
		OnRedraw:         redrawHandler,
		OnTextRedraw:     textRedraw,
		OnAppRedraw:      appRedrawHandler,
		SetFrameInterval: setFrameInterval,
		FramePresented:   framePresented,
		Waker:            waker,
		OnCloseRequest:   closeHandler,
		OnClosed:         traceClosed(painter.trace, normalized.OnClosed),
		DynamicTextInput: normalized.TextInput != nil,

		D3D11LegacyUploads: normalized.D3D11LegacyUploads,
	}
	if normalized.TextInput != nil {
		config.ReadOnlyTextFocused = func() bool {
			context, _, _ := painter.focusedTextField()
			return !context.ID.IsZero() && context.ReadOnly
		}
	}
	if painter.windowChrome != nil {
		config.WindowChrome = &painter.chrome
	}
	config.WindowBorderColor = borderColorHandler(normalized.WindowBorderColor)
	return config, frames
}

// prepareNativeWindow builds the native window for one application window. It
// runs on the window loop's main thread, which the platform preferences it
// reads require; a test owns the wiring through nativeWindowConfig instead.
// The painter is what carries out an event result the window did not receive
// from an event handler, such as an application menu action.
func prepareNativeWindow(config Config, canvas *gfx.Canvas) (platform.Config, *painter, func(), error) {
	if runtime.GOOS != "windows" {
		config.CaptureMenuKeys = nil
	}
	normalized, err := config.normalize()
	if err != nil {
		return platform.Config{}, nil, nil, err
	}
	if canvas == nil {
		canvas = &gfx.Canvas{}
	}
	var cleanupOnce sync.Once
	var frames *frameTimer
	cleanup := func() {
		cleanupOnce.Do(func() {
			if frames != nil {
				frames.stop()
			}
		})
	}
	canvas.SetReduceMotion(nativeReduceMotion())
	canvas.SetTextEngine(nativeTextEngine())
	painter, err := newPainter(canvas, &normalized)
	if err != nil {
		cleanup()
		return platform.Config{}, nil, nil, err
	}
	painter.setClipboardText = func(value string) { _ = nativeSetClipboardText(value) }
	painter.clipboardReader = readNativeMenuClipboard
	painter.enableTextMenu(nativeTextMenus())
	painter.setCursor = nativeSetCursor
	painter.setCursorImage = nativeSetCursorImage
	native, timer := nativeWindowConfig(&normalized, painter)
	frames = timer
	stopWatchingDesktop := watchDesktopSettings(canvas, native.Waker)
	return native, painter, func() { stopWatchingDesktop(); cleanup() }, nil
}
