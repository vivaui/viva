//go:build windows

package app

// capabilityElevatedLaunch reports that StartElevated can ask the system's
// consent prompt for administrator rights: Windows' User Account Control.
const capabilityElevatedLaunch = CapabilityElevatedLaunch
