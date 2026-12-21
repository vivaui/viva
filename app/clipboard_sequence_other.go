//go:build !windows && (!darwin || ios) && (!linux || android) && !(js && wasm)

package app

func ClipboardSequence() uint32 { return 0 }
