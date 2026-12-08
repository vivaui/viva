//go:build darwin || windows || linux || viva_host

package app

import "github.com/vivaui/viva/internal/frametrace"

func (painter *painter) fullscreenHandler(callback func(bool)) func(bool) {
	return func(fullscreen bool) {
		if painter.trace != nil {
			detail := "leave"
			if fullscreen {
				detail = "enter"
			}
			painter.trace.Event(frametrace.Resize, detail)
			// The platform repaints a change of full screen itself.
			painter.trace.Note(frametrace.Resize)
		}
		painter.fullscreen = fullscreen
		if callback != nil {
			callback(fullscreen)
		}
	}
}
