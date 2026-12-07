//go:build !windows && !darwin && !linux && !(js && wasm)

package app

import "github.com/vivaui/viva/gfx"

func nativeLockKeys() gfx.LockKeys { return gfx.LockKeys{} }
