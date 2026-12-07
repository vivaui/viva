//go:build !viva_host && darwin && !ios

package app

import (
	"github.com/vivaui/viva/gfx"
	darwinplatform "github.com/vivaui/viva/internal/platform/darwin"
)

func defaultNativeLockKeys() gfx.LockKeys { return darwinplatform.LockKeys() }
