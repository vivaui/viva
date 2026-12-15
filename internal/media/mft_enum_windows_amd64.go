//go:build windows && amd64

package media

import (
	"syscall"
	"unsafe"
)

// mftEnumEx calls MFTEnumEx. The category GUID is passed by reference, as the
// x64 ABI passes a 16-byte struct.
func mftEnumEx(category syscall.GUID, flags uint32, in, out *mftRegisterTypeInfo, activates **uintptr, count *uint32) uintptr {
	hr, _, _ := mfAPI.mftEnumEx.Call(uintptr(unsafe.Pointer(&category)), uintptr(flags),
		uintptr(unsafe.Pointer(in)), uintptr(unsafe.Pointer(out)),
		uintptr(unsafe.Pointer(activates)), uintptr(unsafe.Pointer(count)))
	return hr
}
