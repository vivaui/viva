//go:build !android

package linux

import (
	"unsafe"

	"github.com/vivaui/viva/internal/platform/windowframe"
)

// applyWindowBlur asks the compositor to blur what lies behind the window.
// KWin reads the region from _KDE_NET_WM_BLUR_BEHIND_REGION; compositors
// without that hint show the window unblurred, so the property is the whole
// request rather than a measurement of the visible effect. The region is the
// content inside the drawn frame's margin, which leaves the shadow and rounded
// corners to the desktop.
func (win *window) applyWindowBlur() {
	if win.windowBlur == nil {
		return
	}
	if win.windowBlur() <= 0 {
		if !win.blurApplied {
			return
		}
		if win.blurAtom != 0 {
			win.api.deleteProperty(win.connection, win.id, win.blurAtom)
			win.api.flush(win.connection)
		}
		win.blurApplied = false
		return
	}
	if win.blurApplied && win.blurWidth == win.width && win.blurHeight == win.height {
		return
	}
	if win.blurAtom == 0 {
		atom, err := win.api.atom(win.connection, "_KDE_NET_WM_BLUR_BEHIND_REGION")
		if err != nil {
			return
		}
		win.blurAtom = atom
	}
	region := [4]uint32{
		win.margin,
		win.margin,
		windowframe.ContentSize(win.width, win.margin),
		windowframe.ContentSize(win.height, win.margin),
	}
	win.api.changeProperty(win.connection, xcbPropertyReplace, win.id, win.blurAtom,
		xcbAtomCardinal, 32, uint32(len(region)), unsafe.Pointer(&region[0]))
	win.api.flush(win.connection)
	win.blurApplied, win.blurWidth, win.blurHeight = true, win.width, win.height
}
