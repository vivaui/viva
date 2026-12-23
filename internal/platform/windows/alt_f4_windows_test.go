//go:build windows

package windows

import (
	"runtime"
	"sync"
	"testing"
	"time"
	"unsafe"

	"github.com/vivaui/viva/internal/input"
	"github.com/vivaui/viva/internal/platform"
)

const vkF4 = 0x73

// Alt+F4 is the system's close gesture for every window that has not taken
// the system shortcuts, whatever owns the keyboard: a terminal (with or
// without key releases) or an application OnKey handler. Only a window that
// captures the shortcuts receives it as an ordinary key.
func TestAltF4KeyIsLeftToSystemUnlessShortcutsCaptured(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	var original [256]byte
	getKeyboardState.Call(uintptr(unsafe.Pointer(&original[0])))
	setState := user.NewProc("SetKeyboardState")
	defer setState.Call(uintptr(unsafe.Pointer(&original[0])))
	keys := original
	keys[0x12], keys[0xa4] = 0x80, 0x80 // Alt held
	if ok, _, callErr := setState.Call(uintptr(unsafe.Pointer(&keys[0]))); ok == 0 {
		t.Fatal(callErr)
	}

	className, instance, unregister := registerSessionTestClass(t, "VivaAltF4WindowTest")
	defer unregister()

	application := &windowsApplication{className: className, instance: instance}
	var events []platform.KeyEvent
	state, hwnd := openHiddenTestWindow(t, application, className, instance, platform.Config{
		OnKey: func(event platform.KeyEvent) (platform.Frame, error) {
			events = append(events, event)
			return platform.Frame{}, nil
		},
	})
	state.ready = true
	defer func() {
		if valid, _, _ := isWindow.Call(hwnd); valid != 0 {
			destroyWindow.Call(hwnd)
		}
	}()

	for _, tc := range []struct {
		name        string
		textEnabled bool
		input       platform.TextInput
		captured    bool
		sends       bool
	}{
		{name: "terminal", textEnabled: true, input: platform.TextInput{Terminal: true}},
		{name: "terminal releases", textEnabled: true, input: platform.TextInput{Terminal: true, KeyReleases: true}},
		{name: "application keys"},
		{name: "captured terminal", textEnabled: true, input: platform.TextInput{Terminal: true}, captured: true, sends: true},
		{name: "captured releases", textEnabled: true, input: platform.TextInput{Terminal: true, KeyReleases: true}, captured: true, sends: true},
		{name: "captured application keys", captured: true, sends: true},
	} {
		state.textEnabled = tc.textEnabled
		state.textInput = tc.input
		state.shortcuts.Store(tc.captured)
		events = events[:0]

		application.dispatch(&message{Window: hwnd, Kind: wmSysKeyDown, First: vkF4, Second: 1 | 1<<29})

		if tc.sends {
			if len(events) != 1 || events[0].Key != input.KeyF4 || events[0].Modifiers&input.ModifierAlt == 0 {
				t.Errorf("%s: keys = %+v, want one Alt+F4", tc.name, events)
			}
		} else if len(events) != 0 {
			t.Errorf("%s: keys = %+v, want none", tc.name, events)
		}
	}
}

// The keyboard path through the real window procedure: a system Alt+F4
// closes a window whose OnKey handler does not capture the system shortcuts.
func TestRealAltF4ClosesWindow(t *testing.T) {
	var mu sync.Mutex
	var keys []platform.KeyEvent
	ready := make(chan *nativeWindow, 1)
	done := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		done <- RunApplication(func(application platform.Application) error {
			opened, err := application.OpenWindow(platform.Config{
				Title: "alt-f4 close", Width: 320, Height: 200,
				OnKey: func(event platform.KeyEvent) (platform.Frame, error) {
					mu.Lock()
					keys = append(keys, event)
					mu.Unlock()
					return platform.Frame{}, nil
				},
				OnCloseRequest: func(allow func()) { allow() },
			})
			if err == nil {
				ready <- opened.(*nativeWindow)
			}
			return err
		})
	}()
	var window *nativeWindow
	select {
	case window = <-ready:
	case err := <-done:
		t.Fatalf("opening window: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("the window never opened")
	}
	closeAndWait := func() {
		window.Close()
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("the window did not close")
		}
	}

	switchToThisWnd.Call(window.state.window, 1)
	foreground := func() bool {
		handle, _, _ := getForegroundWindow.Call()
		return handle == window.state.window
	}
	deadline := time.Now().Add(5 * time.Second)
	for !foreground() && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if !foreground() {
		closeAndWait()
		t.Skip("this session lets no window take the foreground")
	}

	type press = struct {
		vk   uint16
		down bool
	}
	sendKeys(t, press{0x12, true}, press{vkF4, true}, press{vkF4, false}, press{0x12, false})
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		mu.Lock()
		got := append([]platform.KeyEvent(nil), keys...)
		mu.Unlock()
		closeAndWait()
		t.Fatalf("Alt+F4 did not close the window; keys = %+v", got)
	}
}
