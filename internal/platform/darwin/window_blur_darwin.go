//go:build darwin && !ios

package darwin

/*
#cgo darwin,!ios LDFLAGS: -framework Cocoa -framework CoreGraphics
#include <stdlib.h>
#include "native.h"
*/
import "C"

import "github.com/vivaui/viva/internal/diag"

// applyWindowBlur hands the current radius to the window server when it
// changed. The window server's blur API is private and resolved at run time;
// without it the window stays usable and unblurred.
func (state *runState) applyWindowBlur() {
	if state == nil || state.windowBlur == nil || state.window == nil || state.blurUnavailable {
		return
	}
	radius := state.windowBlur()
	if radius < 0 || state.transparency.Enabled() && !state.transparency.Active() {
		radius = 0
	} else if radius > 100 {
		radius = 100
	}
	if state.blurSet && state.lastBlur == radius {
		return
	}
	switch C.viva_application_set_window_blur(state.window.token, C.int(radius)) {
	case 0:
		state.blurSet, state.lastBlur = true, radius
	case 1:
		state.blurUnavailable = true
		if diag.Enabled(diag.Warn) {
			diag.Report(diag.Warn, "window", "blur-unavailable",
				"the window server has no background blur API, so the window stays unblurred")
		}
	}
}

// windowBlurAvailable reports whether the window server's private blur symbols
// resolve on this system.
func windowBlurAvailable() bool { return C.viva_window_blur_available() != 0 }
