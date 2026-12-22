//go:build linux && !android

package linux

import (
	"syscall"
	"testing"
	"unsafe"

	"github.com/vivaui/viva/internal/input"
	"github.com/vivaui/viva/internal/platform"
)

// A GTK key mapping entry: one (group, level, keyval) row of a key.
type gtkTestKey struct {
	Group, Level int32
	Keyval       uint32
}

// gtkKeyHarness is a GTK window with a fake keyboard mapping, enough to route
// key events through gtkWindow.keyEvent without a display.
type gtkKeyHarness struct {
	t      *testing.T
	w      *gtkWindow
	event  *gdkEventKey
	events []platform.KeyEvent
	arena  []byte
}

// newGTKKeyHarness builds a window with a KeyReleases terminal input so every
// key event reaches OnKey with the identity a remote desktop would use.
func newGTKKeyHarness(t *testing.T, rows map[uint16][]gtkTestKey) *gtkKeyHarness {
	t.Helper()
	arena, err := syscall.Mmap(-1, 0, 64<<10, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_PRIVATE|syscall.MAP_ANON)
	if err != nil {
		t.Fatalf("mmap fake keymap: %v", err)
	}
	const keyvalsOffset, eventOffset = 32 << 10, 60 << 10
	entries := func(_ uintptr, keycode uint32, keys *uintptr, keyvals *uintptr, count *int32) int32 {
		row := rows[uint16(keycode)]
		if len(row) == 0 {
			*count = 0
			return 0
		}
		for index, entry := range row {
			// GdkKeymapKey: keycode, group, level; 12 bytes on LP64.
			key := (*[3]int32)(unsafe.Add(unsafe.Pointer(&arena[0]), index*12))
			key[0], key[1], key[2] = int32(keycode), entry.Group, entry.Level
			*(*uint32)(unsafe.Add(unsafe.Pointer(&arena[0]), keyvalsOffset+index*4)) = entry.Keyval
		}
		*keys = uintptr(unsafe.Add(unsafe.Pointer(&arena[0]), 0))
		*keyvals = uintptr(unsafe.Add(unsafe.Pointer(&arena[0]), keyvalsOffset))
		*count = int32(len(row))
		return 1
	}
	harness := &gtkKeyHarness{t: t, arena: arena}
	harness.event = (*gdkEventKey)(unsafe.Add(unsafe.Pointer(&arena[0]), eventOffset))
	harness.w = &gtkWindow{
		g: &gtkLibrary{
			gdkKeymapDefault: func() uintptr { return 1 },
			gdkKeymapEntries: entries,
			gFree:            func(uintptr) {},
		},
		text: &linuxTextInput{enabled: true, input: platform.TextInput{Terminal: true, KeyReleases: true, DisableIME: true}},
	}
	harness.w.config.OnKey = func(event platform.KeyEvent) (platform.Frame, error) {
		harness.events = append(harness.events, event)
		return platform.Frame{}, nil
	}
	t.Cleanup(func() { _ = syscall.Munmap(arena) })
	return harness
}

func (h *gtkKeyHarness) press(keyval, state uint32, keycode uint16) {
	h.t.Helper()
	*h.event = gdkEventKey{Type: gdkKeyPress, State: state, Keyval: keyval, HardwareKeycode: keycode}
	h.w.keyEvent(uintptr(unsafe.Pointer(h.event)))
}

func (h *gtkKeyHarness) release(keyval, state uint32, keycode uint16) {
	h.t.Helper()
	*h.event = gdkEventKey{Type: gdkKeyRelease, State: state, Keyval: keyval, HardwareKeycode: keycode}
	h.w.keyEvent(uintptr(unsafe.Pointer(h.event)))
}

func (h *gtkKeyHarness) last() platform.KeyEvent {
	h.t.Helper()
	if len(h.events) == 0 {
		h.t.Fatal("no key event was delivered")
	}
	return h.events[len(h.events)-1]
}

// TestGTKAltGrDeliversBaseKeyAndResolvedTextForRemoteInput covers motty#3771:
// with an AltGr layout the GTK event carries the key's base character as Text
// and the level-3 character as Typed, marked AltGr, and the local Level3
// modifier is not forwarded as Alt or Control.
func TestGTKAltGrDeliversBaseKeyAndResolvedTextForRemoteInput(t *testing.T) {
	// X11 keycodes: 11 is the '2' key, 108 the right Alt key. The layout names
	// the AltGr key Alt_R in its base column and ISO_Level3_Shift beside it.
	h := newGTKKeyHarness(t, map[uint16][]gtkTestKey{
		11:  {{0, 0, '2'}, {0, 1, '"'}, {0, 2, '@'}},
		108: {{0, 0, keysymAltR}, {0, 2, keysymLevel3}},
	})
	h.press(keysymAltR, gdkMod1Mask|gdkMod2Mask|gdkControlMask, 108)
	if got := h.last(); got.Key != input.KeyAltRight || !got.AltGr || got.Modifiers&(input.ModifierAlt|input.ModifierControl) != 0 {
		t.Fatalf("AltGr press = %+v", got)
	}
	h.press('@', gdkMod5Mask|gdkMod1Mask|gdkMod2Mask|gdkControlMask, 11)
	if got := h.last(); got.Text != "2" || got.Typed != "@" || !got.AltGr || got.Release ||
		got.Modifiers&(input.ModifierAlt|input.ModifierControl) != 0 {
		t.Fatalf("AltGr+2 press = %+v", got)
	}
	h.release('@', gdkMod5Mask|gdkMod1Mask|gdkMod2Mask, 11)
	if got := h.last(); !got.AltGr || !got.Release || got.Modifiers&(input.ModifierAlt|input.ModifierControl) != 0 {
		t.Fatalf("AltGr+2 release = %+v", got)
	}
	h.release(keysymAltR, gdkMod1Mask|gdkMod2Mask, 108)
	if got := h.last(); got.Key != input.KeyAltRight || !got.AltGr || !got.Release || got.Modifiers&input.ModifierAlt != 0 {
		t.Fatalf("AltGr release = %+v", got)
	}
}

// TestGTKAltGrHeldWithoutStateBitTypesTheThirdLevel covers a compositor that
// leaves Mod5 out of the event state: the held Level3 key still selects the
// third level, as the XCB backend tracks it.
func TestGTKAltGrHeldWithoutStateBitTypesTheThirdLevel(t *testing.T) {
	h := newGTKKeyHarness(t, map[uint16][]gtkTestKey{
		11:  {{0, 0, '2'}, {0, 1, '"'}, {0, 2, '@'}},
		108: {{0, 0, keysymLevel3}},
	})
	h.press(keysymLevel3, 0, 108)
	h.press('@', gdkMod2Mask, 11)
	if got := h.last(); got.Text != "2" || got.Typed != "@" || !got.AltGr {
		t.Fatalf("AltGr held without the state bit = %+v", got)
	}
	h.release('@', gdkMod2Mask, 11)
	h.release(keysymLevel3, 0, 108)
	h.w.keys.reset()
	h.press('2', gdkMod2Mask, 11)
	if got := h.last(); got.Text != "2" || got.Typed != "2" || got.AltGr {
		t.Fatalf("after the AltGr release = %+v", got)
	}
}

// TestGTKOrdinaryRightAltStaysAlt checks that only ISO_Level3_Shift is marked
// AltGr: a right Alt key of an ordinary layout still reaches the remote as Alt.
func TestGTKOrdinaryRightAltStaysAlt(t *testing.T) {
	h := newGTKKeyHarness(t, map[uint16][]gtkTestKey{
		108: {{0, 0, keysymAltR}},
	})
	h.press(keysymAltR, 0, 108)
	if got := h.last(); got.Key != input.KeyAltRight || got.AltGr || got.Modifiers&input.ModifierAlt == 0 {
		t.Fatalf("ordinary right Alt press = %+v", got)
	}
	h.release(keysymAltR, 0, 108)
	if got := h.last(); !got.Release || got.AltGr {
		t.Fatalf("ordinary right Alt release = %+v", got)
	}
}

// TestGTKWithoutAltGrKeepsTheBaseAndTypedCharacters checks plain, shifted and
// third-level keys that are not ASCII: the key's identity is still its base
// character, and Typed is what the modifiers made.
func TestGTKWithoutAltGrKeepsTheBaseAndTypedCharacters(t *testing.T) {
	h := newGTKKeyHarness(t, map[uint16][]gtkTestKey{
		10: {{0, 0, '1'}, {0, 1, '!'}},
		26: {{0, 0, 'e'}, {0, 1, 'E'}, {0, 2, '€'}},
		38: {{0, 0, 'a'}, {0, 1, 'A'}},
	})
	h.press('a', 0, 38)
	if got := h.last(); got.Text != "a" || got.Typed != "a" || got.AltGr || got.Modifiers != 0 {
		t.Fatalf("plain a = %+v", got)
	}
	h.release('a', 0, 38)
	h.press('!', gdkShiftMask, 10)
	if got := h.last(); got.Text != "1" || got.Typed != "!" || got.AltGr || got.Modifiers != input.ModifierShift {
		t.Fatalf("Shift+1 = %+v", got)
	}
	h.release('!', gdkShiftMask, 10)
	h.press('€', gdkMod5Mask, 26)
	if got := h.last(); got.Text != "e" || got.Typed != "€" || !got.AltGr {
		t.Fatalf("AltGr+e = %+v", got)
	}
	h.release('€', gdkMod5Mask, 26)
}
