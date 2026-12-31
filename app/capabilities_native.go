//go:build darwin || windows || linux

package app

import "runtime"

func nativeCapabilities() Capabilities {
	capabilities := CapabilityMultiWindow |
		CapabilityStatusItem |
		CapabilityFileDrop |
		CapabilityClipboardText |
		CapabilityClipboardTextAsync |
		CapabilityClipboardImage |
		CapabilityClipboardImageAsync |
		CapabilityClipboardImageWrite |
		CapabilityClipboardImageWriteAsync |
		CapabilityClipboardFiles |
		CapabilityClipboardHTML |
		CapabilityFileDialogs |
		CapabilityFileDialogsAsync |
		CapabilityDirectoryDialogs |
		CapabilitySecretStore |
		CapabilitySecretStoreAsync |
		CapabilityNotifications |
		CapabilitySystemSound |
		CapabilityFontEnumeration |
		CapabilityFontRegistration |
		CapabilityFontRegistrationAsync |
		CapabilityWebView |
		CapabilityCustomURLScheme |
		CapabilityOpenURL |
		CapabilityFullscreen |
		CapabilityWindowFrame |
		CapabilityWindowMinimize |
		CapabilityReduceMotion |
		CapabilityPreventSleep |
		CapabilitySystemProxy |
		windowShellCapabilities() |
		capabilityClipboardFilePromise
	if runtime.GOOS == "darwin" {
		capabilities |= CapabilityNativeAppearance | CapabilityDynamicWindowTransparency
	} else {
		capabilities |= CapabilityWindowMaximize
		if runtime.GOOS == "windows" {
			capabilities |= CapabilityDynamicWindowTransparency
		}
	}
	capabilities |= capabilityNotificationActivation | capabilityWindowWatermark | capabilityElevatedLaunch | capabilityUserDataProtection | capabilitySchemeSettings | capabilityWindowStartHidden
	capabilities |= clipboardSensitiveCapability()
	capabilities |= capabilityWindowControls
	return Capabilities(capabilities)
}
