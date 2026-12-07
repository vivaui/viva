//go:build windows

package app

import (
	"github.com/vivaui/viva/gfx"
	windowsplatform "github.com/vivaui/viva/internal/platform/windows"
)

func nativeLockKeys() gfx.LockKeys { return windowsplatform.LockKeys() }
