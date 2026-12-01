//go:build darwin && !ios

package darwin

/*
#include "attention_darwin.h"
*/
import "C"

import "fmt"

func (window *nativeWindow) RequestAttention() error {
	if window == nil || window.closed.Load() {
		return fmt.Errorf("darwin: window is closed")
	}
	C.viva_application_request_attention()
	return nil
}
