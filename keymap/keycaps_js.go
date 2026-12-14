//go:build js && wasm

package keymap

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platformid"
)

// modifierKeycap names a modifier the way the platform under the page does: the
// symbols macOS draws on a Mac, the words Windows and Linux print elsewhere.
func modifierKeycap(modifier gfx.Modifiers) string {
	if platformid.Mac {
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
	switch modifier {
	case gfx.ModifierControl:
		return "Ctrl"
	case gfx.ModifierAlt:
		return "Alt"
	case gfx.ModifierShift:
		return "Shift"
	default:
		return "Win"
	}
}
