//go:build darwin && !ios

package darwin

/*
#include <stdlib.h>
#include "recent_documents_darwin.h"
*/
import "C"

import (
	"fmt"
	"strings"
	"unicode/utf8"
	"unsafe"
)

func AddRecentDocument(path string) error {
	if !utf8.ValidString(path) || strings.IndexByte(path, 0) >= 0 {
		return fmt.Errorf("darwin: recent document path must be valid UTF-8 without NUL bytes")
	}
	if CheckApplicationThread() == nil {
		return addRecentDocumentOnMain(path)
	}
	return postRecentDocument(path, PostIfRunning, addRecentDocumentOnMain)
}

func postRecentDocument(path string, post func(func()) bool, add func(string) error) error {
	result := make(chan error, 1)
	if !post(func() { result <- add(path) }) {
		return fmt.Errorf("darwin: cannot add recent document from another thread while the application event loop is stopped")
	}
	return <-result
}

func addRecentDocumentOnMain(path string) error {
	value := C.CString(path)
	defer C.free(unsafe.Pointer(value))
	if C.viva_add_recent_document(value) == 0 {
		return fmt.Errorf("darwin: recent document path is invalid")
	}
	return nil
}
