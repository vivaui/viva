//go:build darwin && !ios

package app

// capabilityWindowBlur reports that Config.WindowBlur blurs what lies behind a
// window through the window server.
const capabilityWindowBlur = CapabilityWindowBlur

// capabilityWindowBlurRadius reports that the blur radius is honored in points.
const capabilityWindowBlurRadius = CapabilityWindowBlurRadius
