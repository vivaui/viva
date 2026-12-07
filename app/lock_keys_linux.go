//go:build !viva_host && linux && !android

package app

import (
	"github.com/vivaui/viva/gfx"
	linuxplatform "github.com/vivaui/viva/internal/platform/linux"
)

func defaultNativeLockKeys() gfx.LockKeys { return linuxplatform.LockKeys() }
