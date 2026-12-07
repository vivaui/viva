//go:build viva_host || (!windows && !(darwin && !ios) && !(linux && !android) && !(js && wasm))

package app

import "github.com/vivaui/viva/gfx"

func defaultNativeLockKeys() gfx.LockKeys { return gfx.LockKeys{} }
