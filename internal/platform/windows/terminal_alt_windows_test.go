package windows

import (
	"runtime"
	"syscall"
	"testing"
	"unsafe"

	"github.com/vivaui/viva/internal/input"
	"github.com/vivaui/viva/internal/platform"
)

// Exercise the queue boundary, rather than just keyDown: TranslateMessage can
// enqueue a system character even when the subsequent key handler returns zero.
func TestQueuedTerminalAltKeysBypassSystemCharacterTranslation(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var original [256]byte
	getKeyboardState.Call(uintptr(unsafe.Pointer(&original[0])))
	setState := user.NewProc("SetKeyboardState")
	defer setState.Call(uintptr(unsafe.Pointer(&original[0])))
	previous := active.Load()
	defer active.Store(previous)
	class, _ := syscall.UTF16PtrFromString("STATIC")
	window, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, ^uintptr(2), 0, 0, 0)
	if window == 0 {
		t.Fatal(err)
	}
	defer destroyWindow.Call(window)
	defer windowStates.Delete(window)
	peek := user.NewProc("PeekMessageW")
	drain := func() (chars []uintptr) {
		var msg windowsMessage
		for {
			ok, _, _ := peek.Call(uintptr(unsafe.Pointer(&msg)), window, 0, 0, 1)
			if ok == 0 {
				return
			}
			if msg.Message == wmChar || msg.Message == 0x106 {
				chars = append(chars, msg.WParam)
			}
		}
	}
	drain()
	for _, raw := range []bool{false, true} {
		for _, vk := range []uintptr{'V', 'B', 'F', 0x2e} {
			var keys [256]byte
			keys[0x12], keys[0xa4], keys[vk] = 0x80, 0x80, 0x80
			if ok, _, err := setState.Call(uintptr(unsafe.Pointer(&keys[0]))); ok == 0 {
				t.Fatal(err)
			}
			var events []platform.KeyEvent
			state := &windowState{textEnabled: true, textInput: platform.TextInput{Terminal: true, KeyReleases: raw}}
			state.config.OnKey = func(e platform.KeyEvent) (platform.Frame, error) {
				events = append(events, e)
				return platform.Frame{}, nil
			}
			windowStates.Store(window, state)
			event := message{Window: window, Kind: wmSysKeyDown, First: vk, Second: 1 | 1<<29}
			var application windowsApplication
			application.dispatch(&event)
			if len(events) != 1 || events[0].Modifiers != input.ModifierAlt {
				t.Errorf("raw=%v vk=%#x: events=%+v", raw, vk, events)
			}
			if chars := drain(); len(chars) != 0 {
				t.Errorf("raw=%v vk=%#x: unexpected character messages %#x", raw, vk, chars)
			}
			if state.shortcutOffered {
				t.Error("consumed terminal key left shortcut offer pending")
			}
			windowStates.Delete(window)
		}
	}
	// Application shortcuts retain first refusal; composition and the native
	// Alt+F4 path must not be intercepted by terminal pretranslation. A normal
	// terminal does not ask for key releases, so both paths must leave Alt+F4
	// to the system close.
	for _, releases := range []bool{false, true} {
		for _, scenario := range []string{"shortcut", "composition", "Alt+F4"} {
			var keys [256]byte
			keys[0x12], keys[0xa4] = 0x80, 0x80
			setState.Call(uintptr(unsafe.Pointer(&keys[0])))
			state := &windowState{textEnabled: true, textInput: platform.TextInput{Terminal: true, KeyReleases: releases}}
			gotKey, gotShortcut := false, false
			state.config.OnKey = func(platform.KeyEvent) (platform.Frame, error) { gotKey = true; return platform.Frame{}, nil }
			state.config.OnShortcut = func(platform.KeyEvent) (platform.Frame, bool, error) {
				gotShortcut = true
				return platform.Frame{}, true, nil
			}
			vk := uintptr('V')
			if scenario == "composition" {
				state.imeComposing = true
			}
			if scenario == "Alt+F4" {
				vk = 0x73
			}
			windowStates.Store(window, state)
			handled := offerQueuedShortcut(&message{Window: window, Kind: wmSysKeyDown, First: vk, Second: 1 | 1<<29})
			if handled != (scenario == "shortcut") || gotShortcut != (scenario == "shortcut") || gotKey {
				t.Errorf("releases=%v %s: handled=%v shortcut=%v key=%v", releases, scenario, handled, gotShortcut, gotKey)
			}
			windowStates.Delete(window)
		}
	}

	// A normal letter and AltGr must still reach character translation.
	for _, altGr := range []bool{false, true} {
		var keys [256]byte
		keys['A'] = 0x80
		if altGr {
			keys[0x11], keys[0xa2], keys[0x12], keys[0xa5] = 0x80, 0x80, 0x80, 0x80
		}
		setState.Call(uintptr(unsafe.Pointer(&keys[0])))
		state := &windowState{textEnabled: true, textInput: platform.TextInput{Terminal: true}}
		windowStates.Store(window, state)
		if offerQueuedShortcut(&message{Window: window, Kind: wmKeyDown, First: 'A', Second: 1}) {
			t.Errorf("AltGr=%v: text key consumed", altGr)
		}
		windowStates.Delete(window)
	}
}

func BenchmarkQueuedTerminalAltKey(b *testing.B) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var original [256]byte
	getKeyboardState.Call(uintptr(unsafe.Pointer(&original[0])))
	setState := user.NewProc("SetKeyboardState")
	defer setState.Call(uintptr(unsafe.Pointer(&original[0])))
	keys := original
	keys[0x12], keys[0xa4], keys[0x11], keys[0xa2], keys[0xa3] = 0x80, 0x80, 0, 0, 0
	setState.Call(uintptr(unsafe.Pointer(&keys[0])))
	const window = 0x51a099
	state := &windowState{textEnabled: true, textInput: platform.TextInput{Terminal: true}}
	state.config.OnKey = func(platform.KeyEvent) (platform.Frame, error) { return platform.Frame{}, nil }
	windowStates.Store(uintptr(window), state)
	previous := active.Load()
	defer active.Store(previous)
	defer windowStates.Delete(uintptr(window))
	event := message{Window: window, Kind: wmSysKeyDown, First: 'F', Second: 1 | 1<<29}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		offerQueuedShortcut(&event)
	}
}
