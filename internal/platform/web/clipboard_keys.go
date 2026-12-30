package web

import "github.com/vivaui/viva/gfx"

func clipboardTextChord(key string, modifiers, primary gfx.Modifiers) bool {
	return modifiers == primary && (key == "c" || key == "x" || key == "v")
}
