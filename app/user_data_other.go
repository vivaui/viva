//go:build !windows

package app

// capabilityUserDataProtection is absent where the system offers no sealing
// bound to the signed-in user; the secret store is the only place for keys.
const capabilityUserDataProtection Capability = 0

func nativeProtectUserData([]byte) ([]byte, error) { return nil, ErrUnsupported }

func nativeUnprotectUserData([]byte) ([]byte, error) { return nil, ErrUnsupported }
