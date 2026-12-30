//go:build darwin || windows || (linux && vivagtk)

package app

func windowShellCapabilities() Capability {
	return capabilityFileDrag | capabilityTransparentWindow | capabilityWindowBlur | capabilityWindowBlurRadius
}
