package keymap

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/internal/platformid"
)

// Primary is the modifier that carries an application's own shortcuts on this
// platform: Command on macOS, Control elsewhere. It is a variable because the
// browser build runs on any operating system and reads the page's platform at
// startup; native builds keep their target's value.
var Primary = primaryModifier()

func primaryModifier() gfx.Modifiers {
	if platformid.Mac {
		return gfx.ModifierMeta
	}
	return gfx.ModifierControl
}
