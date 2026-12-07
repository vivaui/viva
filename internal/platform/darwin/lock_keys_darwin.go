//go:build darwin && !ios

package darwin

/*
#include <CoreGraphics/CoreGraphics.h>
*/
import "C"

import "github.com/vivaui/viva/gfx"

// LockKeys reports which lock keys are on. macOS has Caps Lock alone: a Mac
// keyboard has no Num Lock or Scroll Lock key, and the system keeps no such
// state. The combined session state is what the user sees in the menu bar, and
// it can be read from any thread.
func LockKeys() gfx.LockKeys {
	flags := uint64(C.CGEventSourceFlagsState(C.kCGEventSourceStateCombinedSessionState))
	return gfx.LockKeys{CapsLock: flags&uint64(C.kCGEventFlagMaskAlphaShift) != 0}
}
