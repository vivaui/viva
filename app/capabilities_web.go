//go:build !viva_host && js && wasm

package app

func nativeCapabilities() Capabilities {
	return Capabilities(
		CapabilityFileDrop |
			CapabilityClipboardTextAsync |
			CapabilityClipboardHTML |
			CapabilityClipboardImageAsync |
			CapabilityClipboardImageWriteAsync |
			CapabilityFileDialogsAsync |
			CapabilitySecretStoreAsync |
			CapabilityNotifications |
			CapabilityNotificationPermission |
			CapabilityFontRegistrationAsync |
			CapabilityOpenURL |
			CapabilityFullscreen |
			CapabilityPageVisibility |
			CapabilityReduceMotion,
	)
}
