//go:build !android

package linux

import "unsafe"

// noteLockKeys records the lock keys in effect in the state of an X event.
func (win *window) noteLockKeys(state uint16) {
	noteLockKeys(state, xcbModLock, win.keymap.numLockMask())
}

// modifierState asks the server which modifiers are in effect right now: a
// pointer query answers with them, and unlike a key event it needs no event to
// have arrived. False when the server does not answer.
func (win *window) modifierState() (uint16, bool) {
	if win.api == nil || win.connection == 0 {
		return 0, false
	}
	var nativeError unsafe.Pointer
	reply := win.api.queryPointerReply(win.connection, win.api.queryPointer(win.connection, win.screen.Root), &nativeError)
	if nativeError != nil {
		win.api.free(nativeError)
	}
	if reply == nil {
		return 0, false
	}
	defer win.api.free(unsafe.Pointer(reply))
	return reply.Mask, true
}
