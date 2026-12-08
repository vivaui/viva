//go:build !viva_host && windows

package app

import (
	windowsplatform "github.com/vivaui/viva/internal/platform/windows"
)

// capabilityUserDataProtection reports that ProtectUserData seals with DPAPI.
const capabilityUserDataProtection = CapabilityUserDataProtection

func defaultNativeProtectUserData(data []byte) ([]byte, error) {
	return windowsplatform.ProtectUserData(data)
}

func defaultNativeUnprotectUserData(sealed []byte) ([]byte, error) {
	return windowsplatform.UnprotectUserData(sealed)
}
