package app

import (
	"errors"
	"fmt"
	"strings"
	"sync"
)

// SetSensitiveClipboardText puts secret text on the system clipboard marked so
// clipboard history, cloud clipboard sync and clipboard managers do not record
// it, and returns clear, which empties the clipboard if and only if nothing has
// changed it since this write.
//
// Each desktop marks the copy with the conventions its clipboard managers and
// operating system honour:
//   - macOS prepares NSPasteboard with NSPasteboardContentsCurrentHostOnly (kept
//     off Universal Clipboard) and adds org.nspasteboard.ConcealedType and
//     org.nspasteboard.TransientType beside NSPasteboardTypeString; clear checks
//     NSPasteboard.changeCount.
//   - Windows writes ExcludeClipboardContentFromMonitorProcessing,
//     CanIncludeInClipboardHistory (DWORD 0) and CanUploadToCloudClipboard
//     (DWORD 0) in the same clipboard transaction as CF_UNICODETEXT; clear
//     checks GetClipboardSequenceNumber while holding the open clipboard.
//   - Linux advertises x-kde-passwordManagerHint ("secret") beside UTF8_STRING,
//     skips CLIPBOARD_MANAGER hand-off when the owning window closes, and checks
//     selection ownership and write generation in clear (or GTK's clipboard
//     clear callback under the GTK shell).
//
// Neither SetSensitiveClipboardText nor clear reads clipboard plaintext back.
// Calling clear more than once is harmless: at most the first call can empty the
// clipboard, and later calls report (false, nil).
//
// Empty strings and strings containing NUL are rejected before touching the
// clipboard. Targets that cannot attach concealment metadata or verify clipboard
// identity without reading the text back (including browsers) return an error
// wrapping ErrUnsupported.
func SetSensitiveClipboardText(value string) (clear func() (cleared bool, err error), err error) {
	if value == "" {
		return nil, errors.New("app: sensitive clipboard text is empty")
	}
	if strings.IndexByte(value, 0) >= 0 {
		return nil, fmt.Errorf("app: clipboard text contains NUL")
	}
	if clearFn, err, handled := driverSetSensitiveClipboardText(value); handled {
		if err != nil {
			return nil, err
		}
		return onceClear(clearFn), nil
	}
	clearFn, err := nativeSetSensitiveClipboardText(value)
	if err != nil {
		return nil, err
	}
	return onceClear(clearFn), nil
}

func onceClear(clearFn func() (bool, error)) func() (bool, error) {
	var once sync.Once
	return func() (bool, error) {
		var (
			ran     bool
			cleared bool
			err     error
		)
		once.Do(func() {
			ran = true
			if clearFn != nil {
				cleared, err = clearFn()
			}
		})
		if !ran {
			return false, nil
		}
		return cleared, err
	}
}
