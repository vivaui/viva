package windows

import (
	"encoding/binary"
	"fmt"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/vivaui/viva/internal/platform"
)

// SetClipboardHTML writes html as the clipboard's registered "HTML Format"
// (CF_HTML) beside alt as CF_UNICODETEXT: a rich reader takes the CF_HTML, a
// plain one the text, both from one copy. The CF_HTML header carries byte
// offsets into its own block, which the format pins to ten digits, so its
// length is the same whatever they say and one pass fixes every offset.
func SetClipboardHTML(html, alt string) error {
	if len(html) > maxClipboardBytes {
		return fmt.Errorf("windows: clipboard html exceeds 64 MiB")
	}
	encoded, err := syscall.UTF16FromString(alt)
	if err != nil {
		return fmt.Errorf("windows: encode clipboard text: %w", err)
	}
	// The block API takes bytes; the UTF-16 the clipboard wants is the same
	// units little-endian, the encoding the file list's names already use.
	text := make([]byte, len(encoded)*2)
	for index, unit := range encoded {
		binary.LittleEndian.PutUint16(text[index*2:], unit)
	}
	block := cfHTML(html)
	lockClipboardThread()
	defer unlockClipboardThread()
	owner := activeOwnerWindow()
	if opened, _, callErr := openClipboard.Call(owner); opened == 0 {
		return windowsCallError("open clipboard", callErr)
	}
	defer closeClipboard.Call()
	if emptied, _, callErr := emptyClipboard.Call(); emptied == 0 {
		return windowsCallError("empty clipboard", callErr)
	}
	if err := setClipboardBlock(clipboardUnicodeText, text); err != nil {
		return err
	}
	return registeredSetClipboardHTML(block)
}

// ClipboardHTML reads the fragment of the clipboard's "HTML Format", "" when it
// holds none.
func ClipboardHTML() (string, error) {
	format := registeredHTMLFormat()
	if format == 0 {
		return "", fmt.Errorf("windows: register clipboard format failed")
	}
	lockClipboardThread()
	defer unlockClipboardThread()
	if available, _, _ := clipboardFormatAvailable.Call(format); available == 0 {
		return "", nil
	}
	// Another program may hold the clipboard for a moment while it writes.
	var opened uintptr
	var callErr error
	for attempt := 0; attempt < 5; attempt++ {
		if opened, _, callErr = openClipboard.Call(0); opened != 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if opened == 0 {
		return "", windowsCallError("open clipboard", callErr)
	}
	defer closeClipboard.Call()
	handle, _, callErr := clipboardData.Call(format)
	if handle == 0 {
		return "", windowsCallError("read clipboard html", callErr)
	}
	size, _, _ := globalSize.Call(handle)
	if size == 0 || size > maxClipboardBytes {
		return "", fmt.Errorf("windows: invalid clipboard html size %d", size)
	}
	memory, _, callErr := globalLock.Call(handle)
	if memory == 0 {
		return "", windowsCallError("lock clipboard html", callErr)
	}
	defer globalUnlock.Call(handle)
	return platform.CFHTMLFragment(unsafe.Slice((*byte)(pointer(memory)), int(size))), nil
}

// registeredSetClipboardHTML puts the CF_HTML block of a rich copy on the open
// clipboard, the registered "HTML Format" every CF_HTML reader looks for.
func registeredSetClipboardHTML(block []byte) error {
	format := registeredHTMLFormat()
	if format == 0 {
		return fmt.Errorf("windows: register clipboard format failed")
	}
	return setClipboardBlock(format, block)
}

var htmlFormatOnce sync.Once
var htmlFormat uintptr

// registeredHTMLFormat is the clipboard format named "HTML Format"; 0 when it
// cannot be registered.
func registeredHTMLFormat() uintptr {
	htmlFormatOnce.Do(func() {
		name, _ := syscall.UTF16PtrFromString("HTML Format")
		htmlFormat, _, _ = registerClipboardFormat.Call(uintptr(unsafe.Pointer(name)))
	})
	return htmlFormat
}

// cfHTML builds the CF_HTML block around html: a header of byte offsets and
// the document they point into, exactly the shape the format's published
// description builds (the fragment wrapped in body comments, offsets counted
// from the start of the block, in UTF-8).
func cfHTML(html string) []byte {
	const (
		front = "<html><body>\r\n<!--StartFragment-->"
		back  = "<!--EndFragment-->\r\n</body>\r\n</html>"
		// The header is fixed once its values are ten digits wide; the
		// numbers only name byte offsets, never change the width.
		lands = "Version:0.9\r\n" +
			"StartHTML:%010d\r\n" +
			"EndHTML:%010d\r\n" +
			"StartFragment:%010d\r\n" +
			"EndFragment:%010d\r\n"
	)
	startHTML := len(fmt.Sprintf(lands, 0, 0, 0, 0))
	startFragment := startHTML + len(front)
	endFragment := startFragment + len(html)
	endHTML := endFragment + len(back)
	block := []byte(fmt.Sprintf(lands, startHTML, endHTML, startFragment, endFragment))
	block = append(block, front...)
	block = append(block, html...)
	block = append(block, back...)
	return block
}
