package windows

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"
)

// dataBlob is DATA_BLOB.
type dataBlob struct {
	Size uint32
	Data *byte
}

const cryptProtectUIForbidden = 0x1 // CRYPTPROTECT_UI_FORBIDDEN

var crypt32 = systemDLL("crypt32.dll")
var cryptProtectData = crypt32.NewProc("CryptProtectData")
var cryptUnprotectData = crypt32.NewProc("CryptUnprotectData")

// ProtectUserData seals data with DPAPI for the current user, without UI.
func ProtectUserData(data []byte) ([]byte, error) {
	return userDataCall(cryptProtectData, "protect", data)
}

// UnprotectUserData opens what ProtectUserData sealed for this user.
func UnprotectUserData(sealed []byte) ([]byte, error) {
	return userDataCall(cryptUnprotectData, "unprotect", sealed)
}

func userDataCall(proc *syscall.LazyProc, operation string, data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("windows: no data")
	}
	in := dataBlob{Size: uint32(len(data)), Data: &data[0]}
	var out dataBlob
	// Both functions take (in, description, entropy, reserved, prompt, flags, out);
	// Protect reads the description, Unprotect would return one, and neither is
	// wanted here.
	ok, _, callErr := proc.Call(uintptr(unsafe.Pointer(&in)), 0, 0, 0, 0, cryptProtectUIForbidden, uintptr(unsafe.Pointer(&out)))
	if ok == 0 {
		return nil, fmt.Errorf("windows: data %s: %w", operation, callErr)
	}
	defer syscall.LocalFree(syscall.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, int(out.Size))...), nil
}
