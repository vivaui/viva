//go:build darwin || linux || windows

package capi

import (
	"testing"

	"github.com/vivaui/viva/gfx"
)

// TestKeycodeConstantsMatchGfxKeys keeps the VIVA_KEYCODE_* constants the
// header declares in step with the gfx.Key values a VivaKeyEvent carries.
func TestKeycodeConstantsMatchGfxKeys(t *testing.T) {
	cases := []struct {
		name string
		got  uint32
		want gfx.Key
	}{
		{"tab", keycodeTab, gfx.KeyTab},
		{"enter", keycodeEnter, gfx.KeyEnter},
		{"space", keycodeSpace, gfx.KeySpace},
		{"escape", keycodeEscape, gfx.KeyEscape},
		{"left", keycodeLeft, gfx.KeyLeft},
		{"right", keycodeRight, gfx.KeyRight},
		{"up", keycodeUp, gfx.KeyUp},
		{"down", keycodeDown, gfx.KeyDown},
		{"home", keycodeHome, gfx.KeyHome},
		{"end", keycodeEnd, gfx.KeyEnd},
		{"backspace", keycodeBackspace, gfx.KeyBackspace},
		{"delete", keycodeDelete, gfx.KeyDelete},
		{"page_up", keycodePageUp, gfx.KeyPageUp},
		{"page_down", keycodePageDown, gfx.KeyPageDown},
		{"insert", keycodeInsert, gfx.KeyInsert},
		{"f1", keycodeF1, gfx.KeyF1},
		{"f2", keycodeF2, gfx.KeyF2},
		{"f3", keycodeF3, gfx.KeyF3},
		{"f4", keycodeF4, gfx.KeyF4},
		{"f5", keycodeF5, gfx.KeyF5},
		{"f6", keycodeF6, gfx.KeyF6},
		{"f7", keycodeF7, gfx.KeyF7},
		{"f8", keycodeF8, gfx.KeyF8},
		{"f9", keycodeF9, gfx.KeyF9},
		{"f10", keycodeF10, gfx.KeyF10},
		{"f11", keycodeF11, gfx.KeyF11},
		{"f12", keycodeF12, gfx.KeyF12},
		{"shift_left", keycodeShiftLeft, gfx.KeyShiftLeft},
		{"shift_right", keycodeShiftRight, gfx.KeyShiftRight},
		{"control_left", keycodeControlLeft, gfx.KeyControlLeft},
		{"control_right", keycodeControlRight, gfx.KeyControlRight},
		{"alt_left", keycodeAltLeft, gfx.KeyAltLeft},
		{"alt_right", keycodeAltRight, gfx.KeyAltRight},
		{"meta_left", keycodeMetaLeft, gfx.KeyMetaLeft},
		{"meta_right", keycodeMetaRight, gfx.KeyMetaRight},
		{"caps_lock", keycodeCapsLock, gfx.KeyCapsLock},
	}
	for _, c := range cases {
		if c.got != uint32(c.want) {
			t.Errorf("VIVA_KEYCODE %s = %d, want gfx.Key %d", c.name, c.got, uint32(c.want))
		}
	}
}
