package windows

import (
	"fmt"
	"sync"
	"syscall"

	"github.com/vivaui/viva/internal/platform"
)

// The shortcuts Windows keeps for itself, taken for the window the way mstsc and FreeRDP take
// them for a remote desktop: a low-level keyboard hook that runs while the window is the
// foreground one, eats the shortcut before the system acts on it, and re-posts the same key to
// the window, which then reads it as any other key: the Windows key as a Meta key, Tab with Alt
// held as Tab. Nothing else changes in how the window hears the keyboard.
//
// The hook is installed on the thread that runs the windows, since Windows delivers a low-level
// hook through that thread's message pump, and only while a window that asked for it has the
// focus: while the hook exists every key of the desktop passes through it.

var (
	setWindowsHookEx    = user.NewProc("SetWindowsHookExW")
	unhookWindowsHookEx = user.NewProc("UnhookWindowsHookEx")
	callNextHookEx      = user.NewProc("CallNextHookEx")
	getForegroundWindow = user.NewProc("GetForegroundWindow")
	getAsyncKeyState    = user.NewProc("GetAsyncKeyState")
)

const (
	wmCaptureShortcuts = 32775
	whKeyboardLL       = 13
	llkhfExtended      = 0x01
	llkhfAltDown       = 0x20
	vkTab              = 0x09
	vkShift            = 0x10
	vkControl          = 0x11
	vkMenu             = 0x12
	vkEscape           = 0x1b
	vkLeftWin          = 0x5b
	vkRightWin         = 0x5c
	vkLShift           = 0xa0
	vkRShift           = 0xa1
	vkLControl         = 0xa2
	vkRControl         = 0xa3
	vkLMenu            = 0xa4
	vkRMenu            = 0xa5
	vkVolumeMute       = 0xad
	vkMediaPlayPause   = 0xb3
	vkPacket           = 0xe7
)

func asyncKeyDown(vk uintptr) bool {
	state, _, _ := getAsyncKeyState.Call(vk)
	return state&0x8000 != 0
}

// kbdLLHook is the KBDLLHOOKSTRUCT a low-level keyboard hook receives.
type kbdLLHook struct {
	VkCode      uint32
	ScanCode    uint32
	Flags       uint32
	Time        uint32
	DwExtraInfo uintptr
}

// shortcutHook is the hook shared by every window. Its fields belong to the thread that runs the
// windows, which installs it and receives what it sees.
var shortcutHook struct {
	handle   uintptr
	users    int
	callback uintptr
	once     sync.Once
	// taken is the keys whose press was eaten and whose release has not come yet, so the
	// release is eaten too: the Windows key opens the Start menu when it is let go.
	taken [256]bool
}

// CaptureSystemShortcuts has the window take the system's shortcuts while it has the keyboard
// focus, and give them back as soon as it has not. It is safe to call from any goroutine.
func (window *nativeWindow) CaptureSystemShortcuts(capture bool) error {
	if window == nil || window.closed.Load() || window.state.window == 0 {
		return fmt.Errorf("windows: shortcut capture requires a running window")
	}
	window.state.shortcuts.Store(capture)
	if posted, _, callErr := postMessage.Call(window.state.window, wmCaptureShortcuts, 0, 0); posted == 0 {
		return windowsCallError("capture shortcuts", callErr)
	}
	return nil
}

// syncShortcutHook installs the hook while this window wants the shortcuts and has the focus, and
// removes it when no window does. It runs on the windows' thread.
func (state *windowState) syncShortcutHook() {
	if !state.shortcuts.Load() {
		shortcutHook.taken = [256]bool{}
	}
	want := (state.shortcuts.Load() || state.menuKeys.open || state.menuKeys.held != 0) && state.focused && state.window != 0
	if want == state.shortcutsHeld {
		return
	}
	state.shortcutsHeld = want
	if want {
		shortcutHook.users++
		if shortcutHook.handle == 0 {
			shortcutHook.once.Do(func() { shortcutHook.callback = syscall.NewCallback(shortcutHookProc) })
			handle, _, _ := setWindowsHookEx.Call(whKeyboardLL, shortcutHook.callback, state.application.instance, 0)
			shortcutHook.handle = handle // 0 leaves the shortcuts with the system
		}
		return
	}
	shortcutHook.users--
	if shortcutHook.users <= 0 {
		shortcutHook.users = 0
		if shortcutHook.handle != 0 {
			unhookWindowsHookEx.Call(shortcutHook.handle)
			shortcutHook.handle = 0
		}
		shortcutHook.taken = [256]bool{}
	}
}

// shortcutHookProc is the hook's callback. It must be quick, and it must not fail: a callback
// that stalls is removed by Windows, and a panic would end the process.
func shortcutHookProc(code, kind, data uintptr) (result uintptr) {
	defer func() {
		if recovered := recover(); recovered != nil {
			platform.ReportFault("shortcut hook", recovered)
			result = 0
		}
	}()
	if code == 0 {
		// This hook runs for the desktop. Look at the payload only for
		// an opted-in, focused Viva window that is actually foreground.
		foreground, _, _ := getForegroundWindow.Call()
		if value, found := windowStates.Load(foreground); found {
			state := value.(*windowState)
			if state.focused && state.shortcutsHeld {
				event := (*kbdLLHook)(pointer(data))
				if (state.menuKeys.open || state.menuKeys.held != 0) && state.takePhysicalMenuKey(kind, event) ||
					state.shortcuts.Load() && state.takeSystemShortcut(kind, event) {
					return 1
				}
			}
		}
	}
	result, _, _ = callNextHookEx.Call(shortcutHook.handle, code, kind, data)
	return result
}

// takeSystemShortcut decides whether this key belongs to the captured keyboard
// and, if so, hands it to the foreground window as an ordinary key message so
// neither the shell nor host global hotkeys (RegisterHotKey or earlier hooks)
// intercept it first.
func (state *windowState) takeSystemShortcut(kind uintptr, event *kbdLLHook) bool {
	if event.VkCode == 0 || event.VkCode > 0xff {
		return false
	}
	down := kind == wmKeyDown || kind == wmSysKeyDown
	vk := event.VkCode
	altDown := event.Flags&llkhfAltDown != 0
	imeFieldFocused := state.textEnabled && !state.textInput.DisableIME
	if imeFieldFocused {
		if !shortcutKeyBelongsToSystem(vk, down, altDown, shortcutHook.taken[vk]) {
			return false
		}
	} else if !shortcutKeyBelongsToCapture(vk, down, shortcutHook.taken[vk]) {
		return false
	}
	wasTaken := shortcutHook.taken[vk]
	shortcutHook.taken[vk] = down
	message := uintptr(wmKeyDown)
	switch {
	case down && altDown:
		message = wmSysKeyDown
	case !down && altDown:
		message = wmSysKeyUp
	case !down:
		message = wmKeyUp
	}
	postMessage.Call(state.window, message, uintptr(vk), shortcutKeyLParam(event, down, altDown, wasTaken))
	return true
}

// shortcutKeyBelongsToCapture reports whether a key should be intercepted by the
// low-level hook when the window captures all non-IME keyboard input (such as a
// remote desktop session). Standard modifiers and lock keys pass through so
// Windows keeps keyboard state, TranslateMessage, and lock LEDs in sync; every
// other key (including function keys, PrintScreen, Win keys, and chords) is
// eaten before host RegisterHotKey or earlier hooks can act on it.
func shortcutKeyBelongsToCapture(vk uint32, down, tookPress bool) bool {
	if !down {
		return tookPress || vk == vkLeftWin || vk == vkRightWin
	}
	switch vk {
	case 0,
		vkShift, vkLShift, vkRShift,
		vkControl, vkLControl, vkRControl,
		vkMenu, vkLMenu, vkRMenu,
		vkCapital, vkNumLock, vkScroll,
		vkProcessKey, vkPacket:
		return false
	}
	if vk >= vkVolumeMute && vk <= vkMediaPlayPause {
		return false
	}
	return true
}

// shortcutKeyBelongsToSystem says whether the key is part of a shortcut the system keeps: the
// Windows key and every chord it starts, Alt+Tab, Alt+Esc and Ctrl+Esc (which includes
// Ctrl+Shift+Esc). The release of a key whose press was eaten is eaten as well.
func shortcutKeyBelongsToSystem(vk uint32, down, altDown, tookPress bool) bool {
	if !down && tookPress {
		return true
	}
	if vk == vkLeftWin || vk == vkRightWin {
		return true // the Windows key alone opens the Start menu
	}
	if !down {
		return false
	}
	held := func(keys ...uintptr) bool {
		for _, key := range keys {
			if asyncKeyDown(key) {
				return true
			}
		}
		return false
	}
	switch {
	case shortcutHook.taken[vkLeftWin] || shortcutHook.taken[vkRightWin] || held(vkLeftWin, vkRightWin):
		return true
	case (altDown || held(vkLMenu, vkRMenu)) && (vk == vkTab || vk == vkEscape): // Alt, left and right
		return true
	case held(vkLControl, vkRControl) && vk == vkEscape: // Control, left and right
		return true
	}
	return false
}

// shortcutKeyLParam is the lParam Windows would have given the key's message: repeat count,
// scan code, the extended-key flag, the Alt context, the previous state and the transition.
func shortcutKeyLParam(event *kbdLLHook, down, altDown, wasTaken bool) uintptr {
	lParam := uintptr(1) | uintptr(event.ScanCode&0xff)<<16
	if event.Flags&llkhfExtended != 0 {
		lParam |= 1 << 24
	}
	if altDown {
		lParam |= 1 << 29
	}
	if !down {
		lParam |= 1<<30 | 1<<31
	} else if wasTaken {
		// The press before this one was eaten as down, so the key was already
		// down: this one repeats it. The press that first takes a key says it
		// was up before (bit 30 clear), or a terminal reading it as auto-repeat
		// drops the very press that would have set the modifier.
		lParam |= 1 << 30
	}
	return lParam
}
