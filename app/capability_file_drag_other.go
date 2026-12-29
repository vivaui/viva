//go:build !(darwin || windows || (linux && !vivagtk))

package app

// capabilityFileDrag is absent on a target that cannot take files out of a
// window; see capability_file_drag_native.go.
const capabilityFileDrag Capability = 0
