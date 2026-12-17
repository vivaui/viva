//go:build windows && !capi_cgo

package capi

import "unsafe"

// pureDispatch is the C entry purego calls: VivaCall(ctx, op, args, out).
// purego.NewCallback on Windows delegates to syscall.NewCallback, which only
// accepts a function whose single result is pointer-sized. The VivaStatus
// int32 is returned in the low 32 bits of that uintptr, which is what a C
// caller reading an int32 result sees.
func pureDispatch(ctx uintptr, op uint32, args, out unsafe.Pointer) uintptr {
	return uintptr(dispatchThread(uint64(ctx), op, args, out, 0))
}
