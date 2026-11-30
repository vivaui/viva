//go:build !android

package linux

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// SetSensitiveClipboardText claims CLIPBOARD with value alongside the
// x-kde-passwordManagerHint ("secret") target so clipboard managers do not
// record it, suppresses CLIPBOARD_MANAGER hand-off on window close, and returns
// clear, which releases CLIPBOARD only if this window still owns that exact
// write generation.
func SetSensitiveClipboardText(value string) (func() (bool, error), error) {
	if value == "" {
		return nil, fmt.Errorf("linux: sensitive clipboard text is empty")
	}
	if len(value) > maxClipboardBytes {
		return nil, fmt.Errorf("linux: clipboard text exceeds 64 MiB")
	}
	if strings.IndexByte(value, 0) >= 0 {
		return nil, fmt.Errorf("linux: clipboard text contains NUL")
	}
	if !utf8.ValidString(value) {
		return nil, fmt.Errorf("linux: clipboard text is not valid UTF-8")
	}
	if hooks := shellHooks.Load(); hooks != nil {
		if hooks.setSensitiveClipboardText == nil {
			return nil, ErrUnsupported
		}
		return hooks.setSensitiveClipboardText(value)
	}
	win := activeWindow.Load()
	if win == nil {
		return nil, fmt.Errorf("linux: clipboard ownership requires a running window")
	}
	win.mu.Lock()
	defer win.mu.Unlock()
	if activeWindow.Load() != win || win.connection == 0 {
		return nil, fmt.Errorf("linux: clipboard ownership requires a running window")
	}
	if err := win.claimClipboardLocked(); err != nil {
		return nil, err
	}
	win.clipboard = value
	win.clipboardSecret = true
	win.clipboardHTML = ""
	win.clipboardFiles = nil
	win.clipboardImage = nil
	win.ownsClipboard = true
	generation := win.clipboardGeneration

	return func() (bool, error) {
		win.mu.Lock()
		defer win.mu.Unlock()
		if win.connection == 0 || win.clipboardGeneration != generation || !win.clipboardOwnedLocked() {
			return false, nil
		}
		win.api.setSelectionOwner(win.connection, xcbAtomNone, win.clipboardAtom, 0)
		win.clipboard, win.clipboardHTML, win.clipboardFiles, win.clipboardImage = "", "", nil, nil
		win.clipboardSecret = false
		win.ownsClipboard = false
		win.clipboardGeneration++
		if win.api.flush(win.connection) <= 0 || win.api.connectionHasError(win.connection) != 0 {
			return false, fmt.Errorf("linux: release clipboard: XCB connection failed")
		}
		return true, nil
	}, nil
}
