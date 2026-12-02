//go:build linux && !android

package linux

import "fmt"

// RequestAttention marks the window as demanding attention in _NET_WM_STATE.
// The window manager draws the taskbar highlight and clears it when the user
// gives the window the keyboard.
func (window *nativeWindow) RequestAttention() error {
	if window == nil || window.closed.Load() {
		return fmt.Errorf("linux: window is closed")
	}
	win := window.state.win
	win.mu.Lock()
	defer win.mu.Unlock()
	if win.connection == 0 || win.frame.stateAtom == 0 || win.frame.demandsAttention == 0 {
		return fmt.Errorf("linux: window attention is unavailable")
	}
	win.attentionRequested.Store(true)
	win.sendToRoot(win.frame.stateAtom, [5]uint32{netWMStateAdd, win.frame.demandsAttention, 0, sourceApp})
	return nil
}
