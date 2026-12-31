package windows

import (
	"runtime"
	"testing"
	"unsafe"

	"github.com/vivaui/viva/internal/input"
	"github.com/vivaui/viva/internal/platform"
)

// Use the thread's keyboard state and the real TranslateMessage queue without
// sending any input to the foreground window.
func rawTerminalWindow(t testing.TB) (*windowState, func(byte), func(uintptr, uintptr)) {
	t.Helper()
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	previous := active.Load()
	t.Cleanup(func() { active.Store(previous) })
	name, instance, unregister := registerSessionTestClass(t, "VivaRawTerminalKeyTest")
	t.Cleanup(unregister)
	app := &windowsApplication{className: name, instance: instance}
	state, hwnd := openHiddenTestWindow(t, app, name, instance, platform.Config{})
	t.Cleanup(func() { destroyWindow.Call(hwnd) })
	state.ready, state.textEnabled, state.caretVisible = true, true, true
	state.textInput = platform.TextInput{Terminal: true, KeyReleases: true, DisableIME: true}

	var saved [256]byte
	if ok, _, err := getKeyboardState.Call(uintptr(unsafe.Pointer(&saved[0]))); ok == 0 {
		t.Fatal(err)
	}
	set := user.NewProc("SetKeyboardState")
	t.Cleanup(func() { set.Call(uintptr(unsafe.Pointer(&saved[0]))) })
	meta := func(vk byte) {
		var keys [256]byte
		if vk != 0 {
			keys[vk] = 0x80
		}
		if ok, _, err := set.Call(uintptr(unsafe.Pointer(&keys[0]))); ok == 0 {
			t.Fatal(err)
		}
	}
	send := func(vk, flags uintptr) {
		m := message{Window: hwnd, Kind: wmKeyDown, First: vk, Second: flags | 1}
		if flags&(1<<31) != 0 {
			m.Kind = wmKeyUp
		}
		app.dispatch(&m)
		for {
			if ok, _, _ := peekWakeMessage.Call(uintptr(unsafe.Pointer(&m)), hwnd, wmChar, wmChar, 1); ok == 0 {
				break
			}
			app.dispatch(&m)
		}
	}
	return state, meta, send
}

func TestRawTerminalMetaDoesNotAlsoInsertText(t *testing.T) {
	state, meta, send := rawTerminalWindow(t)
	var events []platform.KeyEvent
	var text string
	state.config.OnKey = func(e platform.KeyEvent) (platform.Frame, error) {
		events = append(events, e)
		return platform.Frame{}, nil
	}
	state.textInput.OnEvent = func(e platform.TextEvent) (platform.TextState, error) {
		if e.Kind == platform.TextInsert {
			text += e.Text
		}
		return platform.TextState{}, nil
	}
	// A window gaining focus while Win is held can see the modifier
	// without ever having received its press.
	windowProc(state.window, wmKillFocus, 0, 0)
	meta(vkLeftWin)
	windowProc(state.window, wmSetFocus, 0, 0)
	const repeat = 1 << 30
	const release = repeat | 1<<31
	for _, vk := range []uintptr{'1', 'A', 'A', ' '} {
		events = nil
		send(vk, 0)
		send(vk, repeat)
		send(vk, release)
		if len(events) != 3 || events[0].Modifiers != input.ModifierMeta || events[0].Repeat || !events[1].Repeat || !events[2].Release {
			t.Fatalf("%c: raw events %+v", vk, events)
		}
		if text != "" {
			t.Errorf("%c: extra text %q", vk, text)
			text = ""
		}
	}
	// A complete Windows shortcut still reaches the raw terminal.
	events = nil
	meta(vkRightWin)
	send(vkRightWin, 0)
	send('A', 0)
	send('A', release)
	meta(0)
	send(vkRightWin, release)
	if len(events) != 4 || events[0].Key != input.KeyMetaRight || events[1].Text != "a" || !events[2].Release || !events[3].Release || text != "" {
		t.Fatalf("Win+A: events=%+v text=%q", events, text)
	}
	events = nil
	send(' ', 0)
	send(' ', release)
	windowProc(state.window, wmChar, '啊', 0)
	if len(events) != 2 || events[0].Typed != " " || !events[1].Release || text != "啊" {
		t.Fatalf("plain key and independent commit: events=%+v text=%q", events, text)
	}
	if state.err != nil {
		t.Fatal(state.err)
	}
}

func TestQueuedMetaRespectsShortcutAndTextOwners(t *testing.T) {
	state, meta, send := rawTerminalWindow(t)
	meta(vkLeftWin)
	var shortcuts, keys int
	state.config.OnShortcut = func(platform.KeyEvent) (platform.Frame, bool, error) {
		shortcuts++
		return platform.Frame{}, true, nil
	}
	state.config.OnKey = func(platform.KeyEvent) (platform.Frame, error) { keys++; return platform.Frame{}, nil }
	send('A', 0)
	if shortcuts != 1 || keys != 0 {
		t.Fatalf("handled chord: shortcuts=%d keys=%d", shortcuts, keys)
	}
	state.config.OnShortcut = nil
	m := message{Window: state.window, Kind: wmKeyDown, First: 'A', Second: 1}
	state.imeComposing = true
	if offerQueuedShortcut(&m) {
		t.Error("took an IME key")
	}
	state.imeComposing = false
	state.textInput = platform.TextInput{}
	if offerQueuedShortcut(&m) {
		t.Error("took a text field key")
	}
	state.textInput.Terminal = true
	if offerQueuedShortcut(&m) {
		t.Error("took a terminal key without raw releases")
	}
	if keys != 0 {
		t.Errorf("unexpected raw keys: %d", keys)
	}
}

func BenchmarkRawTerminalKey(b *testing.B) {
	for _, tc := range []struct {
		name string
		vk   byte
	}{{"Plain", 0}, {"Meta", vkLeftWin}} {
		b.Run(tc.name, func(b *testing.B) {
			state, meta, send := rawTerminalWindow(b)
			meta(tc.vk)
			state.config.OnKey = func(platform.KeyEvent) (platform.Frame, error) { return platform.Frame{}, nil }
			state.textInput.OnEvent = func(platform.TextEvent) (platform.TextState, error) { return platform.TextState{}, nil }
			b.ReportAllocs()
			for b.Loop() {
				send('A', 0x1e<<16)
			}
			if state.err != nil {
				b.Fatal(state.err)
			}
		})
	}
}
