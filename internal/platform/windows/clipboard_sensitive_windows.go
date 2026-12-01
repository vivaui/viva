//go:build windows

package windows

import (
	"fmt"
	"sync"
	"syscall"
	"unsafe"
)

var (
	sensitiveClipboardFormatsOnce sync.Once
	excludeMonitorFormat          uintptr
	canIncludeHistoryFormat       uintptr
	canUploadCloudFormat          uintptr
)

// sensitiveClipboardFormats registers the three Win32 formats that keep secret
// clipboard data out of clipboard monitors, local Win+V history and cloud sync.
func sensitiveClipboardFormats() (excludeMonitor, history, cloud uintptr) {
	sensitiveClipboardFormatsOnce.Do(func() {
		register := func(name string) uintptr {
			utf16, err := syscall.UTF16PtrFromString(name)
			if err != nil {
				return 0
			}
			id, _, _ := registerClipboardFormat.Call(uintptr(unsafe.Pointer(utf16)))
			return id
		}
		excludeMonitorFormat = register("ExcludeClipboardContentFromMonitorProcessing")
		canIncludeHistoryFormat = register("CanIncludeInClipboardHistory")
		canUploadCloudFormat = register("CanUploadToCloudClipboard")
	})
	return excludeMonitorFormat, canIncludeHistoryFormat, canUploadCloudFormat
}

// SetSensitiveClipboardText writes value as CF_UNICODETEXT alongside Windows'
// monitor, history and cloud-clipboard exclusion formats in one transaction,
// and returns clear, which empties the clipboard only if its sequence number has
// not moved since the transaction.
func SetSensitiveClipboardText(value string) (func() (bool, error), error) {
	encoded, err := syscall.UTF16FromString(value)
	if err != nil {
		return nil, fmt.Errorf("windows: encode clipboard text: %w", err)
	}
	defer clear(encoded)

	textBytes := make([]byte, len(encoded)*2)
	for index, unit := range encoded {
		textBytes[index*2] = byte(unit)
		textBytes[index*2+1] = byte(unit >> 8)
	}
	defer clear(textBytes)

	excludeMonitor, history, cloud := sensitiveClipboardFormats()
	if excludeMonitor == 0 || history == 0 || cloud == 0 {
		return nil, fmt.Errorf("windows: register sensitive clipboard formats failed")
	}

	lockClipboardThread()
	defer unlockClipboardThread()

	owner := activeOwnerWindow()
	if err := openClipboardForWrite(owner); err != nil {
		return nil, err
	}
	closed := false
	defer func() {
		if !closed {
			closeClipboard.Call()
		}
	}()
	if emptied, _, callErr := emptyClipboard.Call(); emptied == 0 {
		return nil, windowsCallError("empty clipboard", callErr)
	}
	if err := setClipboardBlock(clipboardUnicodeText, textBytes); err != nil {
		return nil, err
	}
	var zeroDWORD [4]byte
	for _, format := range [...]uintptr{excludeMonitor, history, cloud} {
		if err := setClipboardBlock(format, zeroDWORD[:]); err != nil {
			// Never leave unmarked plaintext on the clipboard if a concealment
			// format could not be placed alongside it.
			emptyClipboard.Call()
			return nil, err
		}
	}
	// While this thread holds the clipboard open no other process can change it,
	// so the sequence number read here identifies exactly the content just
	// written. Reading it only after CloseClipboard would leave a window in which
	// another application's copy could be mistaken for ours.
	openSequence := clipboardSequence()
	closeClipboard.Call()
	closed = true
	// Microsoft documents GetClipboardSequenceNumber as advancing when the
	// clipboard contents change or are emptied and does not say whether
	// CloseClipboard (which finalizes synthesized text formats) also moves it.
	// Remember the post-close value too and accept either in clear, so a
	// number that moves on close cannot strand the secret. When close leaves it
	// unchanged, which is the expected case, the two are equal and the window
	// does not exist. This is not exercised on a real Windows host by the
	// headless tests; VIVA_WINDOWS_CLIPBOARD=1 covers it there.
	closedSequence := clipboardSequence()

	return func() (bool, error) {
		cleared, err := clearClipboardAtSequence(openSequence)
		if cleared || err != nil || closedSequence == openSequence {
			return cleared, err
		}
		return clearClipboardAtSequence(closedSequence)
	}, nil
}

func clearClipboardAtSequence(sequence uint32) (bool, error) {
	if sequence == 0 || clipboardSequence() != sequence {
		return false, nil
	}
	lockClipboardThread()
	defer unlockClipboardThread()
	if clipboardSequence() != sequence {
		return false, nil
	}
	owner := activeOwnerWindow()
	if err := openClipboardForWrite(owner); err != nil {
		return false, err
	}
	defer closeClipboard.Call()
	// Re-check inside OpenClipboard so a write that landed just before open is
	// never wiped.
	if clipboardSequence() != sequence {
		return false, nil
	}
	if emptied, _, callErr := emptyClipboard.Call(); emptied == 0 {
		return false, windowsCallError("empty clipboard", callErr)
	}
	return true, nil
}
