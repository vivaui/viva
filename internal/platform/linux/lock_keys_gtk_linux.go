//go:build linux && !android

package linux

// noteLockKeys records the lock keys in effect in the state of a GDK event.
// GDK reports the server's modifiers as they are, so Caps Lock is the Lock mask
// and Num Lock the conventional Mod2, as on the XCB shell.
func (w *gtkWindow) noteLockKeys(state uint32) {
	noteLockKeys(uint16(state), gdkLockMask, gdkMod2Mask)
}

// modifierState asks GDK which modifiers are in effect right now, which on
// Wayland is the only way to learn them: the compositor sends no event for a
// lock key this window did not see. False when GDK has no keymap.
func (w *gtkWindow) modifierState() (uint16, bool) {
	if w.g == nil || w.g.gdkKeymapModifierState == nil || w.g.gdkKeymapDefault == nil {
		return 0, false
	}
	keymap := w.g.gdkKeymapDefault()
	if keymap == 0 {
		return 0, false
	}
	return uint16(w.g.gdkKeymapModifierState(keymap)), true
}
