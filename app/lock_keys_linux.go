//go:build linux && !android

package app

import (
	"github.com/vivaui/viva/gfx"
	linuxplatform "github.com/vivaui/viva/internal/platform/linux"
)

func nativeLockKeys() gfx.LockKeys { return linuxplatform.LockKeys() }
