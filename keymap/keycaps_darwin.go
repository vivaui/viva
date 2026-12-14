package keymap

import "github.com/vivaui/viva/gfx"

// modifierKeycap is the symbol macOS draws for a modifier.
func modifierKeycap(modifier gfx.Modifiers) string {
	switch modifier {
	case gfx.ModifierControl:
		return "⌃"
	case gfx.ModifierAlt:
		return "⌥"
	case gfx.ModifierShift:
		return "⇧"
	default:
		return "⌘"
	}
}
