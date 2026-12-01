//go:build darwin && !ios

package darwin

/*
#include <stdlib.h>
#include "system_darwin.h"
*/
import "C"

import "unsafe"

// SetSensitiveClipboardText writes value to the general pasteboard restricted to
// the current host and marked with org.nspasteboard.ConcealedType and
// org.nspasteboard.TransientType, returning a clear function that empties the
// pasteboard only if its changeCount still matches this write.
func SetSensitiveClipboardText(value string) (func() (bool, error), error) {
	return putPasteboardSensitiveText(nil, value)
}

func putPasteboardSensitiveText(name *C.char, value string) (func() (bool, error), error) {
	nativeValue, err := systemCString("clipboard text", value)
	if err != nil {
		return nil, err
	}
	defer C.free(unsafe.Pointer(nativeValue))
	var count C.long
	var nativeError *C.char
	if C.viva_system_pasteboard_put_sensitive_text(name, nativeValue, &count, &nativeError) != 0 {
		return nil, systemError("set sensitive clipboard", nativeError)
	}
	var boardName string
	hasName := name != nil
	if hasName {
		boardName = C.GoString(name)
	}
	return func() (bool, error) {
		var cName *C.char
		if hasName {
			cName = C.CString(boardName)
			defer C.free(unsafe.Pointer(cName))
		}
		var cleared C.int
		var clearErr *C.char
		if C.viva_system_pasteboard_clear_if_count(cName, count, &cleared, &clearErr) != 0 {
			return false, systemError("clear sensitive clipboard", clearErr)
		}
		return cleared != 0, nil
	}, nil
}

func putPrivatePasteboardSensitiveText(name, value string) (func() (bool, error), error) {
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))
	return putPasteboardSensitiveText(cName, value)
}

func privatePasteboardHasType(name, uti string) bool {
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))
	cUTI := C.CString(uti)
	defer C.free(unsafe.Pointer(cUTI))
	return C.viva_system_pasteboard_has_type(cName, cUTI) != 0
}
