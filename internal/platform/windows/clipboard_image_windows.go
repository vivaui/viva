package windows

import (
	"time"

	"github.com/vivaui/viva/internal/platform"
)

const (
	// clipboardOpenAttempts is how often a write tries to open the clipboard
	// before giving up: another program holds it only for the moment it takes to
	// put its own data there.
	clipboardOpenAttempts = 5
	// clipboardOpenWait is the pause between those attempts.
	clipboardOpenWait = 10 * time.Millisecond
)

// SetClipboardImage makes png the picture the clipboard holds, as copying an
// image in a browser or Paint does: the registered "PNG" format as it is, and
// CF_DIB converted, so a reader takes the exact copy if it knows PNG and the
// bitmap if it does not. Windows serves the other bitmap formats a reader asks
// for from that CF_DIB block. Everything else the clipboard held is gone, as
// after any copy.
//
// png must be a PNG within platform.MaxClipboardImageBytes and must carry a
// picture a bitmap can hold; platform.CheckClipboardPNG decides the first and
// platform.PNGToDIB the second, and a PNG that fails either leaves the clipboard
// untouched. The bitmap flavour is composited on white, the background a CF_DIB
// reader draws where the picture is transparent; the "PNG" flavour keeps the
// original bytes and their transparency.
func SetClipboardImage(png []byte) error {
	_, err := SetClipboardImageWithSequence(png)
	return err
}

// SetClipboardImageWithSequence writes png to the clipboard and returns the
// sequence identifying that write, or zero if it cannot be determined.
func SetClipboardImageWithSequence(png []byte) (uint32, error) {
	sequence, _, err := SetClipboardImageIfSequence(png, 0)
	return sequence, err
}

// SetClipboardImageIfSequence writes png to the clipboard only when expected
// is zero or matches GetClipboardSequenceNumber inside OpenClipboard.
func SetClipboardImageIfSequence(png []byte, expected uint32) (uint32, bool, error) {
	if err := platform.CheckClipboardPNG(png); err != nil {
		return 0, false, err
	}
	dib, err := platform.PNGToDIB(png)
	if err != nil {
		return 0, false, err
	}
	lockClipboardThread()
	defer unlockClipboardThread()
	owner := activeOwnerWindow()
	if err := openClipboardForWrite(owner); err != nil {
		return 0, false, err
	}
	closed := false
	defer func() {
		if !closed {
			closeClipboard.Call()
		}
	}()
	if expected != 0 && clipboardSequence() != expected {
		return 0, false, nil
	}
	if emptied, _, callErr := emptyClipboard.Call(); emptied == 0 {
		return 0, false, windowsCallError("empty clipboard", callErr)
	}
	if err := setClipboardBlock(clipboardDIB, dib); err != nil {
		return 0, false, err
	}
	// A clipboard that already holds the bitmap is still a picture without the
	// encoded copy, so a failed registration is not a failed copy; it costs only
	// the transparency the bitmap cannot carry.
	if format := registeredPNGFormat(); format != 0 {
		_ = setClipboardBlock(format, png)
	}
	closed = true
	return closeClipboardAndSequence(owner), true, nil
}

// openClipboardForWrite opens the clipboard with owner as the window it is held
// for, waiting out the moment another program holds it while it writes.
func openClipboardForWrite(owner uintptr) error {
	var opened uintptr
	var callErr error
	for attempt := 0; attempt < clipboardOpenAttempts; attempt++ {
		if opened, _, callErr = openClipboard.Call(owner); opened != 0 {
			return nil
		}
		time.Sleep(clipboardOpenWait)
	}
	return windowsCallError("open clipboard", callErr)
}
