package linux

import (
	"sync/atomic"

	"github.com/vivaui/viva/gfx"
)

// The lock keys in lockKeysBits, as an X modifier state carries them: Caps Lock
// is the Lock modifier, Num Lock the modifier the keyboard's modifier map puts
// it on (Mod2 unless the map says otherwise). An X keyboard has no modifier for
// Scroll Lock, so that key is never reported on.
const (
	lockKeyCaps = 1 << iota
	lockKeyNum
)

// lockKeysBits is what the last modifier state this process saw said. The
// event loop writes it; LockKeys reads it from anywhere.
var lockKeysBits atomic.Uint32

// LockKeys reports which lock keys are on, as the X server last told this
// process: every key event carries the modifier state, and a window that gains
// the keyboard asks the server for it again, since another application may have
// changed it while this one had no keyboard. What it says is therefore as
// current as the last event of a focused window.
func LockKeys() gfx.LockKeys {
	bits := lockKeysBits.Load()
	return gfx.LockKeys{CapsLock: bits&lockKeyCaps != 0, NumLock: bits&lockKeyNum != 0}
}

// noteLockKeys records the lock keys in effect in a modifier state.
func noteLockKeys(state, capsMask, numMask uint16) {
	var bits uint32
	if state&capsMask != 0 {
		bits |= lockKeyCaps
	}
	if state&numMask != 0 {
		bits |= lockKeyNum
	}
	lockKeysBits.Store(bits)
}
