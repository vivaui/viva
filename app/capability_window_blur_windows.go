//go:build windows

package app

// Windows selects the native blur according to the OS build.
const capabilityWindowBlur = CapabilityWindowBlur

// capabilityWindowBlurRadius is absent: the system material has a fixed radius.
const capabilityWindowBlurRadius Capability = 0
