//go:build !android

package linux

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// SupportsSensitiveClipboard reports whether SetSensitiveClipboardText can mark
// its copy under the running shell. The XCB backend always can; a shell that
// owns the clipboard (GTK) can only if it provides the write.
func SupportsSensitiveClipboard() bool {
	hooks := shellHooks.Load()
	return hooks == nil || hooks.setSensitiveClipboardText != nil
}

// SetSensitiveClipboardText claims CLIPBOARD with value alongside the
// x-kde-passwordManagerHint ("secret") target so clipboard managers do not
// record it, suppresses CLIPBOARD_MANAGER hand-off on window close, and returns
// clear, which releases CLIPBOARD only if this window still owns that exact
// write generation.
//
// The text is held as a Go string in the window's clipboard state and in the
// caller's own copy, neither of which can be wiped; clear drops the reference
// and leaves reclamation to the garbage collector. Erasing it would mean a
// []byte clipboard model threaded through every clipboard write and the
// selection-serving path, which would still not reach the caller's string.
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
