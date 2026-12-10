//go:build darwin && !ios

package darwin

/*
#include <stdlib.h>
#include "recent_documents_darwin.h"
*/
import "C"

import (
	"fmt"
	"unsafe"
)

func AddRecentDocument(path string) error {
	value := C.CString(path)
	defer C.free(unsafe.Pointer(value))
	if C.viva_add_recent_document(value) == 0 {
		return fmt.Errorf("darwin: recent document path is invalid")
	}
	return nil
}
