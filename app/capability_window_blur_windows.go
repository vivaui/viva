//go:build windows

package app

// capabilityWindowBlur reports that Config.WindowBlur selects the Acrylic
// material, whose strength is the system's own.
const capabilityWindowBlur = CapabilityWindowBlur

// capabilityWindowBlurRadius is absent: the system material has a fixed radius.
const capabilityWindowBlurRadius Capability = 0
