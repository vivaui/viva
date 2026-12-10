package windows

import "fmt"

func (window *nativeWindow) Minimize() error {
	if window == nil || window.closed.Load() {
		return fmt.Errorf("windows: window is closed")
	}
	return requestMinimize(window.state.window)
}

func requestMinimize(window uintptr) error {
	if ok, _, err := postMessage.Call(window, wmSysCommand, scMinimize, 0); ok == 0 {
		return windowsCallError("minimize window", err)
	}
	return nil
}
