package darwin

/*
#include <stdlib.h>
#include "system_darwin.h"
*/
import "C"

import (
	"fmt"
	"path/filepath"
	"strings"
	"unsafe"

	"github.com/vivaui/viva/internal/platform"
)

// The conversion is exercised on private pasteboards, never the user's
// clipboard: NSPasteboard pasteboardWithName: makes one the tests own.

func privatePasteboardImage(name string) ([]byte, error) {
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))
	return pasteboardImagePNG(cName)
}

func privatePasteboardHasImage(name string) bool {
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))
	return C.viva_system_clipboard_has_image(cName) != 0
}

func putPrivatePasteboardImage(name string, png []byte, asTIFF bool) error {
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))
	tiff := C.int(0)
	if asTIFF {
		tiff = 1
	}
	if C.viva_system_pasteboard_put_image(cName, (*C.uint8_t)(unsafe.Pointer(&png[0])), C.size_t(len(png)), tiff) != 0 {
		return fmt.Errorf("darwin: put image on pasteboard %q failed", name)
	}
	return nil
}

// SetClipboardImage puts png on the general pasteboard, as copying a picture in
// Preview does: public.png as it is beside its public.tiff conversion, because
// an application that asks only for TIFF (Mail, TextEdit, Notes) pastes the
// picture from that one and an application that knows PNG keeps the original
// bytes. Everything the pasteboard held is gone, as after any copy. png must be
// a PNG within platform.MaxClipboardImageBytes and one AppKit reads into a
// picture; anything else is an error and the pasteboard is left as it was.
func SetClipboardImage(png []byte) error {
	_, err := SetClipboardImageWithSequence(png)
	return err
}

// SetClipboardImageWithSequence puts png on the general pasteboard and returns
// the sequence from taking ownership of the pasteboard for that write.
func SetClipboardImageWithSequence(png []byte) (uint32, error) {
	sequence, _, err := SetClipboardImageIfSequence(png, 0)
	return sequence, err
}

// SetClipboardImageIfSequence puts png on the general pasteboard only when
// expected is zero or matches the pasteboard sequence inside the same
// main-thread block.
func SetClipboardImageIfSequence(png []byte, expected uint32) (uint32, bool, error) {
	if err := platform.CheckClipboardPNG(png); err != nil {
		return 0, false, err
	}
	var sequence C.uint32_t
	switch C.viva_system_pasteboard_put_image_flavours(nil, (*C.uint8_t)(unsafe.Pointer(&png[0])), C.size_t(len(png)), C.uint32_t(expected), &sequence) {
	case 0:
		return uint32(sequence), true, nil
	case 1:
		return 0, false, nil
	default:
		return 0, false, fmt.Errorf("darwin: put image on the clipboard failed")
	}
}

func privatePasteboardFiles(name string) ([]string, error) {
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))
	return pasteboardFiles(cName)
}

func putPrivatePasteboardFiles(name string, paths []string) error {
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))
	return putPasteboardFiles(cName, paths)
}

// SetClipboardFiles puts paths on the general pasteboard, as Finder does after
// the user copies a selection.
func SetClipboardFiles(paths []string) error {
	return putPasteboardFiles(nil, paths)
}

func putPasteboardFiles(name *C.char, paths []string) error {
	names := make([]string, len(paths))
	for index, path := range paths {
		names[index] = filepath.Base(path)
	}
	cNames := C.CString(strings.Join(names, "\n"))
	defer C.free(unsafe.Pointer(cNames))
	native := make([]*C.char, len(paths))
	for index, path := range paths {
		native[index] = C.CString(path)
	}
	defer func() {
		for _, value := range native {
			C.free(unsafe.Pointer(value))
		}
	}()
	if C.viva_system_pasteboard_put_files(name, (**C.char)(unsafe.Pointer(&native[0])), C.size_t(len(native)), cNames) != 0 {
		if name == nil {
			return fmt.Errorf("darwin: put files on the clipboard failed")
		}
		return fmt.Errorf("darwin: put files on pasteboard %q failed", C.GoString(name))
	}
	return nil
}
