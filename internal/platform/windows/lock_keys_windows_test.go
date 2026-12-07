package windows

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

// The toggle bit of a lock key is the low one; the high bit says the key is
// held, which a lock key is only while it is being pressed, and says nothing
// about whether it is on.
func TestLockKeysOfReadsTheToggleBits(t *testing.T) {
	var keys [256]byte
	if got := lockKeysOf(&keys); got != (gfx.LockKeys{}) {
		t.Errorf("nothing toggled: %+v, want none on", got)
	}
	keys[vkCapital] = 0x01 // toggled, not held
	keys[vkNumLock] = 0x81 // held and toggled
	if got := lockKeysOf(&keys); !got.CapsLock || !got.NumLock || got.ScrollLock {
		t.Errorf("Caps Lock and Num Lock toggled: %+v, want both on", got)
	}
	keys[vkCapital] = 0x80 // held, not toggled
	keys[vkNumLock] = 0
	keys[vkScroll] = 0x01
	if got := lockKeysOf(&keys); got.CapsLock || got.NumLock || !got.ScrollLock {
		t.Errorf("Caps Lock held, Scroll Lock toggled: %+v, want only Scroll Lock on", got)
	}
}
