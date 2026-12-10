//go:build !android

package linux

import "fmt"

func (window *nativeWindow) Minimize() error {
	if window == nil || window.closed.Load() {
		return fmt.Errorf("linux: window is closed")
	}
	win := window.state.win
	win.postClientMessage(win.commandAtom, commandMinimize)
	return nil
}
