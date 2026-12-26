//go:build (darwin && !ios) || windows || (linux && !android && !vivagtk)

package app

// capabilityFileDrag reports that this build can take files out of a window:
// an NSDraggingSession on macOS, an OLE drag on Windows, and on Linux the XDND
// source of the X11 shell and GDK's drag source of the GTK Wayland shell. The
// mobile targets have no file manager to take them.
const capabilityFileDrag = CapabilityFileDrag
