//go:build js && wasm

package web

import (
	"sync/atomic"
	"syscall/js"

	"github.com/vivaui/viva/gfx"
)

// The lock keys in lockKeysBits.
const (
	lockKeyCaps = 1 << iota
	lockKeyNum
	lockKeyScroll
)

var lockKeys atomic.Uint32

// LockKeys reports which lock keys are on, as the last key event the page saw
// said. A browser lets a page ask a key event for the state of a lock key and
// offers nothing else, so the answer is as current as the last key the page
// received: it is what the user typed with.
func LockKeys() gfx.LockKeys {
	bits := lockKeys.Load()
	return gfx.LockKeys{
		CapsLock:   bits&lockKeyCaps != 0,
		NumLock:    bits&lockKeyNum != 0,
		ScrollLock: bits&lockKeyScroll != 0,
	}
}

// noteLockKeys records what a key event says about the lock keys.
func noteLockKeys(event js.Value) {
	if event.Get("getModifierState").Type() != js.TypeFunction {
		return
	}
	var bits uint32
	if event.Call("getModifierState", "CapsLock").Bool() {
		bits |= lockKeyCaps
	}
	if event.Call("getModifierState", "NumLock").Bool() {
		bits |= lockKeyNum
	}
	if event.Call("getModifierState", "ScrollLock").Bool() {
		bits |= lockKeyScroll
	}
	lockKeys.Store(bits)
}
