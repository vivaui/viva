//go:build darwin || windows || (linux && (vivagtk || android))

package app

func windowShellCapabilities() Capability {
	return capabilityFileDrag | capabilityTransparentWindow | capabilityWindowBlur | capabilityWindowBlurRadius
}
