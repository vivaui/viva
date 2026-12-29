//go:build darwin

package darwin

/*
#include <stdlib.h>
#include "native.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"runtime/cgo"
	"time"
	"unicode/utf8"
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/diag"
	"github.com/vivaui/viva/internal/input"
	"github.com/vivaui/viva/internal/platform"
	"github.com/vivaui/viva/internal/render"
	"github.com/vivaui/viva/internal/scene"
	"github.com/vivaui/viva/text"
)

// resourceError reports that the native renderer could not make a GPU
// resource: an instance buffer, a label or text-input texture, the device's
// pipelines. Metal gives a window no other sign that its device was reset,
// hung, unplugged or ran out of memory, so this is the loss: the window makes
// its resources again and the frame is sent once more. A frame the renderer
// rejects for its content is not one.
type resourceError struct{ message string }

func (err *resourceError) Error() string { return err.message }

func isResourceError(err error) bool {
	var resource *resourceError
	return errors.As(err, &resource)
}

// vivaShapedLine is how the native drawing reaches the text engine's cache: the
// shaped line for the text, retained for the caller, which releases it with
// viva_text_line_release.
//
//export vivaShapedLine
func vivaShapedLine(utf8 *C.uchar, length C.size_t, size, weight C.double) *C.viva_text_line {
	return vivaShapedLineStyle(utf8, length, size, weight, 0)
}

//export vivaShapedLineStyle
func vivaShapedLineStyle(utf8 *C.uchar, length C.size_t, size, weight C.double, italic C.int) *C.viva_text_line {
	return vivaShapedLineFace(utf8, length, size, weight, italic, 0)
}

//export vivaShapedLineFace
func vivaShapedLineFace(utf8 *C.uchar, length C.size_t, size, weight C.double, italic, face C.int) *C.viva_text_line {
	value := ""
	if length > 0 {
		value = unsafe.String((*byte)(unsafe.Pointer(utf8)), int(length))
	}
	isItalic := italic&C.VIVA_TEXT_STYLE_ITALIC != 0
	isTabular := italic&C.VIVA_TEXT_STYLE_TABULAR != 0
	return sharedTextEngine().retainedLineFace(value, float32(size), float32(weight), isItalic, isTabular, gfx.FontFace(face))
}

func splitNULStrings(raw []byte) []string {
	var out []string
	for len(raw) > 0 {
		end := 0
		for end < len(raw) && raw[end] != 0 {
			end++
		}
		if end > 0 {
			out = append(out, string(raw[:end]))
		}
		if end >= len(raw) {
			break
		}
		raw = raw[end+1:]
	}
	return out
}

//export vivaOpenFile
func vivaOpenFile(path *C.char) {
	if path != nil {
		deliverOpenFile(C.GoString(path))
	}
}

//export vivaOpenFiles
func vivaOpenFiles(paths *C.char, length C.size_t) {
	if paths == nil || length == 0 {
		return
	}
	deliverOpenFiles(splitNULStrings(C.GoBytes(unsafe.Pointer(paths), C.int(length))))
}

//export vivaPointerEvent
func vivaPointerEvent(
	handle C.uintptr_t,
	view unsafe.Pointer,
	kind C.int,
	button C.int,
	modifiers C.int,
	clickCount C.int,
	x C.double,
	y C.double,
	screenX C.double,
	screenY C.double,
) {
	state, ok := runStateFor(handle)
	if !ok {
		return
	}
	deliverPointer(state, view, PointerEvent{
		Kind:       PointerEventKind(kind),
		Button:     gfx.PointerButton(button),
		Modifiers:  input.Modifiers(modifiers),
		X:          float32(x),
		Y:          float32(y),
		ScreenX:    float32(screenX),
		ScreenY:    float32(screenY),
		ClickCount: int(clickCount),
	})
}

// deliverPointer gives the application a pointer event, and shows the frame it
// answers with. A handler that panics or fails ends the window.
func deliverPointer(state *runState, view unsafe.Pointer, event PointerEvent) {
	if state.closed || state.pointerHandler == nil {
		return
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			platform.ReportFault("darwin: native callback", recovered)
			state.err = fmt.Errorf("darwin: pointer handler panicked: %v", recovered)
			C.viva_view_close(view)
		}
	}()

	frame, err := state.pointerHandler(event)
	if err == nil {
		err = presentFrame(state, view, frame, false)
	}
	if err == nil && event.Kind == PointerDown && event.Button == gfx.PointerButtonSecondary && state.takeTextMenu != nil {
		// The press is delivered and its frame is on the screen: the system's menu for
		// a text field opens now, as AppKit's own views open theirs from the press.
		if request, ok := state.takeTextMenu(); ok {
			err = showTextMenu(state, view, request)
		}
	}
	if err != nil {
		state.err = err
		C.viva_view_close(view)
	}
}

//export vivaCPUSurfaceLost
func vivaCPUSurfaceLost(handle C.uintptr_t, view unsafe.Pointer) {
	state := cgo.Handle(handle).Value().(*runState)
	if state.cpu == nil {
		return
	}
	if err := state.cpu.surfaceLost(view); err != nil {
		state.err = err
		C.viva_view_close(view)
	}
}

//export vivaTextOverlayChanged
func vivaTextOverlayChanged(handle C.uintptr_t, view unsafe.Pointer) {
	state := cgo.Handle(handle).Value().(*runState)
	if state.cpu == nil {
		// The window is opening, or was never drawn by the CPU renderer.
		return
	}
	if err := state.cpu.overlayChanged(view); err != nil {
		state.err = err
		C.viva_view_close(view)
	}
}

//export vivaViewResized
func vivaViewResized(handle C.uintptr_t, view unsafe.Pointer, width C.double, height C.double, scale C.double, live C.int) {
	state := cgo.Handle(handle).Value().(*runState)
	defer func() {
		if recovered := recover(); recovered != nil {
			platform.ReportFault("darwin: AppKit callback", recovered)
			state.err = fmt.Errorf("darwin: resize handler panicked: %v", recovered)
			C.viva_view_close(view)
		}
	}()

	frame, err := state.resizeHandler(Size{Width: float32(width), Height: float32(height), Scale: float32(scale)})
	if err == nil {
		// A live resize presents the frame in the same Core Animation transaction
		// as the new bounds (see -[VivaMetalView beginLiveResizeRelaxation]), so
		// the window never scales the previous frame, and waiting for the frame
		// to be scheduled keeps the next AppKit step behind the frame it belongs
		// to. A window manager's geometry change is outside any such
		// transaction: nothing on screen waits for its frame, and waiting there
		// only lets a blocked drawable hold the main thread.
		err = presentFrame(state, view, frame, live != 0)
	}
	if err == nil && state.web != nil {
		state.web.layout(true) // the view's height moved the pages with it
	}
	if err != nil {
		state.err = err
		C.viva_view_close(view)
	}
}

//export vivaFrameChanged
func vivaFrameChanged(handle C.uintptr_t, view unsafe.Pointer, x, y, width, height C.double) {
	state := cgo.Handle(handle).Value().(*runState)
	if state.frameHandler == nil {
		return
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			platform.ReportFault("darwin: AppKit callback", recovered)
			state.err = fmt.Errorf("darwin: frame change handler panicked: %v", recovered)
			C.viva_view_close(view)
		}
	}()
	state.frameHandler(gfx.Rect{X: float32(x), Y: float32(y), Width: float32(width), Height: float32(height)})
}

//export vivaWindowReopenRequested
func vivaWindowReopenRequested(handle C.uintptr_t, view unsafe.Pointer) (handled C.int) {
	state := cgo.Handle(handle).Value().(*runState)
	if state.onReopen == nil {
		return 0
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			platform.ReportFault("darwin: AppKit callback", recovered)
			state.err = fmt.Errorf("darwin: reopen handler panicked: %v", recovered)
			C.viva_view_close(view)
			handled = 1
		}
	}()
	state.onReopen()
	return 1
}

//export vivaWindowMinimized
func vivaWindowMinimized(handle C.uintptr_t, view unsafe.Pointer, minimized C.int) {
	state := cgo.Handle(handle).Value().(*runState)
	if state.minimizeHandler == nil {
		return
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			platform.ReportFault("darwin: AppKit callback", recovered)
			state.err = fmt.Errorf("darwin: minimize handler panicked: %v", recovered)
			C.viva_view_close(view)
		}
	}()
	state.minimizeHandler(minimized != 0)
}

//export vivaWindowOccluded
func vivaWindowOccluded(handle C.uintptr_t, view unsafe.Pointer, visible C.int) {
	state := cgo.Handle(handle).Value().(*runState)
	if state.visibilityHandler == nil {
		return
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			platform.ReportFault("darwin: AppKit callback", recovered)
			state.err = fmt.Errorf("darwin: visibility handler panicked: %v", recovered)
			C.viva_view_close(view)
		}
	}()
	state.visibilityHandler(visible != 0)
}

//export vivaRedrawRequested
func vivaRedrawRequested(handle C.uintptr_t, view unsafe.Pointer) {
	state := cgo.Handle(handle).Value().(*runState)
	defer func() {
		if recovered := recover(); recovered != nil {
			platform.ReportFault("darwin: AppKit callback", recovered)
			state.err = fmt.Errorf("darwin: redraw handler panicked: %v", recovered)
			C.viva_view_close(view)
		}

	}()

	// A wake-up repaint is not a live resize, so the window thread need not
	// wait for the GPU to schedule it.
	frame, err := state.redrawHandler()
	if err == nil {
		err = presentFrame(state, view, frame, false)
	}
	if err != nil {
		state.err = err
		C.viva_view_close(view)
	}
}

//export vivaWindowFullscreen
func vivaWindowFullscreen(handle C.uintptr_t, view unsafe.Pointer, fullscreen C.int) {
	state := cgo.Handle(handle).Value().(*runState)
	defer func() {
		if recovered := recover(); recovered != nil {
			platform.ReportFault("darwin: AppKit fullscreen callback", recovered)
			state.err = fmt.Errorf("darwin: fullscreen callback panicked: %v", recovered)
			C.viva_view_close(view)
		}
	}()
	state.fullscreen = fullscreen != 0
	if err := state.presentWindowChrome(view); err != nil {
		state.err = err
		C.viva_view_close(view)
		return
	}
	if state.fullscreenHandler != nil {
		state.fullscreenHandler(state.fullscreen)
	}
	// The application ran: the redraw is its own, not one a wake on its way
	// asked for.
	if state.appRedrawHandler != nil {
		frame, err := state.appRedrawHandler()
		if err == nil {
			err = presentFrame(state, view, frame, false)
		}
		if err != nil {
			state.err = err
			C.viva_view_close(view)
		}
	}
}

// vivaPressAt answers what a press at a window point does (a
// platform.PressKind): whether the window moves from there.
//
//export vivaPressAt
func vivaPressAt(handle C.uintptr_t, x C.double, y C.double) C.int {
	state := cgo.Handle(handle).Value().(*runState)
	if state.pressAt == nil {
		return C.int(platform.PressClient)
	}
	return C.int(state.pressAt(float32(x), float32(y)))
}

//export vivaKeyEvent
func vivaKeyEvent(handle C.uintptr_t, view unsafe.Pointer, key C.int, modifiers C.int, repeat C.int, utf8 *C.uchar, utf8Length C.size_t) {
	deliverKey(handle, view, KeyEvent{Key: input.Key(key), Modifiers: input.Modifiers(modifiers), Repeat: repeat != 0}, utf8, utf8Length)
}

// vivaRawKeyEvent is a key of a terminal that asked for releases. flags is 1
// for a repeat and 2 for a release; code is the virtual key code plus one.
//
//export vivaRawKeyEvent
func vivaRawKeyEvent(handle C.uintptr_t, view unsafe.Pointer, key C.int, modifiers C.int, flags C.int, code C.uint, utf8 *C.uchar, utf8Length C.size_t, typed *C.uchar, typedLength C.size_t) {
	event := KeyEvent{Key: input.Key(key), Modifiers: input.Modifiers(modifiers), Repeat: flags&1 != 0, Release: flags&2 != 0, Code: uint32(code)}
	if typedLength > 0 {
		event.Typed = C.GoStringN((*C.char)(unsafe.Pointer(typed)), C.int(typedLength))
	}
	deliverKey(handle, view, event, utf8, utf8Length)
}

// runStateFor resolves a callback handle, reporting false for a handle the
// window has already released; AppKit can deliver late input callbacks while
// the window is closing.
func runStateFor(handle C.uintptr_t) (state *runState, ok bool) {
	defer func() {
		if recover() != nil {
			state, ok = nil, false
		}
	}()
	state = cgo.Handle(handle).Value().(*runState)
	return state, true
}

// vivaTerminalCells answers how many terminal cells a character occupies, for the native
// editor that lays a terminal's preedit on the grid. The table is the terminal's own, the
// one every backend uses (platform.TerminalPreeditCells).
//
//export vivaTerminalCells
func vivaTerminalCells(character C.uint32_t) C.int {
	return C.int(platform.TerminalPreeditCells(rune(character)))
}

// vivaWindowActivated reports that the window became the key window.
//
//export vivaWindowActivated
func vivaWindowActivated(handle C.uintptr_t) {
	state, ok := runStateFor(handle)
	if ok && !state.closed && state.onActivate != nil {
		state.onActivate()
	}
}

// vivaWindowDeactivated reports that the window stopped being the active window.
//
//export vivaWindowDeactivated
func vivaWindowDeactivated(handle C.uintptr_t, view unsafe.Pointer) {
	state, ok := runStateFor(handle)
	if !ok || state.closed || state.deactivateHandler == nil {
		return
	}
	frame, err := state.deactivateHandler()
	if err == nil {
		err = presentFrame(state, view, frame, false)
	}
	if err != nil {
		state.err = err
		C.viva_view_close(view)
	}
}

// vivaFocusLost reports that the window stopped being the keyboard window.
//
//export vivaFocusLost
func vivaFocusLost(handle C.uintptr_t, view unsafe.Pointer) {
	state, ok := runStateFor(handle)
	if !ok || state.closed {
		return
	}
	if state.focusLostHandler == nil {
		return
	}
	frame, err := state.focusLostHandler()
	if err == nil {
		err = presentFrame(state, view, frame, false)
	}
	if err != nil {
		state.err = err
		C.viva_view_close(view)
	}
}

// vivaAccessibilityAction carries a request from an accessibility client (VoiceOver
// pressing a button, a slider adjusted, a field's text set) to the application.
// It returns nonzero when the node took it.
//
//export vivaAccessibilityAction
func vivaAccessibilityAction(handle C.uintptr_t, view unsafe.Pointer, node C.uint64_t, action C.int, number C.double, utf8 *C.uchar, utf8Length C.size_t, start, end C.int) C.int {
	state, ok := runStateFor(handle)
	if !ok || state.closed || state.accessibility == nil {
		return 0
	}
	request := platform.AccessibilityRequest{Node: gfx.IDFromBits(uint64(node)), Number: float64(number)}
	switch action {
	case C.VIVA_AX_PRESS:
		request.Action = platform.AccessibilityPress
	case C.VIVA_AX_FOCUS:
		request.Action = platform.AccessibilityFocus
	case C.VIVA_AX_INCREMENT:
		request.Action = platform.AccessibilityIncrement
	case C.VIVA_AX_DECREMENT:
		request.Action = platform.AccessibilityDecrement
	case C.VIVA_AX_SET_NUMBER:
		request.Action = platform.AccessibilitySetNumber
	case C.VIVA_AX_SET_TEXT:
		request.Action = platform.AccessibilitySetText
		request.Text = C.GoStringN((*C.char)(unsafe.Pointer(utf8)), C.int(utf8Length))
	case C.VIVA_AX_SET_SELECTION:
		request.Action = platform.AccessibilitySetSelection
		request.Start, request.End = int32(start), int32(end)
		if index := platform.AccessibilityIndexOf(state.nodes, request.Node); index >= 0 {
			value := state.nodes[index].Value
			request.Start, request.End = int32(platform.RuneOffset(value, int(start))), int32(platform.RuneOffset(value, int(end)))
		}
	default:
		return 0
	}
	handled, err := state.accessibility(request, func(frame Frame) error {
		return presentFrame(state, view, frame, false)
	})
	if err != nil {
		state.err = err
		C.viva_view_close(view)
		return 0
	}
	if handled {
		return 1
	}
	return 0
}

func deliverKey(handle C.uintptr_t, view unsafe.Pointer, event KeyEvent, utf8 *C.uchar, utf8Length C.size_t) {
	state := cgo.Handle(handle).Value().(*runState)
	if state.keyHandler == nil {
		return
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			platform.ReportFault("darwin: AppKit callback", recovered)
			state.err = fmt.Errorf("darwin: key handler panicked: %v", recovered)
			C.viva_view_close(view)
		}
	}()

	chord := ""
	if utf8Length > 0 {
		chord = C.GoStringN((*C.char)(unsafe.Pointer(utf8)), C.int(utf8Length))
	}
	event.Text = chord
	frame, err := state.keyHandler(event)
	if err == nil {
		err = presentFrame(state, view, frame, false)
	}
	if err != nil {
		state.err = err
		C.viva_view_close(view)
	}
}

//export vivaShortcutEvent
func vivaShortcutEvent(handle C.uintptr_t, view unsafe.Pointer, key C.int, modifiers C.int, repeat C.int, utf8 *C.uchar, utf8Length C.size_t) C.int {
	state := cgo.Handle(handle).Value().(*runState)
	if state.shortcutHandler == nil || utf8Length == 0 && input.Key(key) != input.KeyEnter {
		return 0
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			platform.ReportFault("darwin: AppKit callback", recovered)
			state.err = fmt.Errorf("darwin: shortcut handler panicked: %v", recovered)
			C.viva_view_close(view)
		}
	}()
	text := ""
	if utf8Length > 0 {
		text = C.GoStringN((*C.char)(unsafe.Pointer(utf8)), C.int(utf8Length))
	}
	frame, handled, err := state.shortcutHandler(KeyEvent{
		Key: input.Key(key), Modifiers: input.Modifiers(modifiers), Repeat: repeat != 0, Text: text,
	})
	if err == nil {
		err = presentFrame(state, view, frame, false)
	}
	if err != nil {
		state.err = err
		C.viva_view_close(view)
		return 1
	}
	if handled {
		return 1
	}
	return 0
}

//export vivaScrollEvent
func vivaScrollEvent(handle C.uintptr_t, view unsafe.Pointer, deltaX C.double, deltaY C.double, x C.double, y C.double, modifiers C.int, precise C.int) {
	state := cgo.Handle(handle).Value().(*runState)
	defer func() {
		if recovered := recover(); recovered != nil {
			platform.ReportFault("darwin: AppKit callback", recovered)
			state.err = fmt.Errorf("darwin: scroll handler panicked: %v", recovered)
			C.viva_view_close(view)
		}
	}()

	frame, err := state.scrollHandler(ScrollEvent{
		Modifiers: input.Modifiers(modifiers),
		X:         float32(x),
		Y:         float32(y),
		DeltaX:    float32(deltaX),
		DeltaY:    float32(deltaY),
		Precise:   precise != 0,
	})
	if err == nil {
		err = presentFrame(state, view, frame, true)
	}
	if err != nil {
		state.err = err
		C.viva_view_close(view)
	}
}

// sanitizePinchEvent checks phase and guards Scale and Delta against non-finite
// or non-positive values so a pinch handler never sees <= 0 scale.
func sanitizePinchEvent(event gfx.PinchEvent) (gfx.PinchEvent, bool) {
	const minPinchFactor = 1e-4
	switch event.Phase {
	case gfx.PinchBegin:
		event.Scale = 1
		event.Delta = 1
		return event, true
	case gfx.PinchChange:
		if math.IsNaN(float64(event.Scale)) || math.IsInf(float64(event.Scale), 0) {
			event.Scale = 1
		} else if event.Scale < minPinchFactor {
			event.Scale = minPinchFactor
		}
		if math.IsNaN(float64(event.Delta)) || math.IsInf(float64(event.Delta), 0) {
			event.Delta = 1
		} else if event.Delta < minPinchFactor {
			event.Delta = minPinchFactor
		}
		return event, true
	case gfx.PinchEnd:
		if math.IsNaN(float64(event.Scale)) || math.IsInf(float64(event.Scale), 0) {
			event.Scale = 1
		} else if event.Scale < minPinchFactor {
			event.Scale = minPinchFactor
		}
		event.Delta = 1
		return event, true
	default:
		return gfx.PinchEvent{}, false
	}
}

// deliverPinch gives the application a pinch event and presents the frame it
// returns. A handler that panics or fails ends the window.
func deliverPinch(state *runState, view unsafe.Pointer, event gfx.PinchEvent) {
	if state == nil || state.closed || state.pinchHandler == nil {
		return
	}
	sanitized, ok := sanitizePinchEvent(event)
	if !ok {
		return
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			platform.ReportFault("darwin: AppKit callback", recovered)
			state.err = fmt.Errorf("darwin: pinch handler panicked: %v", recovered)
			C.viva_view_close(view)
		}
	}()

	frame, err := state.pinchHandler(sanitized.Phase, sanitized.X, sanitized.Y, sanitized.Scale, sanitized.Delta, input.Modifiers(sanitized.Modifiers))
	if err == nil {
		err = presentFrame(state, view, frame, true)
	}
	if err != nil {
		state.err = err
		C.viva_view_close(view)
	}
}

//export vivaPinchEvent
func vivaPinchEvent(handle C.uintptr_t, view unsafe.Pointer, phase C.int, scale C.double, delta C.double, x C.double, y C.double, modifiers C.int) {
	state, ok := runStateFor(handle)
	if !ok {
		return
	}
	deliverPinch(state, view, gfx.PinchEvent{
		Phase:     gfx.PinchPhase(phase),
		Modifiers: gfx.Modifiers(input.Modifiers(modifiers)),
		X:         float32(x),
		Y:         float32(y),
		Scale:     float32(scale),
		Delta:     float32(delta),
	})
}

//export vivaFileDropEvent
func vivaFileDropEvent(handle C.uintptr_t, view unsafe.Pointer, phase C.int, x C.double, y C.double, paths *C.char, length C.size_t) C.int {
	state := cgo.Handle(handle).Value().(*runState)
	if state.dropHandler == nil {
		return 0
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			platform.ReportFault("darwin: AppKit callback", recovered)
			state.err = fmt.Errorf("darwin: file drop handler panicked: %v", recovered)
			C.viva_view_close(view)
		}
	}()
	event := FileDropEvent{Phase: FileDropPhase(phase), X: float32(x), Y: float32(y)}
	if phase == C.int(FileDropDrop) && length > 0 {
		// The paths arrive joined by NUL, each ended by one.
		raw := C.GoBytes(unsafe.Pointer(paths), C.int(length))
		for len(raw) > 0 {
			end := 0
			for end < len(raw) && raw[end] != 0 {
				end++
			}
			if end > 0 {
				event.Paths = append(event.Paths, string(raw[:end]))
			}
			if end >= len(raw) {
				break
			}
			raw = raw[end+1:]
		}
	}
	frame, accepted, err := state.dropHandler(event)
	if err == nil {
		err = presentFrame(state, view, frame, false)
	}
	if err != nil {
		state.err = err
		C.viva_view_close(view)
		return 0
	}
	if accepted {
		return 1
	}
	return 0
}

//export vivaCloseRequested
func vivaCloseRequested(handle C.uintptr_t, view unsafe.Pointer) {
	state := cgo.Handle(handle).Value().(*runState)
	allow := func() { C.viva_view_close_confirmed(view) }
	defer func() {
		if recovered := recover(); recovered != nil {
			platform.ReportFault("darwin: AppKit callback", recovered)
			state.err = fmt.Errorf("darwin: close handler panicked: %v", recovered)
			allow()
		}
	}()

	if state.closeHandler == nil {
		allow()
		return
	}
	state.closeHandler(allow)
}

//export vivaWindowClosed
func vivaWindowClosed(handle C.uintptr_t) {
	state := cgo.Handle(handle).Value().(*runState)
	state.closed = true
	state.idle.Stop()
	if window := state.window; window != nil {
		window.closed.Store(true)
		window.finishDecoration(nil, fmt.Errorf("darwin: window closed before its decoration change completed"))
	}
	if state.web != nil {
		state.web.closeAll()
	}
	if state.waker != nil && state.redrawHandler != nil {
		state.waker.Unbind()
	}
	state.application.windows--
	if state.application.firstErr == nil && state.err != nil {
		state.application.firstErr = state.err
	}
	if state.onClosed != nil {
		state.onClosed()
	}
	state.callbackHandle.Delete()
}

// textEventPlan says what the native layer has to redo after the application
// handled one text-system event.
type textEventPlan struct {
	// update: push the new state into the native editor, which rebuilds its
	// texture and restarts the caret.
	update bool
	// render: draw a frame even if the application's repaint changed nothing,
	// because the editor's own appearance did.
	render bool
}

// planTextEvent decides how much work a text event costs. An ordinary field
// always redraws: typing, moving the caret and selecting all change what its
// editor shows. A terminal's editor shows only the composition being typed
// through an input method, so an event that leaves that as it was (plain typed
// text, which goes straight to the program, or a paste) changes nothing on
// screen. Redrawing for it would submit a frame, and rebuild a texture, per
// keystroke only to show the same picture.
func planTextEvent(terminal bool, previous, next TextState) textEventPlan {
	if !platform.TextInputPresentationChanged(terminal, previous, next) {
		return textEventPlan{}
	}
	return textEventPlan{update: true, render: true}
}

func presentFrame(state *runState, view unsafe.Pointer, frame Frame, syncRender bool) error {
	compositionChanged := false
	if state != nil {
		compositionChanged = state.updateWindowTransparency(view)
		// Before the frame, so the first translucent frame already carries the
		// blur it was painted for.
		state.applyWindowBlur()
	}
	if state != nil {
		state.idle.Painted()
	}
	err := presentFrameOnce(state, view, frame, syncRender, compositionChanged)
	if err == nil {
		if state != nil && state.framePresented != nil {
			// The frame is on the screen (or had nothing to show), so the
			// present-paced frame clock may ask for the next one.
			state.framePresented()
		}
		return nil
	}
	if !isResourceError(err) || state == nil {
		return err
	}
	err = state.recoverRenderer(view, frame, syncRender, err)
	if err == nil && state.framePresented != nil {
		state.framePresented()
	}
	return err
}

// presentCPUFrame takes a frame into the CPU renderer's scene, keeps the view's
// editor state current, and presents what changed. It never touches Metal.
func presentCPUFrame(state *runState, view unsafe.Pointer, frame Frame) error {
	if err := presentTextInput(state, view, frame.TextInput); err != nil {
		return err
	}
	if _, err := state.cpu.apply(frame); err != nil {
		return err
	}
	if frame.Accessibility != nil {
		state.nodes = frame.Accessibility
		if err := presentAccessibility(view, frame.Accessibility, frame.AccessibilityPatch); err != nil {
			return err
		}
	}
	if state.web != nil {
		state.web.frame(frame)
	}
	return state.cpu.present(view)
}

// recoverRenderer answers a frame the renderer could not make resources for: it
// makes the window's Metal resources again and sends the frame once more as a
// rebuild, because the new instance buffers are empty.
func (state *runState) recoverRenderer(view unsafe.Pointer, frame Frame, syncRender bool, cause error) error {
	if err := state.recoverResources(view, cause); err != nil {
		return err
	}
	state.rebuildNextFrame = true
	return presentFrameOnce(state, view, frame, syncRender, false)
}

func (state *runState) updateWindowTransparency(view unsafe.Pointer) bool {
	if state.window == nil || !state.transparency.Update() {
		return false
	}
	color := state.transparency.Clear()
	C.viva_view_set_clear_composition(view, C.double(color.Red), C.double(color.Green), C.double(color.Blue), C.double(color.Alpha))
	if state.cpu != nil {
		state.cpu.setClearColor(color)
	}
	if state.transparencyChanged != nil {
		state.transparencyChanged(state.transparency.Active())
	}
	return true
}

// recoverResources makes the window's Metal device, pipelines and textures
// again after the renderer failed to make one. Losses that keep arriving close
// together end the window instead of spinning; Darwin has no software
// rasterizer, so the plan that would move there is answered with the GPU again.
func (state *runState) recoverResources(view unsafe.Pointer, cause error) error {
	if plan := state.devices.Next(time.Now()); plan == platform.RecoverGiveUp {
		if diag.Enabled(diag.Error) {
			diag.Report(diag.Error, "render", "device-lost", "the graphics device was lost again and again",
				diag.String("error", cause.Error()))
		}
		return fmt.Errorf("darwin: the graphics device was lost again and again: %w", cause)
	}
	if status := C.viva_view_recover(view); status != 0 {
		if diag.Enabled(diag.Error) {
			diag.Report(diag.Error, "render", "device-recovery-failed", "the graphics device could not be made again",
				diag.String("error", cause.Error()))
		}
		return fmt.Errorf("darwin: the graphics device was lost and could not be made again: %w", cause)
	}
	if diag.Enabled(diag.Warn) {
		diag.Report(diag.Warn, "render", "device-recovered", "the graphics device was lost and made again",
			diag.Bool("software", false))
	}
	return nil
}

func presentFrameOnce(state *runState, view unsafe.Pointer, frame Frame, syncRender, compositionChanged bool) error {
	if err := state.presentWindowChrome(view); err != nil {
		return err
	}
	if state != nil && state.cpu != nil {
		return presentCPUFrame(state, view, frame)
	}
	if state != nil && state.rebuildNextFrame {
		// The window made its Metal resources again since the last frame, so
		// the instance buffers hold nothing: a partial update would be
		// rejected, and only the whole scene can be drawn.
		state.rebuildNextFrame = false
		frame.Update = render.Update{Count: len(frame.Rectangles), Rebuild: true}
	}
	if err := presentTextInput(state, view, frame.TextInput); err != nil {
		return err
	}
	if err := updateRectangles(state, view, frame.Update, frame.Rectangles, false); err != nil {
		return err
	}
	if frame.TextLabels != nil {
		if err := updateLabels(view, frame.TextLabels); err != nil {
			return err
		}
	}
	if frame.Accessibility != nil {
		if state != nil {
			state.nodes = frame.Accessibility
		}
		if err := presentAccessibility(view, frame.Accessibility, frame.AccessibilityPatch); err != nil {
			return err
		}
	}
	if state != nil && state.web != nil {
		state.web.frame(frame)
	}
	if !frame.Update.Empty() || frame.TextLabels != nil || frame.Accessibility != nil ||
		frame.TextInput.Changed || compositionChanged || state != nil && state.textEventRedraw {
		if syncRender {
			C.viva_view_render_sync(view)
		} else {
			C.viva_view_render(view)
		}
	}
	return nil
}

// windowBorder is the color of the inner stroke a custom-titlebar window draws
// and whether it draws one. Only an explicit color asks for the stroke:
// ClearColor is what the window clears to under the page, not the color of the
// page's edge, and macOS already outlines the window itself.
func (state *runState) windowBorder() (platform.Color, bool) {
	if state.windowBorderColor == nil || state.fullscreen || (state.windowChrome != nil && state.windowChrome.HideBorder) {
		return platform.Color{}, false
	}
	return state.windowBorderColor(), true
}

func (state *runState) presentWindowChrome(view unsafe.Pointer) error {
	if state == nil || !state.customTitlebar {
		return nil
	}
	if chrome := state.windowChrome; chrome != nil && state.trafficLightsHidden != chrome.HideControls {
		state.trafficLightsHidden = chrome.HideControls
		C.viva_view_hide_traffic_lights(view, C.int(boolInt(chrome.HideControls)))
	}
	color, visible := state.windowBorder()
	if state.borderColorSet && color == state.lastBorderColor && visible == state.borderVisible {
		return nil
	}
	if status := C.viva_view_set_window_border_color(
		view,
		C.double(color.Red),
		C.double(color.Green),
		C.double(color.Blue),
		C.double(color.Alpha),
		C.int(boolInt(visible)),
	); status != 0 {
		return fmt.Errorf("darwin: native window border update failed with status %d", status)
	}
	state.lastBorderColor = color
	state.borderColorSet = true
	state.borderVisible = visible
	return nil
}

func presentTextInput(state *runState, view unsafe.Pointer, update TextInputUpdate) error {
	if !update.Changed {
		return nil
	}
	if state == nil {
		return fmt.Errorf("darwin: text input update without callback state")
	}
	if update.Input != nil && (update.Input.Width <= 0 || update.Input.Height <= 0 || update.Input.FontSize <= 0) {
		update.Input = nil
	}
	if err := validateTextInput(update.Input); err != nil {
		return err
	}
	if state.textInputAlreadyUpdated(update.Input) {
		state.setTextInput(update.Input)
		return nil
	}
	if update.Input != nil && state.textInputActive && onlyMoved(state.textInput, *update.Input) {
		// A terminal's cursor moved: follow it without cancelling a composition.
		moved := *update.Input
		if status := C.viva_view_move_text_input(view, C.float(moved.X), C.float(moved.Y), C.float(moved.Width), C.float(moved.Height)); status != 0 {
			if status == 3 {
				return &resourceError{"darwin: failed to rebuild the text input texture"}
			}
			return fmt.Errorf("darwin: native text input move failed with status %d", status)
		}
		state.setTextInput(update.Input)
		return nil
	}
	settledComposition := false
	if state.sameCompositionOwner(update.Input) && state.textState.Composing && !update.Input.State.Composing {
		if err := state.deliverCompositionCancel(view, false); err != nil {
			return err
		}
		if !state.sameCompositionOwner(update.Input) {
			return nil
		}
		resolved := *update.Input
		resolved.State = state.textState
		update.Input = &resolved
		settledComposition = true
	}

	var native C.viva_text_input_config
	var memory unsafe.Pointer
	if update.Input != nil {
		memory = textBytes(update.Input.State.Value)
		if memory != nil {
			defer C.free(memory)
		}
		native = makeNativeTextInput(*update.Input, memory)
	}
	// A field that grows, scrolls or moves keeps the input method's
	// composition: the text event already installed the acknowledged state,
	// so only the place the editor and its caret occupy changed.
	keepComposition := !settledComposition && state.textInputKeepsComposition(update.Input)
	previousHandler := state.textHandler
	previousState := state.textState
	previousInput := state.textInput
	previousActive := state.textInputActive
	previousComposition := state.textComposition
	var previousCompositionState nativeTextComposition
	if previousComposition != nil {
		previousCompositionState = *previousComposition
	}
	state.setTextInput(update.Input)
	var status C.int
	if keepComposition {
		status = C.viva_view_update_text_input_keeping_composition(view, native)
	} else {
		status = C.viva_view_update_text_input(view, native)
	}
	if status != 0 {
		state.textHandler = previousHandler
		state.textState = previousState
		state.textInput = previousInput
		state.textInputActive = previousActive
		state.textComposition = previousComposition
		if previousComposition != nil {
			*previousComposition = previousCompositionState
		}
		if status == 3 {
			return &resourceError{"darwin: failed to rebuild the text input texture"}
		}
		return fmt.Errorf("darwin: native text input update failed with status %d", status)
	}
	return nil
}

//export vivaCopyText
func vivaCopyText(handle C.uintptr_t, _ unsafe.Pointer, length *C.size_t) (result *C.uchar) {
	if length == nil {
		return nil
	}
	*length = 0
	state, ok := runStateFor(handle)
	if !ok || state.closed || !state.textInputActive || !state.textInput.CopyOverride || state.textInput.Secure || state.textInput.CopyText == nil {
		return nil
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			platform.ReportFault("darwin: clipboard callback", recovered)
			result = nil
			*length = 0
		}
	}()
	before, revision := state.textState, state.textInputRevision
	value := state.textInput.CopyText()
	if value == "" || !utf8.ValidString(value) || state.closed || !state.textInputActive ||
		state.textState != before || state.textInputRevision != revision {
		return nil
	}
	memory := C.malloc(C.size_t(len(value)))
	if memory == nil {
		return nil
	}
	copy(unsafe.Slice((*byte)(memory), len(value)), value)
	*length = C.size_t(len(value))
	return (*C.uchar)(memory)
}

//export vivaCanCut
func vivaCanCut(handle C.uintptr_t, _ unsafe.Pointer) (allowed C.int) {
	state, ok := runStateFor(handle)
	if !ok || state.closed || !state.textInputActive {
		return 0
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			platform.ReportFault("darwin: cut preflight callback", recovered)
			allowed = 0
		}
	}()
	before, revision := state.textState, state.textInputRevision
	if !state.textInput.CutAllowed() || state.closed || !state.textInputActive || state.textState != before || state.textInputRevision != revision {
		return 0
	}
	return 1
}

func presentAccessibility(view unsafe.Pointer, nodes []AccessibilityNode, patch platform.AccessibilityPatch) error {
	// A nil frame slice is skipped by the caller. Empty clears the tree.
	send := func(first, end int) C.int {
		memory := makeNativeAccessibility(nodes[first:end])
		if memory != nil {
			defer freeAccessibility(memory)
		}
		return C.viva_view_update_accessibility(view, memory, C.size_t(end-first), C.size_t(first), C.size_t(len(nodes)), C.uint64_t(patch.Version))
	}
	first, end := 0, len(nodes)
	if patch.Version > 1 && patch.First >= 0 && patch.End <= end && patch.End > patch.First {
		first, end = patch.First, patch.End
	}
	status := send(first, end)
	if status == 3 && end-first != len(nodes) {
		status = send(0, len(nodes))
	}
	if status != 0 {
		return fmt.Errorf("darwin: accessibility update failed with status %d", status)
	}
	return nil
}

// Only enabled tentative inputs need state-push reconciliation and callback
// generations. Legacy fields retain no sidecar allocation.
type nativeTextComposition struct {
	epoch   uint64
	depth   int
	pending bool
}

func (state *runState) sameCompositionOwner(next *TextInput) bool {
	return state.textInputActive && next != nil && state.textState.TentativeComposition && next.State.TentativeComposition &&
		state.textInput.Target == next.Target && state.textState.CompositionIdentity == next.State.CompositionIdentity
}

func (state *runState) compositionCurrent(composition *nativeTextComposition, epoch uint64) bool {
	return !state.closed && state.textInputActive && state.textComposition == composition && composition.epoch == epoch
}

func (state *runState) deliverCompositionCancel(view unsafe.Pointer, redraw bool) error {
	if state.closed || !state.textInputActive || state.textHandler == nil || !state.textState.TentativeComposition || !state.textState.Composing {
		return nil
	}
	return deliverTextInputEvent(state, view, TextEvent{
		Kind: TextSetMarked, CompositionPhase: text.CompositionCancel,
	}, redraw, view != nil)
}

func (state *runState) compositionLost(view unsafe.Pointer) error {
	if composition := state.textComposition; composition != nil && composition.depth > 0 {
		composition.pending = true
		return nil
	}
	return state.deliverCompositionCancel(view, true)
}

//export vivaTextCompositionLost
func vivaTextCompositionLost(handle C.uintptr_t, view unsafe.Pointer, reason C.int) {
	if state, ok := runStateFor(handle); ok && !state.closed && reason == 1 {
		_ = state.compositionLost(view)
	}
}

//export vivaTextInput
func vivaTextInput(
	handle C.uintptr_t,
	view unsafe.Pointer,
	kind C.int,
	utf8 *C.uchar,
	utf8Length C.size_t,
	selectedStart C.int64_t,
	selectedLength C.int64_t,
	replacementStart C.int64_t,
	replacementLength C.int64_t,
	command C.int,
) {
	state, ok := runStateFor(handle)
	if !ok || state.closed {
		return
	}
	value := ""
	if utf8Length > 0 {
		value = C.GoStringN((*C.char)(unsafe.Pointer(utf8)), C.int(utf8Length))
	}
	event := TextEvent{Kind: TextEventKind(kind), Text: value, Command: TextCommand(command)}
	if event.Kind == TextSetSelection {
		event.Selection = utf16Range(state.textState.Value, int(selectedStart), int(selectedLength))
	}
	if event.Kind == TextSetMarked {
		event.MarkedSelection = utf16Range(value, int(selectedStart), int(selectedLength))
	}
	if replacementStart >= 0 {
		event.HasReplacement = true
		event.Replacement = utf16Range(state.textState.Value, int(replacementStart), int(replacementLength))
	}
	_ = deliverTextInputEvent(state, view, event, true, false)
}

//export vivaCompositionInput
func vivaCompositionInput(
	handle C.uintptr_t,
	view unsafe.Pointer,
	kind C.int,
	utf8 *C.uchar,
	utf8Length C.size_t,
	selectedStart C.int64_t,
	selectedLength C.int64_t,
	replacementStart C.int64_t,
	replacementLength C.int64_t,
	command C.int,
	compositionPhase C.int,
	replacementUTF16Start C.int64_t,
	replacementUTF16Length C.int64_t,
	hasReplacementUTF16 C.int,
) {
	state, ok := runStateFor(handle)
	if !ok || state.closed {
		return
	}
	value := ""
	if utf8Length > 0 {
		value = C.GoStringN((*C.char)(unsafe.Pointer(utf8)), C.int(utf8Length))
	}
	event := TextEvent{Kind: TextEventKind(kind), Text: value, Command: TextCommand(command)}
	if event.Kind == TextSetSelection {
		event.Selection = utf16Range(state.textState.Value, int(selectedStart), int(selectedLength))
	}
	if event.Kind == TextSetMarked {
		event.MarkedSelection = utf16Range(value, int(selectedStart), int(selectedLength))
	}
	if replacementStart >= 0 {
		event.HasReplacement = true
		event.Replacement = utf16Range(state.textState.Value, int(replacementStart), int(replacementLength))
	}
	if state.textState.TentativeComposition && compositionPhase != 0 {
		event.CompositionPhase = text.CompositionPhase(compositionPhase)
		if hasReplacementUTF16 != 0 {
			event.HasReplacementUTF16 = true
			event.ReplacementUTF16 = text.UTF16Range{Start: int(replacementUTF16Start), Length: int(replacementUTF16Length)}
		}
	}
	_ = deliverTextInputEvent(state, view, event, true, false)
}

func deliverTextInputEvent(state *runState, view unsafe.Pointer, event TextEvent, redraw, forceUpdate bool) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			platform.ReportFault("darwin: AppKit callback", recovered)
			state.err = fmt.Errorf("darwin: text input handler panicked: %v", recovered)
			err = state.err
			C.viva_view_close(view)
		}
	}()

	if state.textHandler == nil {
		state.err = fmt.Errorf("darwin: native text event without a handler")
		C.viva_view_close(view)
		return state.err
	}

	if state.textState.TentativeComposition && state.textComposition == nil {
		state.textComposition = &nativeTextComposition{}
	}
	composition := state.textComposition
	var epoch uint64
	if composition != nil {
		composition.epoch++
		epoch = composition.epoch
	}

	previous := state.textState
	next, err := state.textHandler(event)
	if (composition != nil && !state.compositionCurrent(composition, epoch)) ||
		(composition == nil && state.textComposition != nil) {
		return nil
	}
	if err == nil {
		err = validateTextState(next)
	}
	plan := planTextEvent(state.textInputActive && state.textInput.Terminal, previous, next)
	plan.update = plan.update || forceUpdate
	next = next.WithoutRedraw() // a one-shot request, not editor state
	endsComposition := !next.TentativeComposition || event.CompositionPhase != text.CompositionNone && event.CompositionPhase != text.CompositionUpdate
	if err == nil && plan.update {
		if composition != nil {
			composition.depth++
		}
		err = updateText(view, next, endsComposition, !redraw || state.textRedrawHandler == nil)
		if composition != nil {
			composition.depth--
		}
		if isResourceError(err) {
			// The editor's texture could not be made: make the window's
			// resources again and type into the editor once more.
			if recoverErr := state.recoverResources(view, err); recoverErr != nil {
				err = recoverErr
			} else {
				if composition != nil && !state.compositionCurrent(composition, epoch) {
					return nil
				}
				state.rebuildNextFrame = true
				if composition != nil {
					composition.depth++
				}
				err = updateText(view, next, endsComposition, !redraw || state.textRedrawHandler == nil)
				if composition != nil {
					composition.depth--
				}
			}
		}
	}
	if err != nil {
		if composition != nil {
			composition.pending = false
		}
		state.err = err
		C.viva_view_close(view)
		return err
	}
	if composition != nil {
		if !state.compositionCurrent(composition, epoch) {
			return nil
		}
		if composition.pending {
			composition.pending = false
			return state.deliverCompositionCancel(view, redraw)
		}
	}
	state.textState = next
	if state.textInputActive {
		state.textInput.State = next
	}
	if !next.TentativeComposition {
		state.textComposition = nil
	}
	if redraw && state.textRedrawHandler != nil && plan.render {
		state.textEventRedraw = plan.render
		frame, redrawErr := state.textRedrawHandler()
		if redrawErr == nil {
			redrawErr = presentFrame(state, view, frame, false)
		}
		state.textEventRedraw = false
		if redrawErr != nil {
			state.err = redrawErr
			C.viva_view_close(view)
			return redrawErr
		}
	}
	return nil
}

func utf16Range(value string, start, length int) text.Range {
	if start < 0 {
		start = 0
	}
	if length < 0 {
		length = 0
	}
	return text.Range{
		Start: text.RuneIndexAtUTF16(value, start),
		End:   text.RuneIndexAtUTF16(value, start+length),
	}
}

func updateText(view unsafe.Pointer, state TextState, endsComposition, render bool) error {
	selectedStart, selectedEnd, markedStart, markedEnd := inputOffsets(state)

	var data *C.uchar
	if state.Value != "" {
		data = (*C.uchar)(unsafe.Pointer(unsafe.StringData(state.Value)))
	}
	status := C.viva_view_update_text(
		view,
		data,
		C.size_t(len(state.Value)),
		C.size_t(selectedStart),
		C.size_t(selectedEnd-selectedStart),
		C.size_t(markedStart),
		C.size_t(markedEnd-markedStart),
		C.int(boolInt(state.Composing)),
		C.int(boolInt(state.TentativeComposition)),
		C.int(boolInt(endsComposition)),
		C.int(boolInt(render)),
	)
	if status == 3 {
		// The editor's texture could not be made.
		return &resourceError{"darwin: failed to rebuild the text input texture"}
	}
	if status != 0 {
		return fmt.Errorf("darwin: native text update failed with status %d", status)
	}
	return nil
}

func updateRectangles(state *runState, view unsafe.Pointer, update render.Update, rectangles []render.Rectangle, render bool) error {
	if update.Empty() {
		return nil
	}

	first := update.First
	count := update.Count
	selected := rectangles
	rebuild := C.int(0)
	if update.Rebuild {
		first = 0
		count = len(rectangles)
		rebuild = 1
	} else {
		if first < 0 || count < 0 || first > len(rectangles) || count > len(rectangles)-first {
			return fmt.Errorf("darwin: invalid rectangle update range first=%d count=%d total=%d", first, count, len(rectangles))
		}
		selected = rectangles[first : first+count]
	}

	renderFlag := C.int(0)
	if render {
		renderFlag = 1
	}
	if state != nil && cap(state.rectangleData) > 4096 && len(selected)*4 < cap(state.rectangleData) {
		state.rectangleData, state.rectangleClips = nil, nil
	}
	var pointer *C.viva_rectangle
	if len(selected) == 1 {
		native := makeNativeRectangle(selected[0])
		clip := makeNativeClip(selected[0])
		return rectangleUpdateStatus(C.viva_view_update_rectangles(
			view,
			&native,
			&clip,
			C.size_t(len(rectangles)),
			C.size_t(first),
			C.size_t(count),
			rebuild,
			renderFlag,
		))
	}

	// Reuse the window's staging buffers: a partial update of more than one
	// instance used to allocate both arrays on every frame, which is a steady
	// stream of garbage for an animation. The buffers are dropped when a large
	// full rebuild is followed by a small update, so they do not become a
	// permanent high-water mark.
	var native []C.viva_rectangle
	var clips []C.viva_clip
	if state != nil {
		if cap(state.rectangleData) < len(selected) {
			state.rectangleData = make([]C.viva_rectangle, len(selected))
			state.rectangleClips = make([]C.viva_clip, len(selected))
		} else {
			state.rectangleData = state.rectangleData[:len(selected)]
			state.rectangleClips = state.rectangleClips[:len(selected)]
		}
		native, clips = state.rectangleData, state.rectangleClips
	} else {
		native = make([]C.viva_rectangle, len(selected))
		clips = make([]C.viva_clip, len(selected))
	}
	for index, rectangle := range selected {
		native[index] = makeNativeRectangle(rectangle)
		clips[index] = makeNativeClip(rectangle)
	}
	var clipPointer *C.viva_clip
	if len(native) > 0 {
		pointer = &native[0]
		clipPointer = &clips[0]
	}
	return rectangleUpdateStatus(C.viva_view_update_rectangles(
		view,
		pointer,
		clipPointer,
		C.size_t(len(rectangles)),
		C.size_t(first),
		C.size_t(count),
		rebuild,
		renderFlag,
	))
}

func updateLabels(view unsafe.Pointer, labels []TextLabel) error {
	staging, err := makeNativeTextLabels(labels)
	if err != nil {
		return err
	}
	defer staging.free()
	status := C.viva_view_update_labels(view, staging.labels(), C.size_t(staging.count))
	switch status {
	case 0:
		return nil
	case 2:
		return fmt.Errorf("darwin: failed to rebuild a text label")
	case 3:
		return &resourceError{"darwin: failed to rebuild text label textures"}
	default:
		return fmt.Errorf("darwin: label update failed with status %d", status)
	}
}

// makeNativeRectangle packs one render primitive into the native instance
// layout: float4 bounds, float4 color, float4 style, float4 shade1, float4
// shade2. A shadow keeps its blur in the third style value and its offset and
// spread in shade1 (see the Metal vertex shader). Triangles reuse the slot as bounds=(p0, p1), style=(p2.x, layer, p2.y,
// edgeFlags+1). PackTriangleCoverage defines the shade slots and edge flags.
func makeNativeRectangle(rectangle render.Rectangle) C.viva_rectangle {
	if rectangle.Kind == scene.KindTriangle {
		marker, shade1, shade2 := platform.PackTriangleCoverage(rectangle)
		return C.viva_rectangle{
			shade1_red: C.float(shade1[0]), shade1_green: C.float(shade1[1]), shade1_blue: C.float(shade1[2]), shade1_alpha: C.float(shade1[3]),
			shade2_red: C.float(shade2[0]), shade2_green: C.float(shade2[1]), shade2_blue: C.float(shade2[2]), shade2_alpha: C.float(shade2[3]),
			x:             C.float(rectangle.Points[0].X),
			y:             C.float(rectangle.Points[0].Y),
			width:         C.float(rectangle.Points[1].X),
			height:        C.float(rectangle.Points[1].Y),
			red:           C.float(rectangle.Color.Red),
			green:         C.float(rectangle.Color.Green),
			blue:          C.float(rectangle.Color.Blue),
			alpha:         C.float(rectangle.Color.Alpha),
			corner_radius: C.float(rectangle.Points[2].X),
			reserved0:     C.float(rectangle.Layer),
			reserved1:     C.float(rectangle.Points[2].Y),
			reserved2:     C.float(marker),
		}
	}
	native := C.viva_rectangle{
		x:             C.float(rectangle.Bounds.X),
		y:             C.float(rectangle.Bounds.Y),
		width:         C.float(rectangle.Bounds.Width),
		height:        C.float(rectangle.Bounds.Height),
		red:           C.float(rectangle.Color.Red),
		green:         C.float(rectangle.Color.Green),
		blue:          C.float(rectangle.Color.Blue),
		alpha:         C.float(rectangle.Color.Alpha),
		corner_radius: C.float(rectangle.Radius),
		reserved0:     C.float(rectangle.Layer),
	}
	if rectangle.Kind == scene.KindShadow && rectangle.Shadow.Blur > 0 {
		// A shadow's casting rectangle takes the slot's bounds and radius; its blur
		// is reserved1 and its offset and spread are shade1's first three values.
		native.reserved1 = C.float(rectangle.Shadow.Blur)
		native.shade1_red = C.float(rectangle.Shadow.OffsetX)
		native.shade1_green = C.float(rectangle.Shadow.OffsetY)
		native.shade1_blue = C.float(rectangle.Shadow.Spread)
	}
	return native
}

// makeNativeClip packs the region an instance may paint. An instance no clip
// cuts is sent with clipped 0 and a zero region, so a stale Clip never splits a
// batch.
func makeNativeClip(rectangle render.Rectangle) C.viva_clip {
	if !rectangle.Clipped {
		return C.viva_clip{}
	}
	return C.viva_clip{
		x:       C.float(rectangle.Clip.X),
		y:       C.float(rectangle.Clip.Y),
		width:   C.float(rectangle.Clip.Width),
		height:  C.float(rectangle.Clip.Height),
		clipped: 1,
	}
}

func rectangleUpdateStatus(status C.int) error {
	return rectangleUpdateError(int(status))
}

// rectangleUpdateError maps the renderer's answer to a failed rectangle update.
// Only a resource the device refused to make recovers; a range the scene got
// wrong would fail the same way the second time.
func rectangleUpdateError(status int) error {
	switch status {
	case 0:
		return nil
	case 2:
		return fmt.Errorf("darwin: native renderer rejected rectangle update range")
	case 3:
		return &resourceError{"darwin: failed to rebuild rectangle instance buffer"}
	default:
		return fmt.Errorf("darwin: rectangle update failed with status %d", status)
	}
}

//export vivaOpenURL
func vivaOpenURL(url *C.char) {
	if url != nil {
		routeOpenURL(C.GoString(url))
	}
}

//export vivaOpenURLs
func vivaOpenURLs(urls *C.char, length C.size_t) {
	if urls == nil || length == 0 {
		return
	}
	routeOpenURLs(splitNULStrings(C.GoBytes(unsafe.Pointer(urls), C.int(length))))
}

//export vivaApplicationQuitRequested
func vivaApplicationQuitRequested() C.int {
	if deliverQuitRequest() {
		return 1
	}
	return 0
}

//export vivaApplicationReopenRequested
func vivaApplicationReopenRequested() C.int {
	if deliverApplicationReopen() {
		return 1
	}
	return 0
}
