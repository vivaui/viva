//go:build darwin || linux || windows

package capi

import (
	"unsafe"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
)

// validChordModifiers is the modifier bit set a chord and every keymap
// argument accepts; the VIVA_MODIFIER_* constants match gfx.Modifiers.
const validChordModifiers = modifierShift | modifierControl | modifierAlt | modifierMeta

// dataCall is the context of a pure keymap operation: the live declaration
// scope or paint scope the call came from, whichever phase it is.
type dataCall struct {
	scope *scope
	paint *paintScope
}

// lookupDataCall resolves a live declaration or paint context for the keymap
// operations, which only read host state. A context that is not live in either
// phase reports the same status the phase-specific lookups would.
func lookupDataCall(ctx uint64, callerThread int64) (dataCall, int32) {
	if scopeContextLive(ctx) {
		s, code := lookupScope(ctx)
		if code != statusOK {
			return dataCall{}, code
		}
		if code = s.check(callerThread); code != statusOK {
			return dataCall{}, code
		}
		return dataCall{scope: s}, statusOK
	}
	if paintContextLive(ctx) {
		p, code := lookupPaintScope(ctx)
		if code != statusOK {
			return dataCall{}, code
		}
		if code = p.check(callerThread); code != statusOK {
			return dataCall{}, code
		}
		return dataCall{paint: p}, statusOK
	}
	_, code := lookupScope(ctx)
	if code == statusStaleCtx {
		stats.rejectedStale.Add(1)
	}
	return dataCall{}, code
}

func (d dataCall) readText(ptr unsafe.Pointer) (string, int32) {
	if d.scope != nil {
		return readSpan(ptr, d.scope, false)
	}
	return d.paint.readText(ptr)
}

// rejectDataInvalid counts a rejected keymap argument the way the other
// non-paint operations do.
func rejectDataInvalid(code int32) int32 {
	if code == statusLimit {
		stats.rejectedLimit.Add(1)
	} else {
		stats.rejectedInvalid.Add(1)
	}
	return code
}

func keymapArgsValid(argsPtr unsafe.Pointer, want uint32, reserved ...uint32) bool {
	if !paintArgsValid(argsPtr, want) {
		return false
	}
	for _, off := range reserved {
		if *(*uint32)(unsafe.Add(argsPtr, off)) != 0 {
			return false
		}
	}
	return true
}

func chordModifiers(v uint32) (gfx.Modifiers, bool) {
	if v&^validChordModifiers != 0 {
		return 0, false
	}
	return gfx.Modifiers(v), true
}

// chordFromC decodes a VivaChord, rejecting fields outside the value ranges
// the chord fields can hold. A chord whose values are in range but that names
// no bindable key is decoded and left for Valid to refuse.
func chordFromC(c chordC) (keymap.Chord, bool) {
	if c.Modifiers&^validChordModifiers != 0 || c.Key > 0xffff || c.Button > 0xff || c.CharCode > 0xff {
		return keymap.Chord{}, false
	}
	return keymap.Chord{
		Modifiers: gfx.Modifiers(c.Modifiers),
		Char:      byte(c.CharCode),
		Key:       gfx.Key(c.Key),
		Button:    gfx.PointerButton(c.Button),
	}, true
}

func chordToC(ch keymap.Chord) chordC {
	return chordC{
		Modifiers: uint32(ch.Modifiers),
		Key:       uint32(ch.Key),
		Button:    uint32(ch.Button),
		CharCode:  uint32(ch.Char),
	}
}

func writeChordResult(out unsafe.Pointer, ch keymap.Chord, ok bool) int32 {
	if out == nil {
		return rejectDataInvalid(statusInvalidArg)
	}
	if size := *(*uint32)(out); size < abiSizeVivaChordResult || size > maxArgsSize {
		return rejectDataInvalid(statusInvalidArg)
	}
	var bits uint32
	var c chordC
	if ok {
		bits = 1
		c = chordToC(ch)
	}
	*(*uint32)(unsafe.Add(out, abiOffsetVivaChordResultOK)) = bits
	*(*chordC)(unsafe.Add(out, abiOffsetVivaChordResultChord)) = c
	return statusOK
}

func apiKeymapFromKey(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	d, code := lookupDataCall(ctx, callerThread)
	if code != statusOK {
		return code
	}
	if !keymapArgsValid(argsPtr, abiSizeVivaKeymapKeyArgs, abiOffsetVivaKeymapKeyArgsReserved) {
		return rejectDataInvalid(statusInvalidArg)
	}
	key := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaKeymapKeyArgsKey))
	if key > 0xffff {
		return rejectDataInvalid(statusInvalidArg)
	}
	mods, ok := chordModifiers(*(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaKeymapKeyArgsModifiers)))
	if !ok {
		return rejectDataInvalid(statusInvalidArg)
	}
	text, code := d.readText(unsafe.Add(argsPtr, abiOffsetVivaKeymapKeyArgsText))
	if code != statusOK {
		return code
	}
	chord, ok := keymap.FromEvent(gfx.KeyEvent{Key: gfx.Key(key), Modifiers: mods, Text: text})
	if code = writeChordResult(out, chord, ok); code != statusOK {
		return code
	}
	stats.keymapFromKey.Add(1)
	return statusOK
}

func apiKeymapFromPointer(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	_, code := lookupDataCall(ctx, callerThread)
	if code != statusOK {
		return code
	}
	if !keymapArgsValid(argsPtr, abiSizeVivaKeymapPointerArgs, abiOffsetVivaKeymapPointerArgsReserved) {
		return rejectDataInvalid(statusInvalidArg)
	}
	button := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaKeymapPointerArgsButton))
	if button > 0xff {
		return rejectDataInvalid(statusInvalidArg)
	}
	mods, ok := chordModifiers(*(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaKeymapPointerArgsModifiers)))
	if !ok {
		return rejectDataInvalid(statusInvalidArg)
	}
	chord, ok := keymap.FromPointer(gfx.PointerEvent{Button: gfx.PointerButton(button), Modifiers: mods})
	if code = writeChordResult(out, chord, ok); code != statusOK {
		return code
	}
	stats.keymapFromPointer.Add(1)
	return statusOK
}

func apiKeymapParse(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	d, code := lookupDataCall(ctx, callerThread)
	if code != statusOK {
		return code
	}
	if !keymapArgsValid(argsPtr, abiSizeVivaKeymapParseArgs, abiOffsetVivaKeymapParseArgsReserved) {
		return rejectDataInvalid(statusInvalidArg)
	}
	mods, ok := chordModifiers(*(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaKeymapParseArgsModifiers)))
	if !ok {
		return rejectDataInvalid(statusInvalidArg)
	}
	name, code := d.readText(unsafe.Add(argsPtr, abiOffsetVivaKeymapParseArgsText))
	if code != statusOK {
		return code
	}
	chord, ok := keymap.Parse(mods, name)
	if code = writeChordResult(out, chord, ok); code != statusOK {
		return code
	}
	stats.keymapParse.Add(1)
	return statusOK
}

func apiKeymapValid(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	_, code := lookupDataCall(ctx, callerThread)
	if code != statusOK {
		return code
	}
	if out == nil {
		return rejectDataInvalid(statusInvalidArg)
	}
	if !keymapArgsValid(argsPtr, abiSizeVivaKeymapChordArgs, abiOffsetVivaKeymapChordArgsReserved) {
		return rejectDataInvalid(statusInvalidArg)
	}
	chord, ok := chordFromC(*(*chordC)(unsafe.Add(argsPtr, abiOffsetVivaKeymapChordArgsChord)))
	if !ok {
		return rejectDataInvalid(statusInvalidArg)
	}
	var bits uint32
	if chord.Valid() {
		bits = 1
	}
	*(*uint32)(out) = bits
	stats.keymapValid.Add(1)
	return statusOK
}

// keymapChordText renders a chord into the caller buffer as a VivaTextList.
func keymapChordText(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64, render func(keymap.Chord) []string) int32 {
	_, code := lookupDataCall(ctx, callerThread)
	if code != statusOK {
		return code
	}
	if !keymapArgsValid(argsPtr, abiSizeVivaKeymapTextArgs,
		abiOffsetVivaKeymapTextArgsReserved, abiOffsetVivaKeymapTextArgsReserved2) {
		return rejectDataInvalid(statusInvalidArg)
	}
	chord, ok := chordFromC(*(*chordC)(unsafe.Add(argsPtr, abiOffsetVivaKeymapTextArgsChord)))
	if !ok {
		return rejectDataInvalid(statusInvalidArg)
	}
	var items []string
	if chord.Valid() {
		items = render(chord)
	}
	buffer := *(*unsafe.Pointer)(unsafe.Add(argsPtr, abiOffsetVivaKeymapTextArgsBuffer))
	capacity := *(*uint32)(unsafe.Add(argsPtr, abiOffsetVivaKeymapTextArgsCapacity))
	return writeTextList(out, buffer, capacity, items, abiSizeVivaTextList)
}

func apiKeymapLabel(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	code := keymapChordText(ctx, argsPtr, out, callerThread, func(ch keymap.Chord) []string {
		label := ch.Label()
		if label == "" {
			return nil
		}
		return []string{label}
	})
	if code == statusOK {
		stats.keymapLabel.Add(1)
	}
	return code
}

func apiKeymapName(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	code := keymapChordText(ctx, argsPtr, out, callerThread, func(ch keymap.Chord) []string {
		name := ch.Name()
		if name == "" {
			return nil
		}
		return []string{name}
	})
	if code == statusOK {
		stats.keymapName.Add(1)
	}
	return code
}

func apiKeymapKeycaps(ctx uint64, argsPtr, out unsafe.Pointer, callerThread int64) int32 {
	code := keymapChordText(ctx, argsPtr, out, callerThread, func(ch keymap.Chord) []string {
		return ch.Keycaps(nil)
	})
	if code == statusOK {
		stats.keymapKeycaps.Add(1)
	}
	return code
}
