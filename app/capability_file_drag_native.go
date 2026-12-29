//go:build darwin || windows || (linux && !vivagtk)

package app

// capabilityFileDrag reports that this build can take files out of a window:
// an NSDraggingSession on macOS, an OLE drag on Windows, and on Linux the XDND
// source of the X11 shell and GDK's drag source of the GTK Wayland shell.
const capabilityFileDrag = CapabilityFileDrag
