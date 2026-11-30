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
// Calling clear more than once is harmless: once a call has settled the outcome
// (the clipboard was emptied, or was found changed) later calls report
// (false, nil). A call that fails with an error settles nothing, so clear may be
// called again to retry and the secret is not stranded by a transient failure
// such as a busy clipboard.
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

// onceClear makes clearFn idempotent once it reaches a terminal result: it
// emptied the clipboard, or it found the clipboard already changed. An error is
// not terminal, so the next call runs clearFn again. Calls are serialized.
func onceClear(clearFn func() (bool, error)) func() (bool, error) {
	var (
		mu   sync.Mutex
		done bool
	)
	return func() (bool, error) {
		mu.Lock()
		defer mu.Unlock()
		if done || clearFn == nil {
			return false, nil
		}
		cleared, err := clearFn()
		if err == nil || cleared {
			done = true
		}
		return cleared, err
	}
}
