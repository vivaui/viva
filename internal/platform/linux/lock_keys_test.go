package linux

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

// The lock keys follow the modifier state the server reports: Caps Lock is the
// Lock modifier, and Num Lock is whatever modifier the keyboard's modifier map
// puts it on, which is not always Mod2.
func TestLockKeysFollowTheModifierState(t *testing.T) {
	noteLockKeys(xcbModLock|xcbMod2, xcbModLock, xcbMod2)
	if got := LockKeys(); !got.CapsLock || !got.NumLock || got.ScrollLock {
		t.Errorf("both on: %+v, want Caps Lock and Num Lock on", got)
	}
	noteLockKeys(xcbModLock, xcbModLock, xcbMod2)
	if got := LockKeys(); !got.CapsLock || got.NumLock {
		t.Errorf("Caps Lock alone: %+v, want only Caps Lock on", got)
	}
	noteLockKeys(0, xcbModLock, xcbMod2)
	if got := LockKeys(); got != (gfx.LockKeys{}) {
		t.Errorf("none: %+v, want none on", got)
	}
	// A keyboard that puts Num Lock on Mod5 says so through the map, and Mod2
	// then says nothing.
	noteLockKeys(xcbMod2|xcbMod5, xcbModLock, xcbMod5)
	if got := LockKeys(); got.CapsLock || !got.NumLock {
		t.Errorf("Num Lock on Mod5: %+v, want only Num Lock on", got)
	}
}
