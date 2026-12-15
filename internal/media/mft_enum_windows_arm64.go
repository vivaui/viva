//go:build windows && arm64

package media

import (
	"syscall"
	"unsafe"
)

// mftEnumEx calls MFTEnumEx. On ARM64 a 16-byte GUID travels by value in two
// argument registers.
func mftEnumEx(category syscall.GUID, flags uint32, in, out *mftRegisterTypeInfo, activates **uintptr, count *uint32) uintptr {
	words := *(*[2]uintptr)(unsafe.Pointer(&category))
	hr, _, _ := mfAPI.mftEnumEx.Call(words[0], words[1], uintptr(flags),
		uintptr(unsafe.Pointer(in)), uintptr(unsafe.Pointer(out)),
		uintptr(unsafe.Pointer(activates)), uintptr(unsafe.Pointer(count)))
	return hr
}
