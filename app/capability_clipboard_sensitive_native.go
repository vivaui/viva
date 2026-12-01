//go:build (darwin && !ios) || windows

package app

// clipboardSensitiveCapability reports that SetSensitiveClipboardText can mark
// its copy on this desktop.
func clipboardSensitiveCapability() Capability { return CapabilityClipboardSensitive }
