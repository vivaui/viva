package app

import "github.com/vivaui/viva/gfx"

// LockKeys reports which of this computer's keyboard lock keys are on (see
// gfx.LockKeys). It reads the state when called; nothing tells an application
// that it changed, so ask when the keyboard comes back: a window regaining
// focus, or a session that is about to tell another machine what its keyboard
// types.
//
// Call it on the event-loop thread: Windows and Linux answer from the thread
// that owns the window, and on the browser from the last key event the page saw.
//
// Windows reports all three, macOS Caps Lock alone (the others do not exist
// there) and Linux Caps Lock and Num Lock from the X server, whose keyboard has
// no Scroll Lock modifier; a platform that cannot tell reports the key off.
func LockKeys() gfx.LockKeys { return nativeLockKeys() }
