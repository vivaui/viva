//go:build darwin || linux || windows

package capi

import (
	"math"
	"unicode/utf8"
	"unsafe"

	"github.com/vivaui/viva/ui"
)

// apiBox declares a Column or a Row and, when the plugin gave a children
// callback, runs it synchronously inside the container. Whatever the children
// callback returns, the host leaves this container declared normally, so the
// parent scope is restored for whatever the plugin declares next.
func apiBox(ctx uint64, column bool, argsPtr unsafe.Pointer, callerThread int64) int32 {
	kind := containerRow
	if column {
		kind = containerColumn
	}
	return apiContainer(ctx, kind, argsPtr, callerThread)
}

// apiText declares a Text with a copy of the plugin's borrowed span.
func apiText(ctx uint64, argsPtr unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	layout, hasLayout := s.takeLayout()
	style, hasStyle := s.takeStyle()
	draw, hasDraw := s.takeDraw()
	if code = s.beginElement(); code != statusOK {
		return code
	}
	_, strPtr, code := readStrArgs(argsPtr, abiSizeVivaTextArgs, abiOffsetVivaTextArgsKey, abiOffsetVivaTextArgsText)
	if code != statusOK {
		stats.rejectedInvalid.Add(1)
		return code
	}
	text, code := readDisplayStr(strPtr, s)
	if code != statusOK {
		return code
	}
	if code = s.declareKeyless(); code != statusOK {
		return code
	}
	stats.text.Add(1)
	box := ui.Text(text)
	if hasLayout {
		box = applyLayout(box, layout)
	}
	if hasStyle {
		box = applyStyle(box, style)
	}
	box = s.applyDraw(box, draw, hasDraw)
	return statusOK
}

// apiButton declares a Button and reports through `out` whether it was clicked
// in this frame.
func apiButton(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	s, code := lookupScope(ctx)
	if code != statusOK {
		stats.rejectedStale.Add(1)
		return code
	}
	if code = s.check(callerThread); code != statusOK {
		return code
	}
	layout, hasLayout := s.takeLayout()
	style, hasStyle := s.takeStyle()
	tip, hasTip := s.takeTooltip()
	draw, hasDraw := s.takeDraw()
	if code = s.beginElement(); code != statusOK {
		return code
	}
	if out == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	key, strPtr, code := readStrArgs(argsPtr, abiSizeVivaButtonArgs, abiOffsetVivaButtonArgsKey, abiOffsetVivaButtonArgsLabel)
	if code != statusOK {
		stats.rejectedInvalid.Add(1)
		return code
	}
	label, code := readDisplayStr(strPtr, s)
	if code != statusOK {
		return code
	}
	s.setKey(key)
	stats.button.Add(1)
	clicked := uint32(0)
	button := ui.Button(label)
	s.noteTarget(button)
	if hasLayout {
		button = applyLayout(button, layout)
	}
	if hasStyle {
		button = applyStyle(button, style)
	}
	if button, code = s.applyTooltip(button, tip, hasTip); code != statusOK {
		return code
	}
	if button, code = s.applyFocus(button, key); code != statusOK {
		return code
	}
	button = s.applyDraw(button, draw, hasDraw)
	s.recordAnchor(key, button)
	if button.Clicked() {
		clicked = 1
	}
	*(*uint32)(out) = clicked
	return statusOK
}

// apiRedraw asks the host to declare the slot again. It is safe from any
// thread: it touches no Viva declaration state, only the slot's revision. A
// request carrying an old generation is refused, which is what keeps a
// disabled plugin's background work from waking the page.
func apiRedraw(argsPtr unsafe.Pointer) int32 {
	if argsPtr == nil {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	size := *(*uint32)(argsPtr)
	if size < abiSizeVivaRedrawArgs || size > maxArgsSize {
		stats.rejectedInvalid.Add(1)
		return statusInvalidArg
	}
	owner := *(*uint64)(unsafe.Add(argsPtr, abiOffsetVivaRedrawArgsOwner))
	generation := *(*uint64)(unsafe.Add(argsPtr, abiOffsetVivaRedrawArgsGeneration))
	inst, ok := ownerRegistry.Load(owner)
	if !ok {
		stats.redrawStale.Add(1)
		return statusStaleCtx
	}
	return inst.(*Instance).acceptRedraw(generation)
}

type boxArgs struct {
	key      uint32
	grow     float32
	gap      float32
	children uintptr
	user     uintptr
}

// readBoxArgs reads a full VivaBoxArgs. A shorter struct is rejected instead of
// being read as zeroes: the same-build contract has no older layout to accept.
func readBoxArgs(ptr unsafe.Pointer) (boxArgs, int32) {
	var a boxArgs
	if ptr == nil {
		return a, statusInvalidArg
	}
	size := *(*uint32)(ptr)
	if size < abiSizeVivaBoxArgs || size > maxArgsSize {
		return a, statusInvalidArg
	}
	a.key = *(*uint32)(unsafe.Add(ptr, abiOffsetVivaBoxArgsKey))
	a.grow = math.Float32frombits(*(*uint32)(unsafe.Add(ptr, abiOffsetVivaBoxArgsGrow)))
	a.gap = math.Float32frombits(*(*uint32)(unsafe.Add(ptr, abiOffsetVivaBoxArgsGap)))
	a.children = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaBoxArgsChildren))
	a.user = *(*uintptr)(unsafe.Add(ptr, abiOffsetVivaBoxArgsUser))
	if !finiteInRange(a.grow, 0, 1000) || !finiteInRange(a.gap, 0, 10000) {
		return a, statusInvalidArg
	}
	return a, statusOK
}

// readStrArgs validates a VivaTextArgs or VivaButtonArgs (size, key, VivaStr*)
// and returns its key and borrowed string pointer. wantSize is the operation's
// argument struct size; a shorter struct is rejected.
func readStrArgs(ptr unsafe.Pointer, wantSize, keyOffset, strOffset uint32) (uint32, unsafe.Pointer, int32) {
	if ptr == nil {
		return 0, nil, statusInvalidArg
	}
	size := *(*uint32)(ptr)
	if size < wantSize || size > maxArgsSize {
		return 0, nil, statusInvalidArg
	}
	key := *(*uint32)(unsafe.Add(ptr, keyOffset))
	return key, *(*unsafe.Pointer)(unsafe.Add(ptr, strOffset)), statusOK
}

// readStr copies a borrowed UTF-8 span. The copy is what the host keeps: the
// plugin may reuse its buffer the moment the call returns.
func readStr(ptr unsafe.Pointer, s *scope) (string, int32) {
	return readSpan(ptr, s, false)
}

// Only ordinary display text and button labels opt in. Never retain edit,
// clipboard or other arbitrary readStr inputs. Positions are hints, not keys.
const maxDisplayTextBytes = 128

type displayTextCache [128]string

func readDisplayStr(ptr unsafe.Pointer, s *scope) (string, int32) {
	return readSpan(ptr, s, true)
}

func (s *scope) finishDisplayText() {
	cache := s.displayText
	s.displayText = nil
	if s.displayCount != 0 {
		clear(cache[s.displayCount:])
		s.inst.displayText.Store(cache)
	}
}

func readSpan(ptr unsafe.Pointer, s *scope, display bool) (string, int32) {
	if ptr == nil {
		stats.rejectedInvalid.Add(1)
		return "", statusInvalidArg
	}
	data := *(*unsafe.Pointer)(unsafe.Add(ptr, abiOffsetVivaStrData))
	n := int(*(*uint32)(unsafe.Add(ptr, abiOffsetVivaStrLen)))
	if n > maxTextBytes {
		stats.rejectedLimit.Add(1)
		return "", statusLimit
	}
	if n > 0 && data == nil {
		stats.rejectedInvalid.Add(1)
		return "", statusInvalidArg
	}
	if s.textBytes+n > maxFrameTextBytes {
		stats.rejectedLimit.Add(1)
		return "", statusLimit
	}
	var bytes []byte
	if n > 0 {
		bytes = unsafe.Slice((*byte)(data), n)
	}
	cacheable := display && n > 1 && n <= maxDisplayTextBytes && s.displayCount < len(s.displayText)
	if cacheable && s.displayText != nil {
		// Compare while borrowed; return only the previously validated Go copy.
		if old := s.displayText[s.displayCount]; old == string(bytes) {
			s.displayCount++
			s.textBytes += n
			return old, statusOK
		}
	}
	text := string(bytes)
	if !utf8.ValidString(text) {
		stats.rejectedInvalid.Add(1)
		return "", statusInvalidArg
	}
	if cacheable {
		if s.displayText == nil {
			s.displayText = new(displayTextCache)
		}
		s.displayText[s.displayCount] = text
		s.displayCount++
	}
	s.textBytes += n
	return text, statusOK
}

func finiteInRange(v, lo, hi float32) bool {
	f := float64(v)
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return false
	}
	return f >= float64(lo) && f <= float64(hi)
}
