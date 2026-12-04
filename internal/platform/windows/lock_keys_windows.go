package windows

import (
	"unsafe"

	"github.com/vivaui/viva/gfx"
)

// The virtual keys of the lock keys.
const (
	vkCapital = 0x14
	vkNumLock = 0x90
	vkScroll  = 0x91
)

// LockKeys reports which lock keys are on, from the keyboard state of the
// calling thread: the same array ToUnicodeEx reads, so it is what the keys type
// here. It answers nothing for a thread that never had the keyboard, which is
// why the caller asks on the window's own thread, and for a process that runs
// without a window (a tool, a test) it is all off.
func LockKeys() gfx.LockKeys {
	var keys [256]byte
	if ok, _, _ := getKeyboardState.Call(uintptr(unsafe.Pointer(&keys[0]))); ok == 0 {
		return gfx.LockKeys{}
	}
	return lockKeysOf(&keys)
}

// lockKeysOf reads the toggle bit (the low one) of each lock key in a keyboard
// state array; the high bit says the key is held, which a lock key is only
// while it is being pressed.
func lockKeysOf(keys *[256]byte) gfx.LockKeys {
	return gfx.LockKeys{
		CapsLock:   keys[vkCapital]&1 != 0,
		NumLock:    keys[vkNumLock]&1 != 0,
		ScrollLock: keys[vkScroll]&1 != 0,
	}
}
