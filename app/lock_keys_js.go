//go:build js && wasm

package app

import (
	"github.com/vivaui/viva/gfx"
	webplatform "github.com/vivaui/viva/internal/platform/web"
)

func nativeLockKeys() gfx.LockKeys { return webplatform.LockKeys() }
