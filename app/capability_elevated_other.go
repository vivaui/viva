//go:build !windows

package app

// capabilityElevatedLaunch is absent where no consent prompt raises a copy of
// the program; see capability_elevated_native.go.
const capabilityElevatedLaunch Capability = 0
