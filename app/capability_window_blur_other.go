//go:build !((darwin && !ios) || windows || (linux && !android && !vivagtk))

package app

// capabilityWindowBlur is absent on a target that cannot blur behind a window;
// see capability_window_blur_darwin.go.
const capabilityWindowBlur Capability = 0

// capabilityWindowBlurRadius is absent where the blur radius is not honored.
const capabilityWindowBlurRadius Capability = 0
