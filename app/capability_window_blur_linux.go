//go:build linux && !android && !vivagtk

package app

// capabilityWindowBlur reports that Config.WindowBlur asks the X11 compositor to
// blur behind the window. Only a compositor that understands blur-behind does
// it; the window manager owns the strength.
const capabilityWindowBlur = CapabilityWindowBlur

// capabilityWindowBlurRadius is absent: the X11 blur-behind request has no
// radius.
const capabilityWindowBlurRadius Capability = 0
