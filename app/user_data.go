package app

import "errors"

var errEmptyUserData = errors.New("app: no data to protect")

// ProtectUserData seals data so that only the current user, signed in on this
// computer, can open it again with UnprotectUserData: Windows' data protection
// (DPAPI), the protection the Credential Manager itself uses. The sealed bytes
// are the application's to keep, in a file of its own; they do not travel to
// another computer or another user. It never asks the user anything.
//
// It is the way to keep a key where StoreSecret cannot: a Credential Manager
// that reports ErrSecretStoreFull. Targets without such a facility return
// ErrUnsupported; see CapabilityUserDataProtection.
func ProtectUserData(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, errEmptyUserData
	}
	return nativeProtectUserData(data)
}

// UnprotectUserData opens what ProtectUserData sealed for the same user on the
// same computer. Data sealed elsewhere, or damaged, is an error.
func UnprotectUserData(sealed []byte) ([]byte, error) {
	if len(sealed) == 0 {
		return nil, errEmptyUserData
	}
	return nativeUnprotectUserData(sealed)
}
