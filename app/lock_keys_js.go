//go:build !viva_host && js && wasm

package app

import (
	"github.com/vivaui/viva/gfx"
	webplatform "github.com/vivaui/viva/internal/platform/web"
)

func defaultNativeLockKeys() gfx.LockKeys { return webplatform.LockKeys() }
