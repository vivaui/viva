//go:build darwin || windows || (linux && !android && !vivagtk)

package app

// capabilityTransparentWindow reports that this build can composite a window
// over the desktop: Metal layers on macOS, DirectComposition on Windows, and
// alpha surfaces on Wayland and composited X11 desktops.
const capabilityTransparentWindow = CapabilityTransparentWindow
