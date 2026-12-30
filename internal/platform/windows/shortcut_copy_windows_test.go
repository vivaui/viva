package windows

import (
	"runtime"
	"testing"
	"unsafe"

	"github.com/vivaui/viva/internal/input"
	"github.com/vivaui/viva/internal/platform"
)

func TestWMCopyRoutesToShortcut(t *testing.T) {
	const testWindow uintptr = 0x51a001
	var got []platform.KeyEvent
	state := &windowState{
		ready: true,
		config: platform.Config{
			OnShortcut: func(event platform.KeyEvent) (platform.Frame, bool, error) {
				got = append(got, event)
				return platform.Frame{}, true, nil
			},
		},
	}
	windowStates.Store(testWindow, state)
	defer windowStates.Delete(testWindow)

	if result := windowProc(testWindow, wmCopy, 0, 0); result != 0 {
		t.Fatalf("wmCopy returned %d, want 0", result)
	}
	if len(got) != 1 || got[0].Modifiers != input.ModifierControl || got[0].Text != "c" {
		t.Fatalf("wmCopy shortcut events = %+v, want single Ctrl+c", got)
	}
}

func TestQueuedKeyDownClearsShortcutOfferedBeforeWindowProc(t *testing.T) {
	const testWindow uintptr = 0x51a002
	shortcuts := 0
	state := &windowState{
		ready: true,
		config: platform.Config{
			OnShortcut: func(event platform.KeyEvent) (platform.Frame, bool, error) {
				shortcuts++
				return platform.Frame{}, false, nil
			},
		},
	}
	windowStates.Store(testWindow, state)
	defer windowStates.Delete(testWindow)

	if handled := offerQueuedShortcut(&message{Window: testWindow, Kind: wmKeyDown, First: 'C'}); handled {
		t.Fatal("unmodified queued key was unexpectedly handled as a shortcut")
	}
	if shortcuts != 1 {
		t.Fatalf("queued shortcut calls = %d, want 1", shortcuts)
	}
	if !state.shortcutOffered {
		t.Fatal("offerQueuedShortcut did not mark shortcutOffered for the paired windowProc")
	}
	windowProc(testWindow, wmKeyDown, 'C', 0)
	if state.shortcutOffered {
		t.Fatal("windowProc did not clear shortcutOffered")
	}
	if shortcuts != 1 {
		t.Fatalf("shortcut calls after windowProc = %d, want 1", shortcuts)
	}
}

// releaseAllKeys makes the test's thread see every key up until the test ends,
// locking the test to that thread, whatever the desktop holds: an Alt the
// desktop still read as held made a plain key read as a terminal's Alt chord.
func releaseAllKeys(t *testing.T) {
	t.Helper()
	runtime.LockOSThread()
	var original, released [256]byte
	getKeyboardState.Call(uintptr(unsafe.Pointer(&original[0])))
	setState := user.NewProc("SetKeyboardState")
	if ok, _, err := setState.Call(uintptr(unsafe.Pointer(&released[0]))); ok == 0 {
		runtime.UnlockOSThread()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		setState.Call(uintptr(unsafe.Pointer(&original[0])))
		runtime.UnlockOSThread()
	})
}

func TestSentPrintableKeyDownOffersShortcutToTerminal(t *testing.T) {
	for _, handled := range []bool{true, false} {
		name := "unhandled"
		if handled {
			name = "handled"
		}
		t.Run(name, func(t *testing.T) {
			releaseAllKeys(t) // on the subtest's own thread
			window := uintptr(0x51a010)
			if handled {
				window++
			}
			var events []platform.KeyEvent
			shortcuts := 0
			state := &windowState{
				ready:       true,
				textEnabled: true,
				textInput:   platform.TextInput{Terminal: true, KeyReleases: true},
				config: platform.Config{
					OnKey: func(event platform.KeyEvent) (platform.Frame, error) {
						events = append(events, event)
						return platform.Frame{}, nil
					},
					OnShortcut: func(event platform.KeyEvent) (platform.Frame, bool, error) {
						shortcuts++
						if event.Text != "x" {
							t.Errorf("shortcut text = %q, want x", event.Text)
						}
						return platform.Frame{}, handled, nil
					},
				},
			}
			previous := active.Load()
			windowStates.Store(window, state)
			defer func() {
				windowStates.Delete(window)
				active.Store(previous)
			}()

			windowProc(window, wmKeyDown, 'X', 0x2d<<16|1)
			if shortcuts != 1 {
				t.Fatalf("OnShortcut calls = %d, want 1", shortcuts)
			}
			if handled {
				if len(events) != 0 || state.pendingKey.set {
					t.Fatalf("handled shortcut sent key events %+v or left pending key %+v", events, state.pendingKey)
				}
				return
			}

			if !state.pendingKey.set {
				t.Fatal("unhandled shortcut did not preserve the terminal key press")
			}
			windowProc(window, wmChar, 'x', 0)
			windowProc(window, wmKeyUp, 'X', 0x2d<<16|1<<31|1)
			if len(events) != 2 || events[0].Release || !events[1].Release {
				t.Fatalf("terminal events = %+v, want one press followed by its release", events)
			}
			if events[0].Code == 0 || events[0].Code != events[1].Code {
				t.Fatalf("terminal key codes = %d, %d; want matching non-zero identities", events[0].Code, events[1].Code)
			}
		})
	}
}

func TestQueuedTerminalShortcutIsNotOfferedAgainInWindowProc(t *testing.T) {
	releaseAllKeys(t)
	const window uintptr = 0x51a020
	shortcuts := 0
	state := &windowState{
		ready:       true,
		textEnabled: true,
		textInput:   platform.TextInput{Terminal: true, KeyReleases: true},
		config: platform.Config{
			OnKey: func(platform.KeyEvent) (platform.Frame, error) { return platform.Frame{}, nil },
			OnShortcut: func(platform.KeyEvent) (platform.Frame, bool, error) {
				shortcuts++
				return platform.Frame{}, false, nil
			},
		},
	}
	previous := active.Load()
	windowStates.Store(window, state)
	defer func() {
		windowStates.Delete(window)
		active.Store(previous)
	}()

	event := &message{Window: window, Kind: wmKeyDown, First: 'X', Second: 0x2d<<16 | 1}
	if offerQueuedShortcut(event) {
		t.Fatal("unhandled queued shortcut was consumed")
	}
	windowProc(window, uintptr(event.Kind), event.First, event.Second)
	if shortcuts != 1 {
		t.Fatalf("OnShortcut calls = %d, want one queued offer", shortcuts)
	}
	if !state.pendingKey.set {
		t.Fatal("unhandled queued shortcut did not continue to terminal key dispatch")
	}
}
