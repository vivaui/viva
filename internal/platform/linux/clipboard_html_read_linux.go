package linux

import (
	"encoding/binary"

	"github.com/vivaui/viva/internal/platform"
)

// ClipboardHTML reads the text/html target of the CLIPBOARD selection, "" when
// its owner offers none. An owner that did not list the target is not asked for
// it: some answer any request with their plain text.
func ClipboardHTML() (string, error) {
	if hooks := shellHooks.Load(); hooks != nil {
		if hooks.clipboardHTML == nil {
			return "", ErrUnsupported
		}
		return hooks.clipboardHTML()
	}
	if html, owned := ownedClipboardHTML(); owned {
		return html, nil
	}
	api, connection, requestor, clipboard, owner, err := openClipboardRequest()
	if err != nil {
		return "", err
	}
	defer closeClipboardRequest()
	if owner == xcbAtomNone {
		return "", nil
	}
	return readSelectionHTML(api, connection, requestor, clipboard)
}

func readSelectionHTML(api *xcbAPI, connection uintptr, requestor, selection uint32) (string, error) {
	var atoms [4]uint32
	for index, name := range [...]string{"TARGETS", "VIVA_CLIPBOARD_TARGETS", "text/html", "VIVA_CLIPBOARD_HTML"} {
		atom, err := api.atom(connection, name)
		if err != nil {
			return "", err
		}
		atoms[index] = atom
	}
	targets, targetsProperty, html, property := atoms[0], atoms[1], atoms[2], atoms[3]
	data, kind, accepted, err := readSelectionBytes(api, connection, requestor, selection, targets, targetsProperty, 1<<16)
	if err != nil || !accepted || kind != xcbAtomAtom || len(data)%4 != 0 {
		return "", err
	}
	offered := false
	for offset := 0; offset+4 <= len(data); offset += 4 {
		offered = offered || binary.NativeEndian.Uint32(data[offset:]) == html
	}
	if !offered {
		return "", nil
	}
	data, _, accepted, err = readSelectionBytes(api, connection, requestor, selection, html, property, maxClipboardBytes)
	if err != nil || !accepted {
		return "", err
	}
	return platform.ClipboardHTMLText(data), nil
}

// ownedClipboardHTML is the rich flavour this window's clipboard holds, and
// whether this window owns the CLIPBOARD at all.
func ownedClipboardHTML() (string, bool) {
	win := activeWindow.Load()
	if win == nil {
		return "", false
	}
	win.mu.Lock()
	defer win.mu.Unlock()
	if activeWindow.Load() != win || !win.clipboardOwnedLocked() {
		return "", false
	}
	return win.clipboardHTML, true
}
