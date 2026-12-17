//go:build darwin && cgo

package darwin

/*
#include "native.h"
*/
import "C"

import (
	"fmt"

	"github.com/vivaui/viva/internal/platform"
)

func (window *nativeWindow) BeginMove() error {
	return window.beginWindowMove(platform.EdgeNone)
}

func (window *nativeWindow) BeginResize(edge platform.WindowEdge) error {
	if edge < platform.EdgeTopLeft || edge > platform.EdgeLeft {
		return fmt.Errorf("darwin: invalid window edge %d", edge)
	}
	return window.beginWindowMove(edge)
}

func (window *nativeWindow) beginWindowMove(edge platform.WindowEdge) error {
	if window == nil || window.closed.Load() {
		return fmt.Errorf("darwin: window is closed")
	}
	C.viva_application_begin_move(window.token, C.int(edge))
	return nil
}
