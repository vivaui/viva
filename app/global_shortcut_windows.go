//go:build windows

package app

import (
	"strconv"

	"github.com/vivaui/viva/gfx"
	windowsplatform "github.com/vivaui/viva/internal/platform/windows"
)

func nativeRegisterGlobalShortcutWithResult(s GlobalShortcut, pressed func(), completed func(GlobalShortcutResult)) (func(), error) {
	stop, err := nativeRegisterGlobalShortcut(s, pressed)
	if err == nil && completed != nil {
		completed(GlobalShortcutResult{Status: GlobalShortcutBound})
	}
	return stop, err
}

// punctuationVirtualKeys are the VK_OEM codes at the US layout's positions.
// Unlike letters and digits, these keys' codes are not their ASCII values.
var punctuationVirtualKeys = map[string]uint32{
	";": 0xba, "=": 0xbb, ",": 0xbc, "-": 0xbd, ".": 0xbe, "/": 0xbf,
	"`": 0xc0, "[": 0xdb, "\\": 0xdc, "]": 0xdd, "'": 0xde,
}

func nativeRegisterGlobalShortcut(s GlobalShortcut, pressed func()) (func(), error) {
	var modifiers uint32
	if s.Modifiers&gfx.ModifierAlt != 0 {
		modifiers |= 1
	}
	if s.Modifiers&gfx.ModifierControl != 0 {
		modifiers |= 2
	}
	if s.Modifiers&gfx.ModifierShift != 0 {
		modifiers |= 4
	}
	if s.Modifiers&gfx.ModifierMeta != 0 {
		modifiers |= 8
	}
	key := uint32(0)
	if virtualKey, ok := punctuationVirtualKeys[s.Key]; ok {
		key = virtualKey
	} else if len(s.Key) == 1 {
		key = uint32(s.Key[0])
	} else if s.Key[0] == 'F' {
		n, _ := strconv.Atoi(s.Key[1:])
		key = uint32(0x70 + n - 1)
	} else {
		switch s.Key {
		case "SPACE":
			key = 0x20
		case "ENTER":
			key = 0x0d
		case "ESCAPE":
			key = 0x1b
		case "TAB":
			key = 9
		}
	}
	return windowsplatform.RegisterGlobalShortcut(modifiers, key, pressed)
}
