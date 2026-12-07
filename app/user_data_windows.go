//go:build windows

package app

import (
	windowsplatform "github.com/vivaui/viva/internal/platform/windows"
)

// capabilityUserDataProtection reports that ProtectUserData seals with DPAPI.
const capabilityUserDataProtection = CapabilityUserDataProtection

func nativeProtectUserData(data []byte) ([]byte, error) {
	return windowsplatform.ProtectUserData(data)
}

func nativeUnprotectUserData(sealed []byte) ([]byte, error) {
	return windowsplatform.UnprotectUserData(sealed)
}
