//go:build !windows && !darwin && !linux && !(js && wasm)

package app

func ClipboardSequence() uint32 { return 0 }
