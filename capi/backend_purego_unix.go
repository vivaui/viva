//go:build (darwin || linux) && !capi_cgo

package capi

import "unsafe"

// pureDispatch is the C entry purego calls: VivaCall(ctx, op, args, out).
// On Unix purego.NewCallback accepts a C int32 result directly.
func pureDispatch(ctx uintptr, op uint32, args, out unsafe.Pointer) int32 {
	return dispatchThread(uint64(ctx), op, args, out, 0)
}
