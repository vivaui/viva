//go:build !viva_host && windows

package app

import (
	"github.com/vivaui/viva/gfx"
	windowsplatform "github.com/vivaui/viva/internal/platform/windows"
)

func defaultNativeLockKeys() gfx.LockKeys { return windowsplatform.LockKeys() }
